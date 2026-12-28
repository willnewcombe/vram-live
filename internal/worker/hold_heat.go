package worker

import (
	"fmt"
	"os"
	"time"
)

// The worker is single-threaded. A temperature sample at a CUDA sync
// boundary can abort a probe several calls down. Unwind that operation
// (including deferred fresh-buffer frees), never the owner of the hold.
// Only watchStep handles this event. All real failures still end the run.
type pauseForHeat struct{}

type holdGate struct {
	since, last time.Time
}

// Count consecutive readings, not a timeout since the first dip. A missed
// sample starts the cooling period again. Longer gaps invalidate the hold
// independently through the normal heartbeat check.
func (g *holdGate) ready(now time.Time, core, memory int) bool {
	cool := core >= 1 && core <= HoldResumeC && memory >= 0 && memory < MemoryWarningC
	if !cool || Interrupted(g.last, now) || now.Sub(g.last) > 5*time.Second {
		g.since = time.Time{}
	}
	g.last = now
	if !cool {
		return false
	}
	if g.since.IsZero() {
		g.since = now
	}
	return now.Sub(g.since) >= HoldCoolInterval
}

func (s *test) requireBuffers() {
	if !s.live || !s.monitoring || s.verifications == 0 || s.caution || s.testingFresh ||
		len(s.owners) != len(s.held) || len(s.held) == 0 || s.telemetry.ScanOnly ||
		!s.telemetry.Learning && !s.selection.matchesSize(len(s.held)) ||
		s.telemetry.Learning && len(s.held) != len(s.learned.indices) {
		fail("Incomplete hold during temperature check.")
	}
	for _, d := range s.held {
		if d == nil || !d.kept || !s.owners[d.ptr] {
			fail("Lost a buffer during temperature check.")
		}
	}
}

// Keep a single pending follow-up, even if several five-minute intervals
// elapse. A pause never launches a sample or counts as a fresh test.
func (s *test) deferFreshDuringHeat(w *watchSchedule, now time.Time) {
	if !w.nextFresh.IsZero() && !now.Before(w.nextFresh) {
		s.telemetry.FreshDeferred = true
	}
}

func (s *test) enterHeatPause(w *watchSchedule) {
	s.requireBuffers()
	w.resumption = holdGate{}
	w.quietSince = time.Time{}
	s.stage = "Heat pause"
	a := &s.telemetry
	now := time.Now()
	s.deferFreshDuringHeat(w, now)
	// An interrupt on the last optional idle recheck must neither buy
	// another attempt nor leave an impossible recheck pending forever.
	if a.Pending && w.attempts >= maxRechecks {
		a.Pending = false
		s.recheckResult = "Idle check interrupted by heat. Hold still unverified."
	}
	if !a.HeatPaused {
		a.HeatPaused = true
		a.HeatPauseUnix = now.Unix()
		a.HeatPauses++
		signalUI("heat-pause", fmt.Sprintf("Core %d °C. Memory reserved, testing paused. Stop GPU work.", a.CoreC))
	}
	s.sendStats()
	s.report("Heat pause. Memory reserved but unverified. Stop GPU work.")
	s.pack()
}

func (s *test) watchStep(w *watchSchedule, details, fresh *os.File, extended bool) {
	defer func() {
		if v := recover(); v != nil {
			if _, ok := v.(pauseForHeat); !ok {
				panic(v)
			}
			s.enterHeatPause(w)
		}
	}()
	if s.telemetry.HeatPaused {
		// Continue the normal sensor, clock, cancellation and tray heartbeat
		// checks. No allocations, memory sweeps or queued extended tests.
		s.deferFreshDuringHeat(w, time.Now())
		s.check()
		s.requireBuffers()
		if w.resumption.ready(s.last, s.telemetry.CoreC, s.telemetry.MemoryC) {
			s.recheckAfterHeat(w, details)
		}
		return
	}
	s.stage = "Hold"
	s.check()
	if s.telemetry.Learning {
		if extended {
			signalUI("note", "Extended checks are unavailable in Learn & hold.")
		}
		s.pollLearned(w, details, fresh)
	} else {
		s.pollDefault(w, details, fresh, extended)
	}
}

// No new discovery or fresh allocation while a game may be running. Require
// a full comparison with the original evidence before restoring any status.
// A new rise to 80 C abandons this attempt and resets the 30-second gate.
func (s *test) recheckAfterHeat(w *watchSchedule, details *os.File) {
	s.stage = "Heat recheck"
	s.sendStats()
	s.report("Checking the reserved buffers after cooling. Stop GPU work.")
	if s.telemetry.Learning {
		must(s.compareLearned(details, "Heat recheck", s.learnedProbe()))
	} else {
		r := s.probe(details, "Heat recheck", true)
		if !r.valid() || !s.acceptProbe(w, r) {
			fail("Main pattern did not repeat after cooling. Hold invalid.")
		}
	}
	s.check()
	s.requireBuffers()
	s.liveProbes++
	s.stage = "Hold"
	s.telemetry.HeatPaused = false
	s.telemetry.HeatPauseUnix = 0
	s.telemetry.HeatRechecks++
	now := time.Now()
	s.deferFreshDuringHeat(w, now)
	w.resume(now)
	if s.telemetry.Learning {
		s.announceLearned()
	} else {
		s.announceHold()
		s.report(s.decision.mode + ". Rechecked the held buffers after cooling.")
		s.pack()
	}
}
