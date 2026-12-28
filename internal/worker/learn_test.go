//go:build simulation

package worker

import (
	"math/bits"
	"slices"
	"testing"
)

const everyFourth uint64 = 0x1111111111111111

func patternBlock(index int, bins, mask uint32, fails uint64) *block {
	d := &block{
		ptr: uintptr(1000 + index), index: index, round: 1, checks: Passes,
		hits: bits.OnesCount64(fails), gpuHits: fails, bins: bins, mask: mask,
	}
	for i := 0; i < nativePasses; i++ {
		var o observation
		if fails&(1<<i) != 0 {
			o = observation{
				bins: bins, mask: mask, count: uint32(bits.OnesCount32(bins)),
				first: uint32(bits.TrailingZeros32(bins)) * (mib / 4),
			}
			d.errors += int64(o.count)
		}
		d.trace.add(i, o)
	}
	return d
}

func patternSample(n int, faults ...int) []*block {
	ds := make([]*block, n)
	for i := range ds {
		ds[i] = patternBlock(i, 0, 0, 0)
	}
	for _, i := range faults {
		ds[i] = patternBlock(i, 1, 0x80000000, everyFourth)
	}
	return ds
}

func TestLearnSingleBitAndSparseGroups(t *testing.T) {
	for _, tc := range []struct {
		n, groups, budget int
		faults            []int
	}{
		{256, 1, 17, []int{18}},
		{256, 2, 25, []int{4, 251}},
		{703, 2, 43, []int{26, 34, 144, 145}},
		{1304, 4, 68, []int{17, 412, 942, 1284}},
	} {
		ds := patternSample(tc.n, tc.faults...)
		p, err := learnPlan(ds, "RTX 4090")
		if err != nil || len(p.indices) != tc.budget || p.clusters != tc.groups ||
			p.faulty != len(tc.faults) || p.regions != len(tc.faults) {
			t.Fatalf("sample %d, faults %v: held %d in %d groups, err %v", tc.n, tc.faults, len(p.indices), p.clusters, err)
		}
		for _, i := range tc.faults {
			for j := i - 4; j <= i+4; j++ {
				if !slices.Contains(p.indices, j) {
					t.Fatalf("dropped buffer %d or its margins", i)
				}
			}
		}
		again, err := learnPlan(ds, "RTX 4090")
		if err != nil || !slices.Equal(again.indices, p.indices) || !slices.IsSorted(p.indices) {
			t.Fatal("selection changes with same input")
		}
		for k, i := range p.indices {
			if ds[i].kept || k > 0 && p.indices[k-1] == i {
				t.Fatal("duplicate or prematurely retained buffer")
			}
		}
	}
	ds := patternSample(260, 120)
	p, err := learnPlan(ds, holdModel)
	if err != nil || p.indices[0] != 107 || p.indices[len(p.indices)-1] != 132 {
		t.Fatal("expected equal distances to prefer lower buffer index", err)
	}
}

func TestLearnRejectInvalidTrace(t *testing.T) {
	var broken []learningTrace
	for _, o := range []observation{
		{first: 1}, {count: 1, bins: 1}, {count: 1, mask: 1}, {count: 1, mask: 1, bins: 3},
		{count: 1, mask: 1, bins: 2}, {count: 1, mask: 1, bins: 1 << 16, first: size / 4},
		{count: 2, mask: 1, bins: 1, first: mib/4 - 1},
	} {
		var tr learningTrace
		tr.add(0, o)
		for i := 1; i < nativePasses; i++ {
			tr.add(i, observation{})
		}
		broken = append(broken, tr)
	}
	for _, pass := range []int{-1, 10, 63, 64} {
		tr := patternBlock(0, 0, 0, 0).trace
		tr.add(pass, observation{})
		broken = append(broken, tr)
	}
	var dropped learningTrace
	for i := 0; i < nativePasses; i++ {
		if i != 28 {
			dropped.add(i, observation{})
		}
	}
	broken = append(broken, dropped)
	for i, tr := range broken {
		if tr.repeated() {
			t.Errorf("accepted malformed trace %d", i)
		}
	}
}

