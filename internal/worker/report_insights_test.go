//go:build simulation

package worker

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func insightSession(t *testing.T, root, name string, ds []*block) *test {
	t.Helper()
	dir := filepath.Join(root, name)
	must(os.Mkdir(dir, 0700))
	return &test{
		dir: dir, start: time.Now(), history: [][]*block{ds},
		telemetry: Stats{Model: "RTX 4060", Learning: true, TotalMiB: 8192},
	}
}

func TestDiscoveryFaultProfiles(t *testing.T) {
	for _, tc := range []struct {
		want   string
		faults []int
		weak   bool
	}{
		{"No errors in discovery", nil, false},
		{"Repeated errors in one group", []int{16, 24}, false},
		{"Repeated errors in separate groups", []int{16, 25}, false},
		{"Repeated errors too close to a sample edge", []int{252}, false},
		{"Repeated errors exceed the reservation budget", []int{16, 25, 34}, false},
		{"Errors too widespread for local learning", []int{16, 25, 34, 75, 250}, false},
		{"Insufficient repeat evidence", []int{32}, true},
		{"Mixed repeat evidence", []int{32, 33}, true},
	} {
		t.Run(tc.want, func(t *testing.T) {
			ds := patternSample(256, tc.faults...)
			if tc.weak {
				// Fails frequently, but only during the first half.
				ds[32] = patternBlock(32, 1, 1, 0xffff)
			}
			s := insightSession(t, t.TempDir(), "20260102-090100.000", ds)
			s.selectionFailed = true
			status := s.telemetry
			page := renderSession(t, s, "Stopped", tc.want)
			if strings.Contains(page, "try gaming") || s.live || len(s.held) != 0 || s.telemetry != status {
				t.Error("classification changed verdict or recommended a game")
			}
		})
	}
	ds := reportDiscovery(100, 103, 106, 407)
	s := &test{dir: t.TempDir(), history: [][]*block{ds}, telemetry: Stats{Model: holdModel}}
	renderSession(t, s, "Stopped", "Repeated main group with outlying errors", "errors affected 1 buffer")
	ds[106].hits = 1
	renderSession(t, s, "Stopped", "Insufficient evidence for the main group")
}

func TestDiscoverySweepTemperatures(t *testing.T) {
	s := learningReportFixture(t)
	now := s.start
	fail := []observation{{count: 2}, {count: 1}}
	quiet := []observation{{}, {}}
	s.timeline.discoverySweep(0, 0, fail)
	s.timeline.discoverySweep(0, CoreLimitC, fail)
	s.timeline.discoverySweep(0, 57, nil)
	s.timeline.discoverySweep(0, 57, quiet)
	s.timeline.discoverySweep(1, 57, fail)
	// Count repeated sensor timestamps once, even across different sweeps.
	renderSession(t, s, learnedActive, "Only one band sampled", "2 / 64 GPU sweeps",
		"<td>Below 65 °C</td><td>1</td><td>1 / 2</td><td>1.50</td>")
	for i, core := range []int{65, 69, 70, 74, 75, 79} {
		s.timeline.reading(now.Add(time.Duration(i+1)*time.Second), core, 0)
		if core < 70 {
			s.timeline.discoverySweep(i+2, core, quiet)
		} else {
			s.timeline.discoverySweep(i+2, core, fail)
		}
	}
	page := renderSession(t, s, learnedActive,
		"Discovery errors by core temperature", "8 / 64 GPU sweeps",
		"<td>65–69 °C</td><td>2</td><td>0 / 2</td><td>0.00</td>",
		"<td>70–74 °C</td><td>2</td><td>2 / 2</td><td>3.00</td>",
		"<td>75 °C and up</td><td>2</td><td>2 / 2</td><td>3.00</td>",
		"cannot establish a cause or a safe limit")
	if strings.Contains(page, "Only one band sampled") || strings.Contains(page, "Extra faults by core") {
		t.Error("wrong temperature metric")
	}
}

