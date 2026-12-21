//go:build simulation

package worker

import (
	"encoding/csv"
	"os"
	"strings"
	"testing"
	"time"
)

type monitorBoard struct {
	*board
	loadPct, memoryC               int
	noSpace, lowFree, corruptFresh bool
	allocated                      int
}

func (g *monitorBoard) load() int     { return g.loadPct }
func (g *monitorBoard) vramTemp() int { return g.memoryC }
func (g *monitorBoard) get() uintptr {
	if g.noSpace {
		return 0
	}
	g.allocated++
	return g.board.get()
}
func (g *monitorBoard) mem() (uint64, uint64) {
	if g.lowFree {
		return 18*1024*mib - 1, 24576 * mib
	}
	return g.board.mem()
}
func (g *monitorBoard) dispatch(p uintptr, slot int, seed, mode, verify uint32) {
	g.board.dispatch(p, slot, seed, mode, verify)
	if g.corruptFresh && verify == 0 && slot == 0 && p > 473 {
		g.m[p][1] ^= 1
	}
}

// Allocate scaled buffers at indices 345..472. The mock card's three
// primary faults are at pointers 374,377,380, one above the discovery indices.
func watchFixture(t *testing.T) (*test, *monitorBoard, *os.File, *os.File) {
	t.Helper()
	g := &monitorBoard{board: openGPU(), memoryC: 70}
	g.cfg = "fault"
	g.low = 346
	s := &test{gpu: g, owners: map[uintptr]bool{}, stop: make(chan os.Signal), start: time.Now(), live: true,
		dir: t.TempDir(), selection: plan{first: 345, anchor: 373, last: 345 + HeldBlocks - 1}, stats: make([]uint32, maxBlocks*stride),
		decision: decision{mode: diagnostic}}
	t.Cleanup(g.close)
	t.Cleanup(s.cleanup)
	for i := s.selection.first; i <= s.selection.last; i++ {
		d := &block{ptr: s.allocate(), round: 1, index: i, checks: Passes, kept: true}
		if i == 373 || i == 376 || i == 379 {
			d.hits, d.errors, d.bins, d.mask = Passes, Passes, 1, 1
		}
		s.held = append(s.held, d)
	}
	open := func(name string) *os.File {
		f := s.create(name)
		t.Cleanup(func() { f.Close() })
		return f
	}
	s.monitor = open("monitor.csv")
	return s, g, open("probes.csv"), open("fresh.csv")
}
func logs(t *testing.T, f *os.File) [][]string {
	t.Helper()
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(string(data))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// Reconstruct the allocation-order masks from a recorded quick probe.
// The old worker counted the 0x1000 margin bin as outside.
// The new worker retains all candidates and records the warning indefinitely.
func TestWorkerReplay438(t *testing.T) {
	s, g, details, _ := watchFixture(t)
	g.memoryC = 0 // memory sensor was unavailable on that run
	s.selection = plan{first: 344, anchor: 372, last: 344 + HeldBlocks - 1}
	primary := map[int]uint32{372: 0xf000, 373: 0x00ff, 375: 0xf000, 376: 0x00ff, 378: 0xd000, 379: 0x00fe, 381: 0xd000, 382: 0x00fe}
	seen := make([]uint32, HeldBlocks)
	for j, d := range s.held {
		d.index = s.selection.first + j
		d.hits, d.errors, d.mask = 0, 0, 0
		d.bins = primary[d.index]
		if d.bins != 0 {
			d.hits, d.errors, d.mask = 34, 138000, 0x00ff00ff
		}
		seen[j] = d.bins
	}
	s.discoveryStats()
	idx := func(i int) int { return i - s.selection.first }
	seen[idx(426)], seen[idx(427)], seen[idx(438)] = 0xf000, 0x00b7, 0x1000
	// Word totals and sweep counts are synthetic. V3.1 recorded only masks here.
	r := s.logProbe(details, "Hold quick", seen, 2345, 8)
	var w watchSchedule
	if !s.acceptProbe(&w, r) || r.main.matched != 44 || r.main.bins != 44 || r.main.seen != 8 || r.secondaryBins() != 10 || r.unexpected != 1 || r.outside != 0 {
		t.Fatal("unexpected result", r)
	}
	if mode, _ := s.mode(); mode != "unverified" || !s.telemetry.Pending || s.caution || len(s.owners) != HeldBlocks {
		t.Fatal("released or hid the warning", mode, s.telemetry)
	}
	if row := logs(t, s.monitor)[0]; len(row) != 15 || row[9] != "0" || row[10] != "N/A" || row[11] != "1" || row[12] != "2345" || row[13] != "8" {
		t.Fatal(row)
	}
	seen[idx(426)], seen[idx(427)], seen[idx(438)] = 0, 0, 0
	s.logProbe(details, "Hold quick", seen, 2100, 8)
	if mode, _ := s.mode(); mode != "unverified" || s.telemetry.Unexpected != 1 || s.telemetry.Tiles[idx(438)] != 'x' || s.telemetry.Tiles[idx(426)] != 's' || s.telemetry.Tiles[idx(372)] != 'm' || s.telemetry.Tiles[0] != '.' {
		t.Fatal("warning or history lost", mode, s.telemetry)
	}
}

func queueRecheck(s *test) {
	seen := make([]uint32, HeldBlocks)
	seen[438-s.selection.first] = 0x1000
	s.rememberHeld(seen)
}

func TestIdleRecheck(t *testing.T) {
	s, g, details, fresh := watchFixture(t)
	g.cfg = "inside"
	r := s.probe(details, "Hold", false)
	if !r.valid() || r.unexpected != 1 || !s.telemetry.Pending {
		t.Fatal(r, s.telemetry)
	}
	g.cfg = "fault"
	now := time.Now()
	w := watchSchedule{}
	w.idle(now, true)
	if s.revalidate(&w, details, fresh, now.Add(recheckIdle-time.Millisecond)) {
		t.Fatal("early recheck")
	}
	for _, busy := range []string{"busy", "low", "weak"} {
		g.loadPct, g.lowFree, w.misses = 0, false, 0
		w.idle(now, true)
		switch busy {
		case "busy":
			g.loadPct = 25
		case "low":
			g.lowFree = true
		case "weak":
			w.misses = 1
		}
		if s.revalidate(&w, details, fresh, now.Add(recheckIdle)) || w.attempts != 0 || g.allocated != HeldBlocks {
			t.Fatal(busy)
		}
		w.idle(now.Add(recheckIdle), false)
		now = now.Add(time.Minute)
	}
	w.misses = 0
	w.idle(now, true)
	if !s.revalidate(&w, details, fresh, now.Add(recheckIdle)) {
		t.Fatal("idle check missing")
	}
	if mode, msg := s.mode(); mode != "unverified" || !strings.Contains(msg, "1 GiB") || s.telemetry.Pending || s.caution || len(s.owners) != HeldBlocks || g.allocated != HeldBlocks+64 {
		t.Fatal(mode, msg, s.telemetry, len(s.owners), g.allocated)
	}
	if rows := logs(t, fresh); len(rows) != 1 || rows[0][1] != "recheck-sampled" || rows[0][2] != "1024" || rows[0][3] != "0" || rows[0][4] != "55" || rows[0][5] != "70" {
		t.Fatal(rows)
	}
	if rows := logs(t, s.monitor); len(rows) != 2 || rows[1][1] != "Recheck full" || rows[1][12] != "192" || rows[1][13] != "64" {
		t.Fatal(rows)
	}
	queueRecheck(s)
	w.idle(now, true)
	if s.revalidate(&w, details, fresh, now.Add(time.Hour)) || w.attempts != 1 {
		t.Fatal("unbounded rechecks")
	}
}

func TestRecheckFailure(t *testing.T) {
	for _, cause := range []string{"fresh", "lost", "metadata", "gap", "stop", "sensor", "thermal"} {
		t.Run(cause, func(t *testing.T) {
			s, g, details, fresh := watchFixture(t)
			queueRecheck(s)
			now := time.Now()
			w := watchSchedule{quietSince: now.Add(-recheckIdle)}
			var want string
			switch cause {
			case "fresh":
				g.corruptFresh = true
				want = "outside the hold"
			case "lost":
				g.cfg = ""
				want = "Main pattern lost"
			case "metadata":
				g.cfg = "invalid"
				want = "Invalid GPU test metadata"
			case "gap":
				s.last = now.Add(-time.Minute)
				want = "Monitoring interrupted"
			case "stop":
				close(s.stop)
				want = "User requested stop"
			case "sensor":
				s.memAvailable = true
				g.memoryC = 0
				want = "sensor lost"
			case "thermal":
				g.memoryC = 96
				want = "96 C limit"
			}
			expectStop(t, want, func() {
				defer s.cleanup()
				s.revalidate(&w, details, fresh, now)
			})
			if len(s.owners) != 0 || s.recheckResult != "" {
				t.Fatal("false completion or leak")
			}
			if cause == "fresh" {
				if rows := logs(t, fresh); !s.caution || len(rows) != 1 || rows[0][1] != "recheck-mismatch" || rows[0][3] != "1" || s.liveProbes != 0 {
					t.Fatal(rows)
				}
			}
			if (cause == "stop" || cause == "gap") && g.allocated != HeldBlocks {
				t.Fatal("allocated after stop")
			}
		})
	}
}

func TestRecheckLimit(t *testing.T) {
	s, g, details, fresh := watchFixture(t)
	queueRecheck(s)
	g.noSpace = true
	now := time.Now()
	var w watchSchedule
	for i := 1; i <= maxRechecks; i++ {
		w.idle(now, true)
		now = now.Add(recheckIdle)
		if !s.revalidate(&w, details, fresh, now) || w.attempts != i {
			t.Fatal("did not attempt", i)
		}
		w.resume(now)
		w.idle(now, true)
		if s.revalidate(&w, details, fresh, now.Add(freshPeriod-time.Millisecond)) {
			t.Fatal("retried too soon")
		}
		now = now.Add(freshPeriod)
	}
	queueRecheck(s)
	if mode, detail := s.mode(); mode != "unverified" || !strings.Contains(detail, "incomplete") || s.telemetry.Pending || s.revalidate(&w, details, fresh, now) {
		t.Fatal(mode, detail)
	}
	if rows := logs(t, fresh); len(rows) != maxRechecks || rows[0][1] != "recheck-skipped" || rows[0][2] != "0" {
		t.Fatal(rows)
	}
}

func TestWeakMainStillExpires(t *testing.T) {
	s, _, _, _ := watchFixture(t)
	queueRecheck(s)
	w := watchSchedule{}
	r := checkResult{main: evidence{3, 2, 4, 3, 0}, unexpected: 1}
	for i := 0; i < 2; i++ {
		if s.acceptProbe(&w, r) {
			t.Fatal("weak probe accepted")
		}
	}
	expectStop(t, "Main pattern lost", func() { s.acceptProbe(&w, r) })
}
