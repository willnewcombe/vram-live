package worker

import (
	"fmt"
	"math/bits"
	"slices"
)

// A trace belongs to one allocation in one 64-sweep comparison. A hot
// buffer cannot lend evidence to a quiet 1 MiB bin in the same buffer.
// The kernel's XOR mask is a union across the buffer, not a mask per bin.
type learningTrace struct {
	passes     [size / mib]uint64
	bins, mask uint32
	words      int64
	next       int
}

// Record the clean sweeps too. A skipped, duplicated or malformed result
// invalidates the whole trace, even if all later sweeps look plausible.
func (t *learningTrace) add(pass int, o observation) {
	if pass < 0 || pass >= nativePasses || pass != t.next {
		t.next = -1
		return
	}
	t.next++
	if o == (observation{}) {
		return
	}
	n := uint32(bits.OnesCount32(o.bins))
	if o.mask == 0 || n == 0 || o.bins>>len(t.passes) != 0 ||
		o.first/(mib/4) != uint32(bits.TrailingZeros32(o.bins)) ||
		o.count < n || o.count > n*(mib/4)-o.first%(mib/4) {
		t.next = -1
		return
	}
	t.words += int64(o.count)
	t.bins |= o.bins
	t.mask |= o.mask
	for b := o.bins; b != 0; b &= b - 1 {
		t.passes[bits.TrailingZeros32(b)] |= uint64(1) << pass
	}
}

const (
	learnMinHits       = 16
	learnMinHalf       = 4
	maxLearnedClusters = 4
	maxLearnedFaulty   = 16
	maxLearnedRegions  = 128
)

func (t *learningTrace) repeated() bool {
	if t.next != nativePasses {
		return false
	}
	var bins uint32
	var minimumWords int64
	for j, hits := range t.passes {
		if hits == 0 {
			continue
		}
		bins |= 1 << j
		minimumWords += int64(bits.OnesCount64(hits))
		if bits.OnesCount64(hits) < learnMinHits ||
			bits.OnesCount32(uint32(hits)) < learnMinHalf ||
			bits.OnesCount32(uint32(hits>>32)) < learnMinHalf {
			return false
		}
	}
	return t.bins == bins && (bins == 0) == (t.mask == 0) &&
		t.words >= minimumWords && t.words <= minimumWords*(mib/4)
}

// The first four host checks contribute to the aggregates. Their errors
// must all be accounted for by the GPU observations as well.
func (t *learningTrace) matchesDiscovery(d *block) bool {
	var failed uint64
	for _, hits := range t.passes {
		failed |= hits
	}
	hostHits := d.hits - bits.OnesCount64(failed)
	hostWords := d.errors - t.words
	return t.next == nativePasses && failed == d.gpuHits &&
		hostHits >= 0 && hostHits <= Passes-nativePasses &&
		hostWords >= int64(hostHits) && hostWords <= int64(hostHits*bits.OnesCount32(d.bins))*(mib/4) &&
		t.bins == d.bins && t.mask == d.mask
}

// No addresses are exported or carried to the next session. The snapshot
// guards against changing the selection or rewriting its evidence later.
type learnedPlan struct {
	indices                   []int
	regions, faulty, clusters int
	sample                    int
	model                     string
	baseline                  []block
}

// Count the union of mandatory +/-4 windows in ascending allocation order.
// Overlapping windows only add the distance between the two failures.
type learnedFootprint struct {
	required, clusters, previous int
}

func (f *learnedFootprint) include(index int) {
	const window = 2*edgeGuard + 1
	if f.clusters == 0 || index-f.previous >= window {
		f.clusters++
		f.required += window
	} else {
		f.required += index - f.previous
	}
	f.previous = index
}

func (f learnedFootprint) reservation(model string, sample int) int {
	limit := min(holdLimit, sample/10)
	if f.required == 0 || f.required > limit {
		return 0
	}
	if model == holdModel {
		// Keep the original size even when manually learning on a 3090 Ti.
		return limit
	}
	// A second guard's worth of headroom per group is a conservative
	// sizing heuristic. Only these extra slots may shrink to fit the cap.
	// The margin is in allocation order and makes no placement guarantee.
	return min(limit, f.required+2*edgeGuard*f.clusters)
}

