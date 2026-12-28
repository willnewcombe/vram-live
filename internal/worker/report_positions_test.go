//go:build simulation

package worker

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestOriginalDiscoveryTemperaturesOnRefusal(t *testing.T) {
	ds := reportDiscovery(200, 203, 206, 254, 300, 450)
	// Exercise the top bit of the 64-sweep mask and gaps in readings.
	ds[200].gpuHits, ds[254].gpuHits = 1, 1
	ds[300].gpuHits = 1<<2 | 1<<63
	ds[450].gpuHits = 1<<1 | 1<<63
	s := &test{dir: t.TempDir(), history: [][]*block{ds}, selectionFailed: true, telemetry: Stats{Model: holdModel}}
	hit := []observation{{count: 3}}
	s.timeline.discoverySweep(4, 75, hit) // no sensor reading
	s.timeline.reading(time.Now(), 63, 0)
	s.timeline.discoverySweep(-1, 63, hit)
	s.timeline.discoverySweep(0, 63, hit)
	s.timeline.discoverySweep(1, 63, hit)
	s.timeline.discoverySweep(2, 0, hit) // no matching core temperature
	s.timeline.reading(time.Now(), 75, 0)
	s.timeline.discoverySweep(1, 75, hit) // duplicate cannot change the band
	s.timeline.discoverySweep(63, 75, hit)
	s.timeline.discoverySweep(64, 75, hit)
	_, err := derivePlan(ds)
	if err == nil {
		t.Fatal("expected a refusal")
	}
	page := renderSession(t, s, err.Error(), "Discovery errors by core temperature", "3 / 64 GPU sweeps",
		"Discovery faults beyond the two expected patterns",
		"<td>450</td><td>+250</td><td>1 / 2</td><td>No sample</td><td>No sample</td><td>1 / 1</td><td><strong>2 / 3</strong>",
		"<td>300</td><td>+100</td><td>0 / 2</td><td>No sample</td><td>No sample</td><td>1 / 1</td><td><strong>1 / 3</strong>")
	if strings.Contains(page, "<td>254</td><td>+54</td>") || strings.Contains(page, "<td>200</td><td>+0</td>") ||
		strings.Contains(page, "Extra faults by core temperature") || s.selection != (plan{}) || len(s.held) != 0 {
		t.Fatal("mixed expected windows, discovery or hold outcomes")
	}
	ds[0].checks--
	page = renderSession(t, s, "Stopped", "Discovery pattern inconclusive", "3 / 64 GPU sweeps")
	if strings.Contains(page, "Discovery faults beyond") {
		t.Fatal("attributed positions before discovery completed")
	}
}

func TestQuickPositionsFromCompletedChecks(t *testing.T) {
	s, g, details, fresh := heatFixture(t)
	seen := make([]uint32, len(s.held))
	for i, d := range s.held {
		seen[i] = d.bins
	}
	seen[before+54] = 3 // predicted secondary faults are excluded
	g.core = 69
	s.logProbe(details, "Hold quick", seen, 5, 4)
	seen[before] |= 6
	seen[before+18] = 0xffff
	g.core = 70
	s.logProbe(details, "Hold quick", seen, 40, 4)
	s.logProbe(details, "Heat recheck full", seen, 40, 64)
	s.logProbe(details, "Loaded 2", seen, 40, 64)
	s.logProbe(details, "Hold full", seen, 40, 64)
	seen[before] = 1
	g.core = 75
	s.logProbe(details, "Hold quick", seen, 38, 4)
	seen[before+18] = 0
	// A quiet probe after faults counts in the denominator only.
	s.logProbe(details, "Hold quick", seen, 5, 4)
	if s.telemetry.QuickBands != ([4]TemperatureBand{{}, {1, 0}, {1, 1}, {2, 1}}) ||
		s.timeline.quickPositions[before] != (bandCounts{0, 0, 1, 0}) ||
		s.timeline.quickPositions[before+18] != (bandCounts{0, 0, 1, 1}) ||
		s.timeline.quickPositions[before+54].total() != 0 {
		t.Fatal("counted a region twice, pooled different checks or counted a past fault")
	}
	previous := s.telemetry
	page := renderSession(t, s, "Monitoring", "Where extra faults appeared during monitoring",
		"<strong>0 of 1</strong> quick checks below 70 °C and <strong>2 of 3</strong> at 70 °C or above.",
		"<td>391</td><td>+18</td><td>No sample</td><td>0 / 1</td><td>1 / 1</td><td>1 / 2</td><td><strong>2 / 4</strong>",
		"<td>373</td><td>+0</td><td>No sample</td><td>0 / 1</td><td>1 / 1</td><td>0 / 2</td><td><strong>1 / 4</strong>",
		"cannot prove a thermal cause")
	if strings.Contains(page, "Discovery errors by core temperature") || !s.unverified || s.telemetry != previous {
		t.Fatal("changed warning or mixed observation types")
	}
	// A heat interrupt can still raise a warning, but an incomplete probe
	// has no denominator and must not appear as a completed quick check.
	g.core = CoreLimitC
	w := watchSchedule{nextCheck: time.Now().Add(-time.Minute)}
	s.last = time.Time{}
	s.watchStep(&w, details, fresh, false)
	if !s.telemetry.HeatPaused || s.telemetry.QuickBands != previous.QuickBands {
		t.Fatal("heat pause counted as a check")
	}
}

func TestExpandedQuickPositionsAndBoundedTable(t *testing.T) {
	ds := reportDiscovery(150, 153, 156, 301)
	p, err := derivePlan(ds)
	if err != nil || p.count() != MaxOriginalBlocks {
		t.Fatal(p, err)
	}
	s := &test{selection: p, held: ds[p.first : p.last+1], verifications: 1,
		telemetry: Stats{Model: holdModel, TotalMiB: 24576, Round: 2, Sweep: Passes},
		dir:       "20240101-100000.000"}
	for _, d := range s.held {
		d.kept = true
	}
	s.discoveryStats()
	seen := make([]uint32, len(s.held))
	s.recordQuickCheck(60, seen)
	for i := range seen {
		seen[i] = 3
	}
	s.recordQuickCheck(60, seen)
	clear(seen)
	seen[len(seen)-1] = 2
	s.recordQuickCheck(60, seen)
	s.recordQuickCheck(60, seen[:HeldBlocks]) // incomplete
	s.recordQuickCheck(0, seen)
	s.recordQuickCheck(HoldLimitC, seen)
	data, err := json.Marshal(s.snapshot(time.Now()))
	if err != nil {
		t.Fatal(err)
	}
	got, ok := ReadStats(string(data))
	if !ok || got.QuickBands[0] != (TemperatureBand{3, 2}) || !got.Shifted {
		t.Fatal("lost temperature evidence for expanded hold", string(data))
	}
	var h bytes.Buffer
	s.writeQuickPositions(&h)
	page := h.String()
	if strings.Count(page, "<tr>") != 9 || !strings.Contains(page, "Showing the 8 most frequently affected buffers") ||
		!strings.Contains(page, "<tbody><tr><td>305</td><td>+155</td><td>2 / 3</td>") ||
		!strings.Contains(page, "<td>146</td><td>-4</td><td>1 / 3</td>") {
		t.Fatal("wrong top eight or discarded last buffer", page)
	}
}
