package main

import (
	"archive/zip"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (s *test) create(name string) *os.File {
	f, err := os.Create(filepath.Join(s.dir, name))
	must(err)
	return f
}
func printTo(w io.Writer, format string, a ...any) { _, e := fmt.Fprintf(w, format, a...); must(e) }
func (s *test) report(status string) {
	var h strings.Builder
	h.WriteString(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>VRAM Live 3.1 beta | Scan</title>
 <style>body{background:#101921;color:#edf5f9;font:16px/1.55 system-ui;margin:4vw auto;max-width:960px;padding:0 18px}h1{font-size:34px;margin:0}section{background:#1a2936;border-radius:14px;margin:18px 0;padding:18px}h2{margin:0;font-size:20px}.grid{display:grid;grid-template-columns:repeat(48,1fr);gap:2px}i{aspect-ratio:1;background:#435666;border-radius:2px}i:hover{outline:2px solid white}.g{background:#45d4ae}.r{background:#ff6c70}.p{background:#eec057}small{color:#bcd0e1}b{color:#a6dbff}</style><small>RTX 3090 Ti &nbsp; / &nbsp; VRAM LIVE 3.1 beta</small><h1>Memory test snapshot</h1>`)
	printTo(&h, "<b>%s</b><p>%s &middot; %d MiB selected for holding. This file is a snapshot. Check the tray icon for current status.</p>", html.EscapeString(status), s.start.Format(time.RFC3339), len(s.held)*16)
	if len(s.held) > 0 {
		p := s.selection
		printTo(&h, "<section><h2>Two target regions</h2><p>Discovery anchor %d · Held %d through %d · Secondary prediction %d through %d.</p>", p.anchor, p.first, p.last, p.anchor+53, p.anchor+56)
		printTo(&h, "<p>Secondary chunks with errors during discovery &nbsp; %d<br>Full verification pairs completed &nbsp; %d<br>Pairs with overlapping secondary evidence &nbsp; %d</p>", s.secondAtDiscovery, s.verifications, s.repeats)
		if s.decision.mode != "" {
			printTo(&h, "<b>Last full assessment / %s</b><p>%s</p><p>Latest full pair, under load / held alone<br>Main buffers with a matching region &nbsp; %d of %d / %d of %d<br>Secondary 1 MiB regions observed &nbsp; %d / %d</p>", s.decision.mode, html.EscapeString(s.decision.reason), s.heavy.main.seen, s.heavy.main.bad, s.light.main.seen, s.light.main.bad, s.heavy.secondaryBins(), s.light.secondaryBins())
		}
		printTo(&h, "<p>Periodic probes &nbsp; %d<br>Optional 60-minute check &nbsp; %s</p>", s.liveProbes, html.EscapeString(s.previousExtra))
		if s.caution {
			h.WriteString("<b>Evidence changed or a further test failed. Discard this validation.</b>")
		}
		h.WriteString("</section>")
	}
	h.WriteString("<p>Maps show discovery and the most recent verification only. Each square represents 16 MiB in allocation order. Red means errors, gold means extra coverage, green means all sweeps returned no errors and grey means incomplete or unallocated. Hover for details. Positions can change between rounds.</p>")
	f := s.create("blocks.csv")
	defer f.Close()
	printTo(f, "round,index,checked,failed,incorrect_words,xor_hex,one_MiB_bins_hex,selected,role\n")
	for _, ds := range s.history {
		if len(ds) == 0 {
			continue
		}
		bad, guard, complete := 0, 0, 0
		var total int64
		for _, d := range ds {
			if d.hits != 0 {
				bad++
			} else if d.kept {
				guard++
			}
			if d.checks == passes {
				complete++
			}
			total += d.errors
		}
		printTo(&h, "<section><h2>Round %d &middot; %d affected chunks &middot; %d extra</h2>%.2f GiB fully checked &middot; %d incorrect reads<p class=grid>", ds[0].round, bad, guard, float64(complete)/64, total)
		for _, d := range ds {
			cl := ""
			if d.checks == passes {
				cl = "g"
			}
			if d.kept {
				cl = "p"
			}
			if d.hits != 0 {
				cl = "r"
			}
			printTo(&h, "<i class='%s' title='Chunk %d | %d failures in %d checks | %d incorrect reads'></i>", cl, d.index, d.hits, d.checks, d.errors)
			role := "test"
			if d.kept {
				role = s.selection.role(d.index)
			}
			printTo(f, "%d,%d,%d,%d,%d,%08x,%04x,%v,%s\n", d.round, d.index, d.checks, d.hits, d.errors, d.mask, d.bins, d.kept, role)
		}
		for k := len(ds); k < maxBlocks; k++ {
			h.WriteString("<i></i>")
		}
		h.WriteString("</p></section>")
	}
	h.WriteString("<p>See pairs.csv for the full checks and monitor.csv for each probe. An amber status means the second region is unconfirmed. No OCCT data is included. See fresh.csv for small samples of other memory while idle. A matching fault pattern cannot establish physical page ownership or game stability. Driver relocation and intermittent errors are possible. Closing the program releases all allocations.</p></html>")
	must(os.WriteFile(filepath.Join(s.dir, "Report.html"), []byte(h.String()), 0644))
}
func (s *test) pack() {
	tmp := s.dir + ".partial"
	f, e := os.Create(tmp)
	must(e)
	defer f.Close()
	z := zip.NewWriter(f)
	for _, name := range []string{"Report.html", "blocks.csv", "errors.csv", "samples.csv", "monitor.csv", "probes.csv", "under-load.csv", "fresh.csv", "pairs.csv"} {
		data, err := os.ReadFile(filepath.Join(s.dir, name))
		must(err)
		w, err := z.Create(name)
		must(err)
		_, err = w.Write(data)
		must(err)
	}
	must(z.Close())
	must(f.Close())
	must(os.Rename(tmp, s.dir+".zip"))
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
func (s *test) logProbe(details *os.File, phase string, seen []uint32) checkResult {
	r := assess(s.selection, s.held, seen)
	stamp := time.Now().Format(time.RFC3339)
	for j, d := range s.held {
		if d.hits > 0 || seen[j] != 0 || s.selection.secondary(d.index) {
			printTo(details, "%s,%s,%d,%d,%04x,%04x,%s\n", stamp, phase, d.round, d.index, d.bins, seen[j], s.selection.role(d.index))
		}
	}
	printTo(s.monitor, "%s,%s,%d,%d,%d,%d,%d,%d,%d,%d\n", stamp, phase, r.main.seen, r.main.bad, r.main.matched, r.main.bins, r.main.extra, s.temp(), r.secondaryBins(), r.outside)
	return r
}
func (s *test) probe(details *os.File, phase string, all bool) checkResult {
	seen := make([]uint32, len(s.held))
	sweep := func(i int) {
		for j, o := range s.native(s.held, i, 0) {
			seen[j] |= o.bins
		}
	}
	if !all {
		for _, i := range shortlist(s.held) {
			sweep(i)
		}
		r := s.logProbe(details, phase+" quick", seen)
		if r.valid() || r.outside > 0 || r.main.extra > 0 {
			return r
		}
		clear(seen)
	}
	for i := 0; i < nativePasses; i++ {
		sweep(i)
	}
	return s.logProbe(details, phase+" full", seen)
}
func (s *test) verifyPair(round int, details *os.File) {
	if !s.scanRound(round) {
		fail("No clean fresh set.")
	}
	s.heavy = s.logProbe(details, fmt.Sprintf("Loaded %d", round), s.full)
	s.stage = "Held alone"
	s.rest(3 * time.Second)
	s.light = s.probe(details, fmt.Sprintf("Light %d", round), true)
	s.decision = classify(s.heavy, s.light)
	s.verifications++
	if s.decision.mode == active {
		s.repeats++
	}
	printTo(s.pairs, "%s,%d,%d,%d,%d,%d,%d,%d,%d,%t,%t,%t\n", time.Now().Format(time.RFC3339), round, len(s.history[1])*16, s.heavy.main.bad, s.heavy.main.seen, s.light.main.seen, s.heavy.secondaryBins(), s.light.secondaryBins(), s.heavy.outside+s.light.outside, s.heavy.valid(), s.light.valid(), s.heavy.overlaps(s.light))
	if s.decision.mode == "" {
		s.caution = true
		fail(s.decision.reason + " No valid hold.")
	}
	s.check()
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
	printTo(s.pairs, "local_time,round,fresh_MiB,main_total,main_loaded,main_light,secondary_bins_loaded,secondary_bins_light,unexpected,valid_loaded,valid_light,secondary_overlaps\n")
	fresh := s.create("fresh.csv")
	defer fresh.Close()
	printTo(fresh, "local_time,status,tested_MiB,bad_words_on_first_failing_sweep\n")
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
	printTo(s.monitor, "local_time,phase,main_regions_matched_chunks,main_chunks,reproduced_main_bins,main_bins,extra_main_bins,core_C,secondary_bin_count,outside\n")
	printTo(details, "local_time,phase,round,index,baseline_bins_hex,observed_bins_hex,role\n")
	signalUI("scan", "Self-checking GPU. Keep games closed.")
	s.stage = "self-check"
	s.check()
	s.selftest()
	if s.scanRound(1) {
		fail("Missing baseline")
	}
	s.report("Discovery finished. Verifying the fresh set.")
	s.rest(3 * time.Second)
	s.verifyPair(2, details)
	s.live = true
	s.holdStart = time.Now()
	s.stage = "Hold"
	s.report(s.decision.mode + ". Independent testing required.")
	s.pack()
	s.watch(details, fresh)
}
