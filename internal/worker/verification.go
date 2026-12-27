package worker

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

func (s *test) create(name string) *os.File {
	f, err := os.Create(filepath.Join(s.dir, name))
	must(err)
	return f
}
func printTo(w io.Writer, format string, a ...any) { _, e := fmt.Fprintf(w, format, a...); must(e) }

var sessionFiles = [...]string{"Report.html", "blocks.csv", "errors.csv", "samples.csv", "monitor.csv", "probes.csv", "under-load.csv", "fresh.csv", "pairs.csv"}

// The live logs are authoritative. A ZIP file held open by Explorer may
// prevent an atomic replacement. Retry on the next snapshot, without
// dropping the reserved buffers or masking the original failure reason.
func (s *test) pack() {
	err := s.exportZIP()
	if err != nil && !s.exportBlocked && s.live {
		signalUI("note", "ZIP export unavailable. Close the archive to let VRAM Live retry. Use the results folder for the current files.")
	}
	s.exportBlocked = err != nil
}
func (s *test) exportZIP() error {
	tmp := s.dir + ".partial"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	defer f.Close()
	z := zip.NewWriter(f)
	for _, name := range sessionFiles {
		src, e := os.Open(filepath.Join(s.dir, name))
		if e != nil {
			return e
		}
		dst, e := z.Create(name)
		if e == nil {
			_, e = io.Copy(dst, src)
		}
		src.Close()
		if e != nil {
			return e
		}
	}
	if err = z.Close(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, s.dir+".zip")
}

