package worker

import (
	"fmt"
	"math/bits"
	"os"
	"time"

	"github.com/willnewcombe/vram-live/internal/desktop"
)

const learnedActive = "Learned hold active"

func learnedRole(d *block) string {
	if d.bins != 0 {
		return "learned"
	}
	return "reserve"
}

// Learn only from a new, complete discovery. Never import old addresses,
// train on verification or expand a hold in response to a new error.
func (s *test) checkLearningRound(n int, total uint64) {
	if !s.snapshot(time.Now()).validLearningStats() || int(total/mib) != s.telemetry.TotalMiB ||
		s.live || s.verifications != 0 || len(s.history) != n-1 || len(s.held) != len(s.owners) {
		fail("Unexpected learning session state.")
	}
	switch n {
	case 1:
		if len(s.held) != 0 || s.telemetry.Round != 0 {
			fail("Learning needs a new discovery scan.")
		}
	case 2:
		if len(s.held) == 0 || s.learned.sample != len(s.history[0]) ||
			len(s.held) != len(s.learned.indices) || s.telemetry.TestedMiB != s.learned.sample*16 {
			fail("Missing learned selection.")
		}
	default:
		fail("Unexpected learning round.")
	}
}

func (s *test) selectLearned(ds []*block) {
	p, err := learnPlan(ds)
	s.selectionFailed = err != nil
	must(err)
	// Publish the map only after all nonselected buffers have been freed.
	// s.check can send a progress update while that work is in progress.
	keep := make([]*block, 0, len(p.indices))
	tiles := make([]byte, len(p.indices))
	for i, d := range ds {
		if i%16 == 0 {
			s.check()
		}
		j := len(keep)
		if j < len(p.indices) && p.indices[j] == i {
			d.kept = true
			keep = append(keep, d)
			tiles[j] = '.'
			if d.bins != 0 {
				tiles[j] = 'm'
			}
		} else {
			if d.hits > 0 {
				fail("Selection omitted a failing buffer.")
			}
			s.release(d.ptr)
		}
	}
	if len(keep) != len(p.indices) || len(s.owners) != len(keep) {
		fail("Incomplete learning selection.")
	}
	s.learned, s.held = p, keep
	a := &s.telemetry
	a.Tiles, a.TestedMiB, a.Faulty, a.Total, a.Clusters = string(tiles), len(ds)*16, p.faulty, p.regions, p.clusters
	s.stage = "Verifying selection"
	if !s.snapshot(time.Now()).validLearningStats() {
		fail("Invalid learning selection.")
	}
	s.sendStats()
}

// A quick subset cannot check repeatability across both sweep halves.
func (s *test) learnedProbe() []learningTrace {
	traces := make([]learningTrace, len(s.held))
	for pass := 0; pass < nativePasses; pass++ {
		// Spread periodic work out. At the largest budget one full probe
		// reads and writes 256 GiB in total. Avoid one sustained burst
		// while someone is playing. Initial verification runs at full speed.
		if s.live && pass > 0 {
			s.rest(100 * time.Millisecond)
		}
		for j, o := range s.native(s.held, pass, 0) {
			if s.live && (o.bins&^s.held[j].bins != 0 || o.mask&^s.held[j].mask != 0) {
				fail("Fault pattern changed in a learned buffer.")
			}
			traces[j].add(pass, o)
		}
	}
	return traces
}