func TestDiscoveryInterruptedProfile(t *testing.T) {
	ds := patternSample(256, 16)
	ds[17] = patternBlock(17, 1, 1, 1)
	s := &test{dir: t.TempDir(), history: [][]*block{ds}, telemetry: Stats{Model: "RTX 4070", ScanOnly: true}}
	ds[19].checks--
	s.timeline.reading(time.Now(), 70, 0)
	s.timeline.discoverySweep(0, 70, []observation{{count: 1}})
	page := renderDiagnostic(t, s, "Stopped", "1 / 64 GPU sweeps", "Discovery pattern inconclusive")
	if strings.Contains(page, "Compare discovery scans") || s.timeline.comparisons != nil {
		t.Fatal("interrupted discovery compared against history")
	}
	ds[19].checks++
	s.diagnosticComplete = true
	renderDiagnostic(t, s, "Complete", "Repeated and single-sweep errors", "1 of 2 affected buffers failed more than once")
}

func TestDiscoveryRecurrenceAcrossDates(t *testing.T) {
	root := t.TempDir()
	add := func(name string, faulty ...int) *test {
		return insightSession(t, root, name, patternSample(320, faulty...))
	}
	for _, prior := range []*test{
		add("20251231-110000.000", 10, 14, 18),
		add("20260101-090000.000", 60, 64, 68, 100),
		add("20260101-120000.000", 72, 76, 81),
		add("20260101-190000.000"),
		add("20260102-080000.000", 15, 19, 23),
	} {
		renderSession(t, prior, "Stopped")
	}
	broken := add("20260102-080100.000", 42, 46, 50)
	broken.history[0][1].checks--
	renderSession(t, broken, "Stopped")
	current := add("20260102-090100.000", 42, 46, 50)
	renderSession(t, current, "Stopped", "5 comparable scans", "1 scan without errors",
		"Same relative pattern in 2 of 5 earlier scans", "An exact match appeared on 1 of 2 earlier dates",
		"Another 1 scan contained every current position plus other errors", "Matches compare only the spacing", "2 of 2 appeared on at least two earlier dates")
	// Cached summaries must stay valid while the rest of the report changes.
	renderSession(t, current, "Released", "5 comparable scans")
	single := add("20260102-110100.000", 101)
	renderSession(t, single, "Stopped")
	page := renderSession(t, add("20260102-120100.000", 75), "Stopped", "One region each",
		"Exactly one region failed in 1 of 7 earlier scans", "there is no spacing to compare")
	if strings.Contains(page, "Same pattern") {
		t.Fatal("alignment presented as evidence of recurrence")
	}
	renderSession(t, add("20260102-130100.000"), "Stopped", "Errors appeared in 7 of 8 earlier scans")
}

func TestDiscoveryRecurrenceBoundedAndDateWeighted(t *testing.T) {
	root := t.TempDir()
	// Most sessions repeat the same two additional positions, but only on
	// one earlier date. A much older exact match falls outside the search.
	for i := 0; i <= 25; i++ {
		name := fmt.Sprintf("20260202-0900%02d.000", i)
		faults := []int{100, 103, 106}
		if i == 0 {
			name = "20260131-090000.000"
		} else if i == 1 || i == 2 {
			name = fmt.Sprintf("20260201-0900%02d.000", i)
			faults = []int{120, 123, 127}
		}
		renderSession(t, insightSession(t, root, name, patternSample(256, faults...)), "Stopped")
	}
	current := insightSession(t, root, "20260203-090000.000", patternSample(256, 200, 203, 206))
	renderSession(t, current, "Stopped", "24 comparable scans", "Same relative pattern in 23 of 24 earlier scans",
		"1 of 2 appeared on at least two earlier dates")
	if p := current.timeline.comparisons; len(p.rows) != 8 || p.days != 2 || p.seen != 2 || p.exactDays != 1 {
		t.Fatalf("wrong comparison summary %+v", p)
	}
}