func TestLearnRejectIncompleteOrWeakEvidence(t *testing.T) {
	for _, tc := range []struct {
		name   string
		damage func([]*block)
	}{
		{"nil", func(ds []*block) { ds[210] = nil }},
		{"prematurely held", func(ds []*block) { ds[21].kept = true }},
		{"duplicate", func(ds []*block) { ds[22].ptr = ds[21].ptr }},
		{"nil pointer", func(ds []*block) { ds[22].ptr = 0 }},
		{"wrong index", func(ds []*block) { ds[21].index++ }},
		{"incomplete host", func(ds []*block) { ds[21].checks-- }},
		{"incomplete GPU", func(ds []*block) { ds[21].trace.next-- }},
		{"contradictory GPU hits", func(ds []*block) { ds[32].gpuHits = 0 }},
		{"contradictory words", func(ds []*block) { ds[32].errors++ }},
		{"isolated", func(ds []*block) { ds[202] = patternBlock(202, 1, 1, 1) }},
		{"one missing", func(ds []*block) { ds[32] = patternBlock(32, 1, 1, everyFourth-1) }},
		{"early only", func(ds []*block) { ds[32] = patternBlock(32, 1, 1, 0xffffffff) }},
		{"late only", func(ds []*block) { ds[32] = patternBlock(32, 1, 1, 0xffffffff00000000) }},
		{"too few late", func(ds []*block) { ds[32] = patternBlock(32, 1, 1, 0x7ffffffff) }},
		{"CPU only", func(ds []*block) { d := ds[21]; d.hits, d.errors, d.mask, d.bins = 1, 1, 1, 1 }},
		{"CPU extra bin", func(ds []*block) { d := ds[32]; d.hits++; d.errors++; d.bins |= 4 }},
		{"CPU extra bit", func(ds []*block) { d := ds[32]; d.hits++; d.errors++; d.mask |= 2 }},
		{"buried weak bin", func(ds []*block) {
			d := ds[32]
			d.trace.passes[1] = 1
			d.trace.bins |= 2
			d.bins |= 2
			d.trace.words++
			d.errors++
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ds := patternSample(256, 32)
			tc.damage(ds)
			if p, err := learnPlan(ds, "RTX 4090"); err == nil || len(p.indices) != 0 {
				t.Fatal("invalid learning sample retained")
			}
		})
	}
}

func TestLearnRejectDiffuseOrUncovered(t *testing.T) {
	bins := patternSample(1304)
	for i := 10; i < 19; i++ {
		bins[i] = patternBlock(i, 65535, 1, everyFourth)
	}
	for _, ds := range [][]*block{
		nil, patternSample(256), patternSample(256, 3), patternSample(256, 252),
		patternSample(256, 11, 80, 160), // Three nine-buffer windows exceed 25.
		patternSample(1304, 100, 150, 200, 250, 300),
		patternSample(1304, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26),
		bins,
	} {
		if p, err := learnPlan(ds, "RTX 4090"); err == nil || len(p.indices) > 0 {
			t.Fatal("accepted diffuse or uncovered pattern", p.indices)
		}
	}
}

func TestLearnLimitsInclusive(t *testing.T) {
	// Four groups in unrelated parts of discovery. Every group has four
	// faulty buffers, each with eight failing regions. Four failures in
	// one half and twelve in the other still reach both thresholds.
	ds := patternSample(1304)
	for _, base := range []int{4, 108, 812, 1296} {
		for i := base; i < base+4; i++ {
			ds[i] = patternBlock(i, 0xff00, 1, 0x00000fff0000000f)
		}
	}
	p, err := learnPlan(ds, "RTX 4090")
	if err != nil || p.regions != 128 || p.faulty != 16 || p.clusters != 4 || len(p.indices) != 80 {
		t.Fatal(err, p.regions, p.faulty, p.clusters, len(p.indices))
	}
	ds[4] = patternBlock(4, 0xff01, 1, 0x00000fff0000000f)
	if _, err := learnPlan(ds, "RTX 4090"); err == nil {
		t.Fatal("accepted the 129th region")
	}
}

