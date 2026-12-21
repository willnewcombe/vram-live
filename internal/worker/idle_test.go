//go:build simulation

package worker

import (
	"encoding/json"
	"strings"
	"testing"
)

type idleBoard struct {
	*monitorBoard
	freeBytes, totalBytes uint64
}

func (g *idleBoard) mem() (uint64, uint64) { return g.freeBytes, g.totalBytes }

func TestIdleReadingThresholds(t *testing.T) {
	for _, tc := range []struct {
		name string
		card Stats
		live bool
		need uint64
	}{
		{"original", Stats{Model: "RTX 3090 Ti", TotalMiB: 24576}, false, 22912 * mib},
		{"scan only", Stats{Model: "RTX 4060", TotalMiB: 8192, ScanOnly: true}, false, 6144 * mib},
		{"learning", Stats{Model: "RTX 3090 Ti", TotalMiB: 24342, Learning: true}, false, (761*16 + 2048) * mib},
		{"original monitoring", Stats{Model: "RTX 3090 Ti", TotalMiB: 24576}, true, 18 * 1024 * mib},
		{"learned monitoring", Stats{Model: "RTX 4060", TotalMiB: 8191, Learning: true}, true, 8191*mib*75/100 - 31*size},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := &idleBoard{monitorBoard: &monitorBoard{board: openGPU()}, totalBytes: uint64(tc.card.TotalMiB) * mib}
			defer g.close()
			s := &test{gpu: g, telemetry: tc.card, live: tc.live}
			if tc.live && tc.card.Learning {
				s.held = make([]*block, 31)
			}
			for _, sample := range []struct {
				free  uint64
				load  int
				quiet bool
			}{
				{tc.need, 24, true}, {tc.need - 1, 24, false},
				{tc.need, 25, false}, {tc.need - 1, 100, false},
			} {
				g.freeBytes, g.loadPct = sample.free, sample.load
				quiet, r := s.isIdle()
				if quiet != sample.quiet || r.LoadPercent != sample.load || r.RequiredMiB != int((tc.need+mib-1)/mib) {
					t.Fatal("idle comparison changed", sample, quiet, r)
				}
				if tc.live {
					if s.telemetry != tc.card {
						t.Fatal("monitoring published a pre-scan reading")
					}
					continue
				}
				if s.telemetry.FreeMiB != int(sample.free/mib) {
					t.Fatal("reported free memory differs from the checked sample")
				}
				a := s.telemetry
				a.Idle = r
				if quiet {
					a.IdleChecks = 1
				}
				raw, err := json.Marshal(a)
				must(err)
				if got, ok := ReadStats(string(raw)); !ok || got != a {
					t.Fatal("lost pre-scan reading", a, got)
				}
			}
		})
	}
}

func TestIdleReadingDetail(t *testing.T) {
	a := Stats{Model: "RTX 3090 Ti", TotalMiB: 24576, FreeMiB: 23552}
	if a.IdleDetail() != "" {
		t.Fatal("reported activity before first sample")
	}
	a.Idle = IdleReading{LoadPercent: 40, RequiredMiB: 22912}
	if msg := a.IdleDetail(); !strings.Contains(msg, "40%") || strings.Contains(msg, "VRAM") {
		t.Fatal("high load alone should not prompt a memory warning", msg)
	}
	a.FreeMiB = 22911
	if msg := a.IdleDetail(); !strings.Contains(msg, "1 MiB") || !strings.Contains(msg, "40%") {
		t.Fatal("missing one of two blockers", msg)
	}
	a.Idle.LoadPercent = 0
	if msg := a.IdleDetail(); !strings.Contains(msg, "1 MiB") || strings.Contains(msg, "%") {
		t.Fatal("incorrect memory advice", msg)
	}
	a.Idle.DesktopBusy = true
	if msg := a.IdleDetail(); !strings.Contains(msg, "desktop") || strings.Contains(msg, "VRAM") {
		t.Fatal("desktop should take priority", msg)
	}
	a.Idle.DesktopBusy, a.FreeMiB, a.IdleChecks = false, 22912, 3
	if msg := a.IdleDetail(); !strings.Contains(msg, "3 of 4") {
		t.Fatal("missing quiet count", msg)
	}
}

func TestRejectInvalidIdleReading(t *testing.T) {
	base := Stats{Model: "RTX 3090 Ti", TotalMiB: 24576, FreeMiB: 22912, IdleChecks: 2, Idle: IdleReading{LoadPercent: 10, RequiredMiB: 22912}}
	for _, mutate := range []func(*Stats){
		func(a *Stats) { a.Idle.LoadPercent = -1 },
		func(a *Stats) { a.Idle.LoadPercent = 101; a.IdleChecks = 0 },
		func(a *Stats) { a.Idle.RequiredMiB-- },
		func(a *Stats) { a.Idle.RequiredMiB = 0; a.IdleChecks = 0 },
		func(a *Stats) { a.IdleChecks = 4 },
		func(a *Stats) { a.FreeMiB-- },
		func(a *Stats) { a.FreeMiB = a.TotalMiB + 1 },
		func(a *Stats) { a.Idle.DesktopBusy = true },
		func(a *Stats) { a.Idle.LoadPercent = 25 },
		func(a *Stats) { a.Round = 1 },
		func(a *Stats) { a.Session = "20261221-000000.000" },
	} {
		a := base
		mutate(&a)
		raw, err := json.Marshal(a)
		must(err)
		if _, ok := ReadStats(string(raw)); ok {
			t.Fatal("accepted invalid pre-scan reading", a)
		}
	}
}
