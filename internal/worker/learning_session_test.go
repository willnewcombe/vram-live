//go:build simulation

package worker

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLearnedVerdictRequiresCompleteEvidence(t *testing.T) {
	good := Stats{Model: "RTX 4060", TotalMiB: 8192, Learning: true, Session: "20000101-000000.000", Round: 2, Sweep: Passes, Pairs: 1, CoreC: 51, Stage: "Hold", TestedMiB: 4096, HeldMiB: 400, Tiles: strings.Repeat(".", 12) + "m" + strings.Repeat(".", 12), Faulty: 1, Primary: 1, Total: 1, Clusters: 1, LastProbe: "00:00:30"}
	for _, stage := range []string{"Hold", "Checking learned hold", "Fresh sample"} {
		good.Stage = stage
		b, e := json.Marshal(good)
		must(e)
		if a, ok := ReadStats(string(b)); !ok || !a.LearnedResult() || a.DiagnosticResult(true) {
			t.Fatal(stage, a)
		}
	}
	for i, alter := range []func(*Stats){
		func(a *Stats) { a.HeldMiB += 16 }, func(a *Stats) { a.TestedMiB -= 16 },
		func(a *Stats) { a.TestedMiB = 7000 }, func(a *Stats) { a.Pairs = 0 },
		func(a *Stats) { a.ScanOnly = true }, func(a *Stats) { a.Clusters = 2 },
		func(a *Stats) { a.Faulty = 0 }, func(a *Stats) { a.Tiles = strings.Repeat(".", 25) },
		func(a *Stats) { a.Total = 2 }, func(a *Stats) { a.Unexpected = 1 },
		func(a *Stats) { a.CoreC = CoreLimitC }, func(a *Stats) { a.MemoryC = MemoryLimitC },
		func(a *Stats) { a.Model = "RTX 3090 Ti" }, func(a *Stats) { a.Model = "RTX 4060 Laptop GPU" },
		func(a *Stats) { a.LastProbe = "12:87:45" }, func(a *Stats) { a.Stage = "Held alone" },
	} {
		bad := good
		alter(&bad)
		if bad.LearnedResult() {
			t.Fatal("false active result", i)
		}
	}
}

// Keep phase one and two identical in this simulator, then change just
// the observed bits or reserve during the first monitoring check.
func TestLearningMonitorKeepsFrozenEvidence(t *testing.T) {
	for _, sim := range []string{"learn-small", "learn-reserve", "learn-alone-mask", "gap", "cancel"} {
		t.Run(sim, func(t *testing.T) {
			g := openGPU()
			g.cfg = "learn-small"
			s := &test{gpu: g, owners: map[uintptr]bool{}, stop: make(chan os.Signal), start: time.Now(),
				stats: make([]uint32, maxBlocks*stride), dir: filepath.Join(t.TempDir(), "20000101-000000.000"),
				telemetry: Stats{Learning: true, Model: "RTX 4060", TotalMiB: 8192, Round: 1, Sweep: Passes}}
			defer g.close()
			defer s.cleanup()
			must(os.Mkdir(s.dir, 0700))
			s.monitor = s.create("monitor.csv")
			defer s.monitor.Close()
			f := s.create("probes.csv")
			defer f.Close()
			ds := make([]*block, 319)
			for i := range ds {
				ds[i] = &block{ptr: s.allocate(), index: i, round: 1, checks: Passes}
			}
			for pass := 0; pass < nativePasses; pass++ {
				for i, o := range s.native(ds, pass, 0) {
					d := ds[i]
					d.trace.add(pass, o)
					if o.count > 0 {
						d.gpuHits |= uint64(1) << pass
						d.mask |= o.mask
						d.bins |= o.bins
						d.errors += int64(o.count)
						d.hits++
					}
				}
			}
			s.history = [][]*block{ds}
			s.selectLearned(ds)
			s.checkLearningRound(2, 8192*mib)
			s.telemetry.Round = 2
			s.stage = "Hold"
			if err := s.compareLearned(f, "Light 2", s.learnedProbe()); err != nil {
				t.Fatal(err)
			}
			s.verifications = 1
			if !s.snapshot(time.Now()).LearnedResult() {
				t.Fatal("expected complete evidence")
			}
			s.live = true
			switch sim {
			case "gap":
				s.last = time.Now().Add(-time.Minute)
				expectStop(t, "Monitoring interrupted", s.check)
			case "cancel":
				close(s.stop)
				expectStop(t, "User requested stop", func() { s.learnedProbe() })
			default:
				g.cfg = sim
				// Check the same full probe without the live pacing delay.
				s.live = false
				err := s.compareLearned(f, "Learned full", s.learnedProbe())
				if (err == nil) != (sim == "learn-small") {
					t.Fatal(sim, err)
				}
				if s.learned.faulty != 2 || s.learned.regions != 2 || len(s.owners) != 31 {
					t.Fatal("selection changed")
				}
			}
		})
	}
}
