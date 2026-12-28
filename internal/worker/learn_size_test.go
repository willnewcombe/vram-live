//go:build simulation

package worker

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAdaptiveReservations(t *testing.T) {
	// At the maximum 16 faults, a chain with one shared neighbour
	// between successive windows needs 129 buffers. Shorten one gap
	// by a single buffer to test the exact 2 GiB boundary.
	var chain []int
	for i := 0; i < 16; i++ {
		chain = append(chain, 300+i*8)
	}
	fits := append([]int(nil), chain...)
	fits[15]--
	for _, tc := range []struct {
		name, model         string
		total, sample, held int
		faults              []int
	}{
		{"one fault on Ampere", "RTX 3090", 24576, 1304, 17, []int{300}},
		{"one fault on Ada", "RTX 4090", 24576, 1304, 17, []int{300}},
		{"manual 3090 Ti", holdModel, 24576, 1304, 128, []int{300}},
		{"manual 3090 Ti partial", holdModel, 24576, 1029, 102, []int{300}},
		{"overlapping guards", "RTX 4090", 24576, 1304, 25, []int{300, 308}},
		{"disjoint guards", "RTX 4090", 24576, 1304, 34, []int{300, 309}},
		{"distant groups", "RTX 4090", 24576, 1304, 34, []int{4, 1299}},
		{"truncate optional margin only", "RTX 4060", 8192, 319, 31, []int{50, 250}},
		{"exact sample limit", "RTX 4060", 8192, 270, 27, []int{4, 90, 260}},
		{"would omit one guard", "RTX 4060", 8192, 269, 0, []int{4, 90, 260}},
		{"exact absolute limit", "RTX 4090", 24576, 1304, 128, fits},
		{"above absolute limit", "RTX 4090", 24576, 1304, 0, chain},
		{"unsupported model", "RTX 4090 Laptop GPU", 16384, 768, 0, []int{300}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ds := patternSample(tc.sample, tc.faults...)
			p, err := learnPlan(ds, tc.model)
			if (err != nil) != (tc.held == 0) || len(p.indices) != tc.held {
				t.Fatalf("want %d retained, got %d, err %v", tc.held, len(p.indices), err)
			}
			if tc.held == 0 {
				return
			}
			held := make([]*block, tc.held)
			traces := make([]learningTrace, tc.held)
			tiles := []byte(strings.Repeat(".", tc.held))
			for k, i := range p.indices {
				if len(tc.faults) == 1 && i != tc.faults[0]-tc.held/2+k {
					t.Fatalf("unexpected neighbour at %d: %d", k, i)
				}
				ds[i].kept = true
				held[k], traces[k] = ds[i], ds[i].trace
				if ds[i].hits > 0 {
					tiles[k] = 'm'
				}
			}
			if err := p.verify(held, traces); err != nil {
				t.Fatal(err)
			}
			a := Stats{
				Model: tc.model, TotalMiB: tc.total, TestedMiB: 16 * tc.sample, HeldMiB: 16 * tc.held,
				Learning: true, Session: "20000101-000000.000", Stage: "Hold", LastProbe: "00:00:01",
				Round: 2, Sweep: Passes, Pairs: 1, CoreC: 42, Tiles: string(tiles),
				Faulty: len(tc.faults), Primary: p.regions, Total: p.regions, Clusters: p.clusters,
			}
			wire, err := json.Marshal(a)
			must(err)
			if read, ok := ReadStats(string(wire)); !ok || !read.LearnedResult() {
				t.Fatal("tray rejected verified selection", a)
			}
		})
	}
}

func TestAdaptiveMapRejectsInconsistentEvidence(t *testing.T) {
	dots := func(n int) string { return strings.Repeat(".", n) }
	for _, tc := range []struct {
		name, model, tiles string
		groups             int
	}{
		{"too short", "RTX 4090", dots(8) + "m" + dots(7), 1},
		{"too long", "RTX 4090", dots(8) + "m" + dots(9), 1},
		{"legacy maximum", "RTX 4090", dots(64) + "m" + dots(63), 1},
		{"adaptive on 3090 Ti", holdModel, dots(8) + "m" + dots(8), 1},
		{"missing left guard", "RTX 4090", dots(3) + "m" + dots(13), 1},
		{"missing right guard", "RTX 4090", dots(13) + "m" + dots(3), 1},
		{"incorrect tile", "RTX 4090", dots(8) + "m" + dots(7) + "s", 1},
		{"wrong group count", "RTX 4090", dots(8) + "m" + dots(16) + "m" + dots(8), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			faults := strings.Count(tc.tiles, "m")
			a := Stats{
				Model: tc.model, Learning: true, TotalMiB: 24576, TestedMiB: 1304 * 16,
				Tiles: tc.tiles, HeldMiB: len(tc.tiles) * 16, Clusters: tc.groups,
				Faulty: faults, Total: faults, Round: 1, Sweep: Passes,
			}
			wire, err := json.Marshal(a)
			must(err)
			if _, ok := ReadStats(string(wire)); ok {
				t.Fatal("malformed map accepted", a)
			}
		})
	}
}
