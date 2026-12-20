//go:build simulation

package main

import "testing"

// Reconstruct allocation-order signatures, not physical addresses. Each fixture
// represents a fresh 1,304-buffer discovery round. Never apply a verification
// round's shifted indices directly to the discovery round.
func TestReplayDiscoveryPlans(t *testing.T) {
	type fault struct {
		index, hits int
		words       int64
		mask, bins  uint32
	}
	const lanes = 0x00ff00ff
	for _, tc := range []struct {
		name           string
		anchor         int
		core, sporadic []fault
	}{
		{"v20", 363, []fault{
			{363, 34, 138032, lanes, 0x3ffc}, {366, 68, 277508, lanes, 0x3ffc},
			{369, 68, 277562, lanes, 0x3fb4}, {372, 34, 138119, lanes, 0x3fb4},
		}, []fault{{417, 21, 2411, lanes, 0x05dc}}},
		{"v21", 364, []fault{
			{364, 34, 138118, lanes, 0x3ffc}, {367, 68, 277575, lanes, 0x3ffc},
			{370, 68, 277576, lanes, 0x3fb4}, {373, 34, 138208, lanes, 0x3fb4},
		}, []fault{{418, 1, 23, 0x00ef00a1, 0x0018}}},
		{"v22", 364, []fault{
			{364, 34, 138120, lanes, 0x3ffc}, {367, 68, 277571, lanes, 0x3ffc},
			{370, 68, 277584, lanes, 0x3fb4}, {373, 34, 138218, lanes, 0x3fb4},
		}, []fault{{418, 2, 179, 0x00ff006f, 0x0118}}},
		{"split-no-secondary", 401, []fault{
			{401, 34, 47488, lanes, 0xf000}, {402, 34, 90617, lanes, 0x00ff},
			{404, 68, 104084, lanes, 0xf000}, {405, 68, 173477, lanes, 0x00ff},
			{407, 68, 103987, lanes, 0xd000}, {408, 68, 172281, lanes, 0x00fe},
			{410, 34, 51703, lanes, 0xd000}, {411, 34, 86344, lanes, 0x00fe},
		}, nil},
		{"split-both", 394, []fault{
			{394, 34, 17246, lanes, 0xc000}, {395, 34, 120436, lanes, 0x03ff},
			{397, 68, 52033, lanes, 0xc000}, {398, 68, 225425, lanes, 0x03ff},
			{400, 68, 34682, lanes, 0x4000}, {401, 68, 242802, lanes, 0x03fb},
			{403, 34, 17247, lanes, 0x4000}, {404, 34, 120842, lanes, 0x03fb},
		}, []fault{{448, 10, 1314, lanes, 0xc000}, {449, 15, 1338, lanes, 0x0011}}},
		{"study-cycle1", 387, []fault{
			{387, 34, 138114, lanes, 0x0fff}, {390, 68, 277582, lanes, 0x0fff},
			{393, 68, 277416, lanes, 0x0fed}, {396, 34, 137991, lanes, 0x0fed},
		}, []fault{{441, 4, 141, 0xff, 0x0040}}},
		{"study-cycle2", 387, []fault{
			{387, 34, 138129, lanes, 0x0fff}, {390, 68, 277587, lanes, 0x0fff},
			{393, 68, 277470, lanes, 0x0fed}, {396, 34, 138085, lanes, 0x0fed},
		}, []fault{{441, 1, 83, 0x00ff00ef, 0x0006}}},
		{"study-cycle9", 387, []fault{
			{387, 34, 138096, lanes, 0x0fff}, {390, 68, 277542, lanes, 0x0fff},
			{393, 68, 277438, lanes, 0x0fed}, {396, 34, 138008, lanes, 0x0fed},
		}, []fault{{441, 1, 5, 0x25, 0x0040}}},
		{"study-capture", 387, []fault{
			{387, 34, 138104, lanes, 0x0fff}, {390, 68, 277565, lanes, 0x0fff},
			{393, 68, 277385, lanes, 0x0fed}, {396, 34, 138009, lanes, 0x0fed},
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Exercise every subset, especially the case in which the intermittent
			// error does not recur until after discovery has selected its hold.
			for subset := 0; subset < (1 << len(tc.sporadic)); subset++ {
				ds := make([]*block, 1304)
				for i := range ds {
					ds[i] = &block{round: 1, index: i, checks: 68}
				}
				add := func(f fault) {
					d := ds[f.index]
					d.hits, d.errors, d.mask, d.bins = f.hits, f.words, f.mask, f.bins
				}
				for _, f := range tc.core {
					add(f)
				}
				for j, f := range tc.sporadic {
					if subset&(1<<j) != 0 {
						add(f)
					}
				}
				p, err := derivePlan(ds)
				if err != nil {
					t.Fatalf("subset %b: %v", subset, err)
				}
				if p.anchor != tc.anchor || p.first < 0 || p.last >= len(ds) || p.last-p.first+1 != 112 {
					t.Fatalf("subset %b: got anchor %d, inclusive range %d..%d", subset, p.anchor, p.first, p.last)
				}
				for i, d := range ds {
					wantSecondary := i >= tc.anchor+53 && i <= tc.anchor+56
					if p.secondary(i) != wantSecondary {
						t.Fatalf("subset %b: unexpected secondary classification at %d", subset, i)
					}
					if (d.hits > 0 || wantSecondary) && (i < p.first || i > p.last) {
						t.Fatalf("subset %b: index %d outside hold %d..%d", subset, i, p.first, p.last)
					}
				}
				for _, f := range tc.sporadic {
					if !p.secondary(f.index) {
						t.Fatalf("subset %b: intermittent index %d not covered", subset, f.index)
					}
				}
			}
		})
	}
}
