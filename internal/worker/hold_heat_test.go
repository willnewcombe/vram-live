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

func TestHoldHeatGate(t *testing.T) {
	base := time.Unix(1000, 0)
	for _, reason := range []string{"core", "memory", "gap", "clock", "missing"} {
		var g holdGate
		for sec := 0; sec <= 60; sec += 2 {
			now := base.Add(time.Duration(sec) * time.Second)
			core, memory := 75, 91
			if reason == "missing" {
				memory = 0
			}
			if reason == "gap" && (sec == 26 || sec == 28) {
				continue
			}
			if sec == 28 {
				switch reason {
				case "core", "missing":
					core++
				case "memory":
					memory++
				case "clock":
					now = base
				}
			}
			if g.ready(now, core, memory) != (sec == 60) {
				t.Fatal(reason, sec, g)
			}
		}
	}
}

type heatBoard struct {
	*monitorBoard
	core, calls                       int
	interruptOnWrite, heatAfterVerify bool
	session                           *test
}

func (b *heatBoard) temp() int { return b.core }

func (b *heatBoard) dispatch(p uintptr, slot int, seed, mode, verify uint32) {
	b.calls++
	b.monitorBoard.dispatch(p, slot, seed, mode, verify)
	if verify == 0 && b.interruptOnWrite || verify == 1 && b.heatAfterVerify {
		b.core = 80
		b.session.last = time.Time{}
	}
}

func heatFixture(t *testing.T) (*test, *heatBoard, *os.File, *os.File) {
	t.Helper()
	s, g, details, fresh := watchFixture(t)
	b := &heatBoard{monitorBoard: g, core: 80, session: s}
	s.gpu = b
	s.monitoring, s.verifications = true, 1
	s.telemetry = Stats{Model: "RTX 3090 Ti", TotalMiB: 24576, Round: 2, Sweep: Passes}
	s.dir = filepath.Join(s.dir, "20000101-000000.000")
	must(os.Mkdir(s.dir, 0700))
	s.discoveryStats()
	return s, b, details, fresh
}

func TestHoldHeatRetention(t *testing.T) {
	s, g, details, fresh := heatFixture(t)
	queueRecheck(s)
	var w watchSchedule
	w.resume(time.Now())
	var pausedAt int64
	ptrs := make([]uintptr, len(s.held))
	for i, d := range s.held {
		ptrs[i] = d.ptr
	}
	for tick, c := range []int{80, 84, 81, 80, 79, 76, 75, 75} {
		if tick == 1 {
			w.nextFresh = time.Now().Add(-freshPeriod)
		}
		s.last = time.Time{}
		g.core = c
		s.watchStep(&w, details, fresh, true)
		if tick == 0 {
			pausedAt = s.telemetry.HeatPauseUnix
		}
		if pausedAt == 0 || s.telemetry.HeatPauseUnix != pausedAt || s.telemetry.FreshDeferred != (tick > 0) {
			t.Fatal("incorrect heat timer or pending sample", s.telemetry)
		}
		if !s.telemetry.HeatPaused || s.stage != "Heat pause" || s.telemetry.HeatPauses != 1 || s.telemetry.HeatRechecks != 0 || g.calls != 0 || g.allocated != HeldBlocks || len(s.owners) != HeldBlocks || !s.unverified {
			t.Fatal("unexpected changes during heat pause", s.telemetry, g.calls)
		}
		for i, d := range s.held {
			if d.ptr != ptrs[i] || !s.owners[d.ptr] {
				t.Fatal("lost allocation", i)
			}
		}
		data, _ := json.Marshal(s.snapshot(time.Now()))
		if _, ok := ReadStats(string(data)); !ok {
			t.Fatal("invalid pause stats", string(data))
		}
	}
	// Rising temperatures partway through a recheck must abandon the
	// partial result and require the entire cooling interval again.
	g.interruptOnWrite = true
	w.resumption.since = time.Now().Add(-time.Minute)
	s.watchStep(&w, details, fresh, false)
	if g.calls == 0 || !s.telemetry.HeatPaused || !w.resumption.since.IsZero() || s.telemetry.HeatRechecks != 0 || s.liveProbes != 0 || !s.unverified {
		t.Fatal("reheating published incomplete evidence")
	}
	g.interruptOnWrite = false
	g.core = 75
	s.last = time.Time{}
	w.resumption.since, w.resumption.last = time.Now().Add(-time.Minute), time.Now()
	s.watchStep(&w, details, fresh, false)
	if s.telemetry.HeatPaused || s.telemetry.HeatRechecks != 1 || !s.unverified || s.liveProbes != 1 || s.stage != "Hold" || len(s.owners) != HeldBlocks || g.allocated != HeldBlocks {
		t.Fatal("failed to retain earlier warning", s.telemetry)
	}
	if s.telemetry.HeatPauseUnix != 0 || s.telemetry.LastProbeUnix < pausedAt || s.telemetry.LastFreshUnix != 0 ||
		!s.telemetry.FreshDeferred || w.nextFresh.After(time.Now()) || !w.quietSince.IsZero() || len(logs(t, fresh)) != 0 {
		t.Fatal("heat recheck postponed the fresh check or reported new fresh evidence")
	}
	if rows := logs(t, s.monitor); len(rows) != 1 || rows[0][13] != "64" {
		t.Fatal("not a full recheck", rows)
	}
}

