//go:build simulation

package worker

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// Include the last fixed-width result, every possible expansion and the
// first refusal. The original secondary window remains tied to the anchor.
func TestOriginalWidthBoundaries(t *testing.T) {
	const anchor = 220
	for width := 128; width <= 161; width++ {
		far := anchor + width - 9
		ds := reportDiscovery(anchor, anchor+4, anchor+9, anchor+55, far)
		p, err := derivePlan(ds)
		if width == 161 {
			if err == nil || !strings.Contains(err.Error(), "161 buffers") || !strings.Contains(err.Error(), "2.5 GiB") {
				t.Fatal("missing width refusal", p, err)
			}
			continue
		}
		if err != nil || p != (plan{anchor - 4, far + 4, anchor}) || !p.shifted() ||
			!p.secondary(anchor+55) || !p.matchesSize(width) {
			t.Fatal(width, p, err)
		}
		if _, err := derivePlan(ds[:far+4]); err == nil {
			t.Fatal("lost outer margin at the discovery edge", width)
		}
		exact, err := derivePlan(ds[:far+5])
		if err != nil || exact != p {
			t.Fatal("rejected an exact fit", width, exact, err)
		}
		held := ds[p.first : p.last+1]
		seen := make([]uint32, width)
		for i, d := range held {
			d.kept = true
			seen[i] = d.bins
		}
		r := assess(p, held, seen)
		if !r.valid() || r.marginMatched != 1 || r.secondaryBins() != 1 || r.unexpected != 1 {
			t.Fatal(width, r)
		}
		// The monitoring map must include faults in the last tile as well.
		seen[width-1] = 0x8000
		s := &test{held: held, selection: p}
		s.rememberHeld(seen)
		if !s.unverified || !s.telemetry.Pending || s.telemetry.Tiles[width-1] != 'x' || s.reportedBins[width-1] != 0x8000 {
			t.Fatal("lost tail fault", width)
		}
		if assess(p, held[:width-1], seen[:width-1]).valid() {
			t.Fatal("accepted truncated selection", width)
		}
		// Removing a required failure must invalidate the proposed width.
		*ds[far] = block{index: far, round: 1, checks: Passes, kept: true}
		if assess(p, held, seen).valid() {
			t.Fatal("accepted unsupported selection", width)
		}
	}
}

func TestOriginalExpansionWithEarlyFault(t *testing.T) {
	// An intermittent fault within the original left margin can force an
	// expansion whose first buffer is identical to the normal selection.
	ds := reportDiscovery(300, 303, 306, 400)
	extraFailure(ds, 276, 1, 8)
	p, err := derivePlan(ds)
	if err != nil || p != (plan{272, 404, 300}) || !p.shifted() {
		t.Fatal("unmarked expansion", p, err)
	}
	if _, err := derivePlanWithin(ds, HeldBlocks); err == nil {
		t.Fatal("original hold could not have fit")
	}
	for _, i := range []int{421, 422} {
		faults := reportDiscovery(300, 303, 306, 420)
		extraFailure(faults, i, 1, 1)
		p, err := derivePlan(faults)
		if (err == nil) != (i == 421) || err == nil && p.last != i+4 {
			t.Fatal("weak outlier must be adjacent", i, p, err)
		}
	}
}

func TestOriginalExpandedSnapshots(t *testing.T) {
	for _, width := range []int{129, 160} {
		ds := reportDiscovery(300, 303, 306, 300+width-9)
		p, err := derivePlan(ds)
		if err != nil {
			t.Fatal(err)
		}
		s := &test{selection: p, held: ds[p.first : p.last+1], history: [][]*block{ds}, dir: t.TempDir(), telemetry: Stats{
			Model: holdModel, TotalMiB: 24576, Session: "20000101-120000.123", Round: 1, Sweep: Passes, CoreC: 57,
		}}
		seen := make([]uint32, width)
		for i, d := range s.held {
			d.kept = true
			seen[i] = d.bins
		}
		s.rememberHeld(seen)
		snap := s.snapshot(time.Now())
		snap.Session = s.telemetry.Session
		check := func(a Stats, want bool) {
			t.Helper()
			b, err := json.Marshal(a)
			got, ok := ReadStats(string(b))
			if err != nil || ok != want || ok && got != a {
				t.Fatal("wrong wire result", ok, want, a)
			}
		}
		check(snap, true)
		if snap.CompletedSweeps() != Passes || !snap.Shifted || snap.HeldMiB != width*16 {
			t.Fatal(snap)
		}
		snap.Round, snap.Pairs, snap.Stage = 2, 1, "Hold"
		snap.QuickBands[2] = TemperatureBand{Checks: 3, Extra: 1}
		check(snap, true)
		for _, damage := range []func(*Stats){
			func(a *Stats) { a.Model = "RTX 4090" },
			func(a *Stats) { a.Model = "" },
			func(a *Stats) { a.TotalMiB = 16384 },
			func(a *Stats) { a.First = maxBlocks - width + 1 },
			func(a *Stats) { a.First = -1 },
			func(a *Stats) { a.HeldMiB++ },
			func(a *Stats) { a.Tiles = a.Tiles[1:] },
			func(a *Stats) { a.Tiles = "." + a.Tiles[:width-1] },
			func(a *Stats) { a.Tiles = strings.Replace(a.Tiles, "m", "s", 1) },
			func(a *Stats) { a.Tiles = strings.ReplaceAll(a.Tiles, "x", ".") },
			func(a *Stats) { a.Tiles = strings.ReplaceAll(a.Tiles, "m", ".") },
			func(a *Stats) { a.Tiles += "."; a.HeldMiB += 16 },
			func(a *Stats) { a.Shifted = false },
			func(a *Stats) { a.Unexpected = 0 },
			func(a *Stats) { a.Round = 0 },
			func(a *Stats) { a.Session = "" },
			func(a *Stats) { a.ScanOnly = true },
			func(a *Stats) { a.Learning = true },
			func(a *Stats) { a.Tiles += strings.Repeat(".", 161-width); a.HeldMiB = 161 * 16 },
		} {
			a := snap
			damage(&a)
			check(a, false)
		}
		s.live, s.verifications, s.decision = true, 1, insideWarning()
		body := renderSession(t, s, "Hold", "Expanded hold", fmt.Sprintf("an extra %d MiB", (width-128)*16), fmt.Sprintf("%d × 16 MiB", width))
		if strings.Contains(body, "try gaming cautiously") || strings.Count(body, `title="Buffer `) != width {
			t.Fatal("incorrect expansion report")
		}
	}
}