func learnPlan(ds []*block, model string) (learnedPlan, error) {
	if architecture(model) == 0 {
		return learnedPlan{}, fmt.Errorf("Learning requires a supported desktop GPU.")
	}
	if len(ds) == 0 || len(ds) > maxBlocks {
		return learnedPlan{}, fmt.Errorf("Invalid learning sample size.")
	}
	p := learnedPlan{sample: len(ds), model: model}
	var footprint learnedFootprint
	faults := make([]int, 0, maxLearnedFaulty)
	seen := make(map[uintptr]bool, len(ds))
	for i, d := range ds {
		if !d.validDiscovery() || d.index != i || d.kept || d.ptr == 0 || seen[d.ptr] {
			return learnedPlan{}, fmt.Errorf("Invalid discovery data at buffer %d.", i)
		}
		seen[d.ptr] = true
		if !d.trace.matchesDiscovery(d) || !d.trace.repeated() {
			return learnedPlan{}, fmt.Errorf("Buffer %d lacks consistent repeat evidence. No hold.", i)
		}
		if d.hits == 0 {
			continue
		}
		if i < edgeGuard || i+edgeGuard >= len(ds) {
			return learnedPlan{}, fmt.Errorf("Too little room around buffer %d for both margins. No hold.", i)
		}
		footprint.include(i)
		faults = append(faults, i)
		p.regions += bits.OnesCount32(d.bins)
	}
	p.faulty = len(faults)
	p.clusters = footprint.clusters
	if p.faulty == 0 {
		return learnedPlan{}, fmt.Errorf("No repeatable errors found. Nothing to hold.")
	}
	if p.faulty > maxLearnedFaulty || p.regions > maxLearnedRegions || p.clusters > maxLearnedClusters {
		return learnedPlan{}, fmt.Errorf("Errors too widespread to learn a local pattern. No hold.")
	}

	// Distance is in this scan's allocation order only. Reserve every
	// affected buffer and its four neighbours on either side first, then
	// fill the remaining budget with nearest neighbours, lower index first.
	// Leaving at least 90% for fresh allocations keeps round two comparable.
	budget := footprint.reservation(model, len(ds))
	if budget == 0 {
		return learnedPlan{}, fmt.Errorf("Errors and their margins exceed the hold budget. No hold.")
	}
	order, distance := make([]int, len(ds)), make([]int, len(ds))
	for i := range ds {
		order[i], distance[i] = i, len(ds)
		for _, f := range faults {
			distance[i] = min(distance[i], max(i-f, f-i))
		}
	}
	slices.SortStableFunc(order, func(i, j int) int { return distance[i] - distance[j] })
	p.indices = order[:budget:budget]
	slices.Sort(p.indices)
	p.baseline = make([]block, budget)
	for k, i := range p.indices {
		p.baseline[k] = *ds[i]
		p.baseline[k].kept = true
	}
	return p, nil
}

// Compare each full probe with the original discovery independently.
// Never train on verification errors, even if they also repeat later.
func (p learnedPlan) verify(held []*block, traces []learningTrace) error {
	if architecture(p.model) == 0 || p.sample <= 0 || p.sample > maxBlocks || len(held) == 0 ||
		len(held) > min(holdLimit, p.sample/10) || len(p.indices) != len(held) ||
		len(p.baseline) != len(held) || len(traces) != len(held) {
		return fmt.Errorf("Incomplete learned hold or probe.")
	}
	var footprint learnedFootprint
	regions, faulty := 0, 0
	for k, d := range held {
		if d == nil || !d.kept || *d != p.baseline[k] || d.index != p.indices[k] ||
			d.index < 0 || d.index >= p.sample || (k > 0 && d.index <= p.indices[k-1]) {
			return fmt.Errorf("Learned selection changed at position %d.", k)
		}
		trace := &traces[k]
		if !trace.repeated() || trace.bins != d.bins || trace.mask != d.mask {
			return fmt.Errorf("Fault pattern changed or did not repeat at buffer %d.", d.index)
		}
		if d.hits == 0 {
			continue
		}
		if k < edgeGuard || k+edgeGuard >= len(held) ||
			p.indices[k-edgeGuard] != d.index-edgeGuard || p.indices[k+edgeGuard] != d.index+edgeGuard {
			return fmt.Errorf("Missing learned margins around buffer %d.", d.index)
		}
		footprint.include(d.index)
		faulty++
		regions += bits.OnesCount32(d.bins)
		for b := d.bins; b != 0; b &= b - 1 {
			j := bits.TrailingZeros32(b)
			shared := d.trace.passes[j] & trace.passes[j]
			if uint32(shared) == 0 || (shared>>32) == 0 {
				return fmt.Errorf("Failing sweeps changed in buffer %d, region %d.", d.index, j)
			}
		}
	}
	if faulty == 0 || faulty != p.faulty || regions != p.regions || footprint.clusters != p.clusters ||
		len(held) != footprint.reservation(p.model, p.sample) {
		return fmt.Errorf("Invalid learned pattern counts.")
	}
	return nil
}