func TestLearnVerify(t *testing.T) {
	for _, tc := range []struct {
		name   string
		damage func(*learnedPlan, []*block, []learningTrace, int)
	}{
		{"moved location", func(_ *learnedPlan, _ []*block, tr []learningTrace, k int) {
			tr[k] = patternBlock(0, 0x4001, 1, everyFourth).trace
		}},
		{"changed bit", func(_ *learnedPlan, _ []*block, tr []learningTrace, k int) {
			tr[k] = patternBlock(0, 0x8001, 2, everyFourth).trace
		}},
		{"lost bin", func(_ *learnedPlan, _ []*block, tr []learningTrace, k int) {
			tr[k] = patternBlock(0, 1, 1, everyFourth).trace
		}},
		{"different patterns in second half", func(_ *learnedPlan, _ []*block, tr []learningTrace, k int) {
			tr[k] = patternBlock(0, 0x8001, 1, 0x2222222211111111).trace
		}},
		{"extra nearby fault", func(_ *learnedPlan, _ []*block, tr []learningTrace, k int) {
			tr[k+1] = patternBlock(0, 1, 1, everyFourth).trace
		}},
		{"no repeat", func(_ *learnedPlan, _ []*block, tr []learningTrace, k int) { tr[k] = patternBlock(0, 0, 0, 0).trace }},
		{"weak repeat", func(_ *learnedPlan, _ []*block, tr []learningTrace, k int) {
			tr[k] = patternBlock(0, 0x8001, 1, everyFourth-1).trace
		}},
		{"incomplete", func(_ *learnedPlan, _ []*block, tr []learningTrace, k int) { tr[k+1].next-- }},
		{"mutated selection", func(p *learnedPlan, _ []*block, _ []learningTrace, k int) { p.indices[k]++ }},
		{"missing required neighbour", func(p *learnedPlan, held []*block, _ []learningTrace, k int) {
			// Even if the baseline is replaced too, the fourth neighbour
			// cannot be traded for a more distant reserve buffer.
			for i := k + edgeGuard; i < len(held); i++ {
				p.indices[i]++
				p.baseline[i].index++
				held[i].index++
			}
		}},
		{"duplicate allocation", func(_ *learnedPlan, held []*block, _ []learningTrace, k int) { held[k].ptr = held[k-1].ptr }},
		{"new allocation", func(_ *learnedPlan, held []*block, _ []learningTrace, k int) { held[k].ptr = 99 }},
		{"released", func(_ *learnedPlan, held []*block, _ []learningTrace, k int) { held[k].kept = false }},
		{"missing", func(_ *learnedPlan, held []*block, _ []learningTrace, k int) { held[k] = nil }},
		{"rewritten evidence", func(_ *learnedPlan, held []*block, tr []learningTrace, k int) {
			held[k].mask = 2
			held[k].trace.mask = 2
			tr[k].mask = 2
		}},
		{"wrong count", func(p *learnedPlan, _ []*block, _ []learningTrace, k int) { p.clusters++ }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ds := patternSample(256, 40)
			ds[120] = patternBlock(120, 0x8001, 1, everyFourth)
			d := ds[120]
			d.hits += 2
			d.errors += 2 // Host observed errors in the same locations.
			p, err := learnPlan(ds, "RTX 4090")
			if err != nil || p.regions != 3 {
				t.Fatal(err, p.regions)
			}
			var held []*block
			var probes []learningTrace
			for _, i := range p.indices {
				ds[i].kept = true
				held = append(held, ds[i])
				probes = append(probes, ds[i].trace)
			}
			k := slices.Index(p.indices, 120)
			probes[k] = patternBlock(120, 0x8001, 1, everyFourth*3).trace
			if err := p.verify(held, probes); err != nil {
				t.Fatal(err)
			}
			if p.verify(held, probes[:len(probes)-1]) == nil || p.verify(held[1:], probes) == nil {
				t.Fatal("accepted truncated data")
			}
			short := p
			short.indices, short.baseline = p.indices[1:], p.baseline[1:]
			if short.verify(held[1:], probes[1:]) == nil {
				t.Fatal("accepted undersized hold with matching baseline")
			}
			tc.damage(&p, held, probes, k)
			if p.verify(held, probes) == nil {
				t.Fatal("accepted invalid verification")
			}
		})
	}
}