// Include both directions plus up to four informative high-numbered
// passes per buffer. V2 used only numbers 1,2,5,6 for every fault.
func shortlist(ds []*block) []int {
	use := [64]bool{0: true, 1: true, 4: true, 5: true}
	for _, d := range ds {
		for dir := 0; dir < 2; dir++ {
			hits := 0
			for i := 62 + dir; i >= 0 && hits < 2; i -= 2 {
				if d.gpuHits&(uint64(1)<<i) != 0 {
					use[i] = true
					hits++
				}
			}
		}
	}
	var indices []int
	for i, yes := range use {
		if yes {
			indices = append(indices, i)
		}
	}
	return indices
}
func (s *test) logProbe(details *os.File, phase string, seen []uint32, words int64, sweeps int) checkResult {
	r := assess(s.selection, s.held, seen)
	if r.outside != 0 {
		s.caution = true
	}
	now := time.Now()
	s.timing(now)
	stamp := now.Format(time.RFC3339)
	core, memory := s.temperatures()
	s.timeline.probe(now, core, r.unexpected)
	printTo(s.monitor, "%s,%s,%d,%d,%d,%d,%d,%d,%d,%d,%s,%d,%d,%d,%.3f\n", stamp, phase, r.main.seen, r.main.bad, r.main.matched, r.main.bins, r.main.extra, core, r.secondaryBins(), r.outside, memory, r.unexpected, words, sweeps, now.Sub(s.start).Seconds())
	if r.outside != 0 {
		s.caution = true
		fail("Invalid held-buffer evidence or allocation outside the retained range. Stop GPU work.")
	}
	for j, d := range s.held {
		if d.hits > 0 || seen[j] != 0 || s.selection.secondary(d.index) {
			printTo(details, "%s,%s,%d,%d,%04x,%04x,%s\n", stamp, phase, d.round, d.index, d.bins, seen[j], s.selection.role(d.index))
		}
	}
	// A weak quick probe may trigger a full retry. Keep every unexpected
	// location from that first probe even if the retry cannot reproduce it.
	if phase == "Hold quick" {
		s.telemetry.recordQuickCheck(core, r.unexpected)
	}
	s.rememberHeld(seen)
	s.telemetry.Primary, s.telemetry.Total = r.main.matched, r.main.bins
	s.telemetry.Secondary = r.secondaryBins()
	s.telemetry.LastProbe = now.Format("15:04:05")
	s.telemetry.LastProbeUnix = now.Unix()
	s.sendStats()
	return r
}
func (s *test) probe(details *os.File, phase string, all bool) checkResult {
	seen := make([]uint32, len(s.held))
	var words int64
	// Preserve evidence already read if a temperature interrupt cancels a
	// later sweep. A partial probe can add a warning, never confirm a match.
	defer func() {
		if v := recover(); v != nil {
			if _, paused := v.(pauseForHeat); paused {
				s.rememberHeld(seen)
			}
			panic(v)
		}
	}()
	sweep := func(i int) {
		for j, o := range s.native(s.held, i, 0) {
			seen[j] |= o.bins
			words += int64(o.count)
		}
	}
	if !all {
		indices := shortlist(s.held)
		for _, i := range indices {
			sweep(i)
		}
		r := s.logProbe(details, phase+" quick", seen, words, len(indices))
		if r.valid() {
			return r
		}
		clear(seen)
		words = 0
	}
	for i := 0; i < nativePasses; i++ {
		if s.telemetry.HeatPaused && i != 0 {
			s.rest(100 * time.Millisecond)
		}
		sweep(i)
	}
	return s.logProbe(details, phase+" full", seen, words, nativePasses)
}
func (s *test) verifyPair(round int, details *os.File) {
	if !s.scanRound(round) {
		fail("No clean fresh set.")
	}
	heavy := s.logProbe(details, fmt.Sprintf("Loaded %d", round), s.full, s.loadedWords, nativePasses)
	s.stage = "Held alone"
	s.rest(3 * time.Second)
	light := s.probe(details, fmt.Sprintf("Light %d", round), true)
	s.heavy, s.light = heavy, light
	s.decision = classify(s.heavy, s.light)
	s.verifications++
	if s.heavy.valid() && s.light.valid() && s.heavy.overlaps(s.light) {
		s.repeats++
	}
	printTo(s.pairs, "%s,%d,%d,%d,%d,%d,%d,%d,%d,%t,%t,%t,%d,%d\n", time.Now().Format(time.RFC3339), round, len(s.history[1])*16, s.heavy.main.bad, s.heavy.main.seen, s.light.main.seen, s.heavy.secondaryBins(), s.light.secondaryBins(), s.heavy.outside+s.light.outside, s.heavy.valid(), s.light.valid(), s.heavy.overlaps(s.light), s.heavy.unexpected, s.light.unexpected)
	if s.decision.mode == "" {
		s.caution = true
		fail(s.decision.reason + " No valid hold.")
	}
	// A clean subsequent comparison cannot undo an earlier observation.
	if s.unverified {
		s.decision = insideWarning()
	}
	s.check()
	s.sendStats()
}
func (s *test) rest(d time.Duration) {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		select {
		case <-s.stop:
			fail("Stop requested")
		case <-time.After(min(time.Second, time.Until(deadline))):
			s.check()
		}
	}
}
func (s *test) execute() {
	s.previousExtra = "Not requested"
	s.pairs = s.create("pairs.csv")
	defer s.pairs.Close()
	if s.telemetry.Learning {
		printTo(s.pairs, "local_time,round,fresh_MiB,faulty_buffers,regions,loaded_match,held_alone_match\n")
	} else {
		printTo(s.pairs, "local_time,round,fresh_MiB,main_total,main_loaded,main_light,secondary_bins_loaded,secondary_bins_light,outside,valid_loaded,valid_light,secondary_overlaps,unexpected_held_loaded,unexpected_held_light\n")
	}
	fresh := s.create("fresh.csv")
	defer fresh.Close()
	printTo(fresh, "local_time,status,tested_MiB,bad_words_on_first_failing_sweep,core_C,memory_C,elapsed_seconds\n")
	s.anchors = s.create("under-load.csv")
	defer s.anchors.Close()
	printTo(s.anchors, "test_round,source_round,index,gpu_sweep,incorrect_words,observed_bins_hex\n")
	s.events = s.create("samples.csv")
	defer s.events.Close()
	s.errors = s.create("errors.csv")
	defer s.errors.Close()
	s.monitor = s.create("monitor.csv")
	defer s.monitor.Close()
	details := s.create("probes.csv")
	defer details.Close()
	printTo(s.events, "local_time,core_C,phase,cuda_free_MiB,memory_C\n")
	printTo(s.errors, "round,index,engine,sweep,incorrect_words,first_failure_byte,xor_hex,one_MiB_bins_hex\n")
	printTo(s.monitor, "local_time,phase,main_regions_matched_chunks,main_chunks,reproduced_main_bins,main_bins,extra_main_bins,core_C,secondary_bin_count,outside,memory_C,unexpected_held_bins,incorrect_words,sweeps,elapsed_seconds\n")
	printTo(details, "local_time,phase,round,index,baseline_bins_hex,observed_bins_hex,role\n")
	signalUI("scan", "Self-checking GPU. Keep games closed.")
	s.stage = "self-check"
	s.sendStats()
	s.check()
	s.selftest()
	finished := s.scanRound(1)
	if s.telemetry.ScanOnly {
		if !finished || !s.diagnosticComplete {
			fail("Scan did not finish.")
		}
		return
	}
	if finished {
		fail("Missing baseline")
	}
	s.report("Discovery finished. Verifying the fresh set.")
	s.rest(3 * time.Second)
	if s.telemetry.Learning {
		s.verifyLearned(details)
		s.watch(details, fresh)
		return
	}
	s.verifyPair(2, details)
	s.live = true
	s.holdStart = time.Now()
	s.stage = "Hold"
	s.report(s.decision.mode + ". Independent testing required.")
	s.pack()
	s.watch(details, fresh)
}
