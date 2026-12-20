//go:build simulation

package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScan31(t *testing.T) {
	for _, tc := range []struct{ mode, want, stop string }{
		{"fault", diagnostic, ""}, {"loaded", diagnostic, ""}, {"late", active, ""}, {"newheld", active, ""},
		{"escaped", "", "outside hold"}, {"hot", "", "80 C"}, {"invalid", "", "injected"}, {"clean", "", "No baseline"}, {"wide", "", "outside either"},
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
				if len(s.held) != 112 || s.selection.anchor != 373 || !s.selection.secondary(427) {
					t.Fatal(s.selection)
				}
				g.round = 1
				s.verifyPair(2, fs[5])
				if len(s.owners) != 112 || s.decision.mode != tc.want {
					t.Fatal(s.decision, s.heavy, s.light)
				}
				if tc.mode == "newheld" && s.secondAtDiscovery != 0 {
					t.Fatal("not intermittent")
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
		t.Fatal("changed margin")
	}
	b = a
	b.main.matched = 2
	if classify(a, b).mode != "" {
		t.Fatal("main pattern missing")
	}
	b = a
	b.main.extra = 1
	if classify(b, a).mode != "" {
		t.Fatal("unexpected main fault")
	}
}