func (s *test) compareLearned(details *os.File, phase string, traces []learningTrace) error {
	// A complete failed comparison takes priority over a coincident soft pause.
	if s.live {
		must(s.learned.verify(s.held, traces))
	}
	now := time.Now()
	s.timing(now)
	core, memory := s.temperatures()
	if len(traces) != len(s.held) || len(s.owners) != len(s.held) {
		return fmt.Errorf("Incomplete learned probe.")
	}
	stamp := now.Format(time.RFC3339)
	var words int64
	matched, kept, extra := 0, 0, 0
	for i, d := range s.held {
		if d == nil || !s.owners[d.ptr] {
			return fmt.Errorf("Lost a learned buffer.")
		}
		tr := &traces[i]
		words += tr.words
		extra += bits.OnesCount32(tr.bins &^ d.bins)
		matched += bits.OnesCount32(tr.bins & d.bins)
		if tr.bins&d.bins != 0 {
			kept++
		}
		if d.hits > 0 || tr.bins != 0 {
			printTo(details, "%s,%s,1,%d,%04x,%04x,%s\n", stamp, phase, d.index, d.bins, tr.bins, learnedRole(d))
		}
	}
	s.timeline.probe(now, core, extra)
	printTo(s.monitor, "%s,%s,%d,%d,%d,%d,%d,%d,0,0,%s,%d,%d,%d,%.3f\n", stamp, phase, kept, s.learned.faulty, matched, s.learned.regions, extra, core, memory, extra, words, nativePasses, now.Sub(s.start).Seconds())
	s.telemetry.LastProbe = now.Format("15:04:05")
	s.telemetry.Primary = matched
	s.telemetry.Unexpected = extra
	return s.learned.verify(s.held, traces)
}

// The discovery map is frozen. A single fresh error aborts scanRound.
// The held data must independently reproduce under load and on its own.
func (s *test) verifyLearned(details *os.File) {
	if !s.scanRound(2) {
		fail("Fresh memory verification incomplete.")
	}
	loaded := s.compareLearned(details, "Loaded 2", s.loadedTrace)
	lightOK := false
	defer func() {
		printTo(s.pairs, "%s,2,%d,%d,%d,%t,%t\n", time.Now().Format(time.RFC3339), len(s.history[1])*16, s.learned.faulty, s.learned.regions, loaded == nil, lightOK)
	}()
	if loaded != nil {
		fail("Under load. " + loaded.Error())
	}
	s.stage = "Held alone"
	s.sendStats()
	s.rest(3 * time.Second)
	if err := s.compareLearned(details, "Light 2", s.learnedProbe()); err != nil {
		fail("Held alone. " + err.Error())
	}
	lightOK = true
	s.check()
	s.verifications = 1
	s.stage = "Hold"
	s.holdStart = time.Now()
	if !s.snapshot(s.holdStart).LearnedResult() {
		fail("Incomplete learned evidence.")
	}
	s.live = true
	s.decision = decision{learnedActive, "The learned pattern repeated under load and alone. The fresh sample matched."}
}

func (s *test) publishLearned() {
	s.stage = "Hold"
	s.check()
	s.announceLearned()
}

func (s *test) announceLearned() {
	a := s.snapshot(time.Now())
	if !s.live || s.decision.mode != learnedActive || !a.LearnedResult() {
		fail("Learned evidence incomplete.")
	}
	s.report(learnedActive)
	s.pack()
	s.sendStats()
	signalUI("learned", fmt.Sprintf("%d MiB held. %s repeated. Stop if you see glitches.", a.HeldMiB, CountLabel(a.Total, "region")))
}

// Only the retained buffers are rewritten during a game. New allocations
// are restricted to the same idle and fullscreen checks as the default hold.
func (s *test) pollLearned(w *watchSchedule, details, fresh *os.File) {
	idle, _ := s.isIdle()
	now := time.Now()
	w.idle(now, idle && !desktop.GameBusy())
	changed := false
	if !now.Before(w.nextCheck) {
		s.stage = "Checking learned hold"
		must(s.compareLearned(details, "Learned full", s.learnedProbe()))
		s.liveProbes++
		w.nextCheck = now.Add(time.Minute)
		changed = true
	}
	if !now.Before(w.nextFresh) {
		idle, _ = s.isIdle()
		s.checkFresh(fresh, idle && w.quiet(now, 20*time.Second), false)
		w.nextFresh = time.Now().Add(freshPeriod)
		changed = true
	}
	if changed {
		s.publishLearned()
	}
}
