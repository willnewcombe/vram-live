//go:build simulation

package worker

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScan32(t *testing.T) {
	for _, tc := range []struct{ mode, want, stop string }{
		{"fault", diagnostic, ""}, {"loaded", diagnostic, ""}, {"late", active, ""}, {"newheld", active, ""},
		{"inside", unverified, ""}, {"shifted", unverified, ""}, {"shiftedescape", "", "outside hold"},
		{"escaped", "", "outside hold"}, {"hot", "", "80 C"}, {"invalid", "", "injected"}, {"clean", "", "No baseline"}, {"wide", "", "outside the planned hold"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			g := openGPU()
			g.cfg = tc.mode
			defer g.close()
			dir := filepath.Join(t.TempDir(), "session")
			must(os.Mkdir(dir, 0755))
			s := test{gpu: g, dir: dir, owners: map[uintptr]bool{}, start: time.Now(), stop: make(chan os.Signal), a: make([]uint32, g.words), b: make([]uint32, g.words), stats: make([]uint32, maxBlocks*stride)}
			defer s.cleanup()
			ls := []string{"fresh.csv", "under-load.csv", "samples.csv", "errors.csv", "monitor.csv", "probes.csv", "pairs.csv"}
			var fs []*os.File
			for _, name := range ls {
				f := s.create(name)
				fs = append(fs, f)
				defer f.Close()
			}
			s.anchors, s.events, s.errors, s.monitor, s.pairs = fs[1], fs[2], fs[3], fs[4], fs[6]
			run := func() {
				s.check()
				s.selftest()
				if s.scanRound(1) {
					t.Fatal("no bad set")
				}
				if len(s.held)*size != 2048*mib || s.selection.anchor != 373 || !s.selection.secondary(427) {
					t.Fatal(s.selection)
				}
				g.round = 1
				s.verifyPair(2, fs[5])
				if len(s.owners) != HeldBlocks || s.decision.mode != tc.want || s.loadedWords == 0 {
					t.Fatal(s.decision, s.heavy, s.light)
				}
				if tc.mode == "shifted" && (s.selection.first != 369 || !s.unverified || !s.snapshot(time.Now()).Shifted || s.heavy.marginMatched != 2 || s.light.marginMatched != 2) {
					t.Fatal(s.selection, s.heavy, s.light)
				}
				if tc.mode == "newheld" && s.secondAtDiscovery != 0 {
					t.Fatal("not intermittent")
				}
				if tc.mode == "inside" && (!s.unverified || !s.telemetry.Pending || s.light.unexpected == 0 || s.light.outside != 0) {
					t.Fatal("internal error should keep the allocation pending a recheck", s.light)
				}
				s.report("test")
				s.pack()
				s.pack()
				z, e := zip.OpenReader(dir + ".zip")
				must(e)
				defer z.Close()
				if len(z.File) != 9 {
					t.Fatal(len(z.File))
				}
				b, e := os.ReadFile(filepath.Join(dir, "Report.html"))
				if e != nil || !strings.Contains(string(b), tc.want) {
					t.Fatal(e)
				}
			}
			if tc.stop != "" {
				expectStop(t, tc.stop, run)
			} else {
				run()
			}
		})
	}
}
func TestGuardFailures(t *testing.T) {
	a := checkResult{main: evidence{3, 3, 4, 4, 0}, secondary: [4]uint32{0, 0x04, 0, 0}}
	b := a
	b.secondary[1] = 0x08
	if classify(a, b).mode != diagnostic {
		t.Fatal("unmatched secondary")
	}
	b = a
	b.outside++
	if classify(a, b).mode != "" {
		t.Fatal("outside the reservation")
	}
	b = a
	b.main.matched = 2
	if classify(a, b).mode != "" {
		t.Fatal("main pattern missing")
	}
	b = a
	b.main.extra = 1
	b.unexpected = 1
	if !b.valid() || classify(b, a).mode != unverified || classify(a, b).mode != unverified {
		t.Fatal("extra main bin should retain with caution")
	}
	b.main.seen--
	if classify(b, a).mode != "" {
		t.Fatal("extra bins cannot excuse a lost main chunk")
	}
}

func TestAdditionalHeldBins(t *testing.T) {
	p, held, seen := replayHeld(t)
	seen[0], seen[len(seen)-1] = 0x8000, 0x0011
	seen[372-p.first] |= 0x3 // two new bins in a known primary chunk
	seen[374-p.first] = 0x5  // two in a previously quiet primary chunk
	r := assess(p, held, seen)
	if r.unexpected != 7 || r.main.extra != 4 || r.main.matched != 44 || r.main.bad != 8 ||
		!r.valid() || classify(r, r).mode != unverified {
		t.Fatal(r)
	}
	// Extra errors cannot replace the original bin matches.
	seen[372-p.first] = 0x3
	r = assess(p, held, seen)
	if r.valid() || r.main.seen != 7 || classify(r, r).mode != "" {
		t.Fatal(r)
	}
}

func TestDiscoveryMargins(t *testing.T) {
	for _, i := range []int{343, 344, 438, 471, 472} {
		ds := splitDiscovery()
		d := ds[i]
		d.hits, d.errors, d.mask, d.bins = 1, 1, 1, 0x80
		p, err := derivePlan(ds)
		if i < 344 || i > 471 {
			if err == nil {
				t.Fatalf("outside fault accepted at %d", i)
			}
		} else if err != nil || p.unexpectedBins(d, d.bins) != 0x80 {
			t.Fatalf("margin evidence at %d: got plan %v, err %v", i, p, err)
		}
	}
}

func TestInvalidHeldEvidence(t *testing.T) {
	for _, tc := range []struct {
		name   string
		damage func(*plan, []*block, []uint32)
	}{
		{"plan", func(p *plan, _ []*block, _ []uint32) { p.last-- }},
		{"nil", func(_ *plan, ds []*block, _ []uint32) { ds[0] = nil }},
		{"released", func(_ *plan, ds []*block, _ []uint32) { ds[0].kept = false }},
		{"order", func(_ *plan, ds []*block, _ []uint32) { ds[0].index++ }},
		{"round", func(_ *plan, ds []*block, _ []uint32) { ds[0].round++ }},
		{"short discovery", func(_ *plan, ds []*block, _ []uint32) { ds[0].checks-- }},
		{"bad baseline", func(_ *plan, ds []*block, _ []uint32) { ds[0].bins = 1 }},
		{"bad main mask", func(_ *plan, ds []*block, _ []uint32) { ds[before].mask = 0 }},
		{"high margin bin", func(_ *plan, _ []*block, seen []uint32) { seen[0] = 0x10000 }},
		{"high secondary bin", func(_ *plan, _ []*block, seen []uint32) { seen[before+53] = 0x10000 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, ds, seen := replayHeld(t)
			tc.damage(&p, ds, seen)
			r := assess(p, ds, seen)
			if r.valid() || r.outside == 0 || classify(r, r).mode != "" {
				t.Fatal(r)
			}
		})
	}
	p, ds, seen := replayHeld(t)
	if assess(p, ds, seen[1:]).outside == 0 || assess(p, ds[1:], seen[1:]).outside == 0 {
		t.Fatal("truncated probe")
	}
}