func TestHoldHeatRelease(t *testing.T) {
	for _, reason := range []string{"85 core", "96 memory", "sensor lost", "clock", "user stop", "missing buffer", "extended", "scan"} {
		t.Run(reason, func(t *testing.T) {
			s, g, details, fresh := heatFixture(t)
			var w watchSchedule
			step := func() { s.watchStep(&w, details, fresh, false) }
			if reason == "extended" || reason == "scan" {
				if reason == "extended" {
					s.extraStart = time.Now()
				} else {
					s.live = false
				}
				expectStop(t, "80 C limit", step)
				return
			}
			step()
			s.last = time.Time{}
			want := ""
			switch reason {
			case "85 core":
				g.core = 85
				want = "85 C limit"
			case "96 memory":
				g.memoryC = 96
				want = "96 C limit"
			case "sensor lost":
				g.memoryC = 0
				want = "sensor lost"
			case "clock":
				s.last = time.Now().Add(-time.Minute)
				want = "Monitoring interrupted"
			case "user stop":
				close(s.stop)
				want = "User requested stop"
			case "missing buffer":
				s.release(s.held[0].ptr)
				want = "Incomplete hold"
			}
			expectStop(t, want, step)
		})
	}
}

func TestHoldHeatDuringFresh(t *testing.T) {
	for _, corrupt := range []bool{false, true} {
		s, g, details, fresh := heatFixture(t)
		g.core = 72
		g.interruptOnWrite = !corrupt
		g.heatAfterVerify, g.corruptFresh = corrupt, corrupt
		queueRecheck(s)
		w := watchSchedule{nextCheck: time.Now().Add(time.Hour), quietSince: time.Now().Add(-time.Minute), attempts: maxRechecks - 1}
		step := func() { s.watchStep(&w, details, fresh, false) }
		if corrupt {
			expectStop(t, "Fresh memory failed", step)
			if rows := logs(t, fresh); len(rows) != 1 || !strings.Contains(rows[0][1], "mismatch") || !s.caution {
				t.Fatal("lost fresh failure", rows)
			}
		} else {
			step()
			if !s.telemetry.HeatPaused || s.telemetry.Pending || !s.unverified || w.attempts != maxRechecks {
				t.Fatal("stale recheck state", w, s.telemetry)
			}
		}
		if len(s.owners) != HeldBlocks || s.testingFresh || g.allocated != HeldBlocks+64 {
			t.Fatal("fresh allocations leaked", g.allocated)
		}
	}
}
