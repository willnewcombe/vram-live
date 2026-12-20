package main

import (
	"fmt"
	"math/bits"
)

// All positions count 16 MiB allocations made in *this* discovery round.
// There is no device address or previous session index in this plan.
const heldBlocks = 112
const before = 28
const active = "Both patterns repeated"
const diagnostic = "Second region reserved, match incomplete"

type plan struct{ first, last, anchor int }

func (p plan) secondary(i int) bool { return i >= p.anchor+53 && i <= p.anchor+56 }
func (p plan) primary(i int) bool   { return i >= p.anchor && i <= p.anchor+12 }
func (p plan) role(i int) string {
	switch {
	case i < p.first || i > p.last:
		return "released"
	case p.primary(i):
		return "main"
	case p.secondary(i):
		return "secondary"
	default:
		return "margin"
	}
}
func derivePlan(ds []*block) (plan, error) {
	anchor := -1
	strong := 0
	for i, d := range ds {
		if d == nil || d.index != i {
			return plan{}, fmt.Errorf("Invalid discovery order")
		}
		if d.hits >= 16 && d.errors >= 32 {
			if anchor < 0 {
				anchor = i
			}
			if i-anchor <= 12 {
				strong++
			}
		}
	}
	if strong < 3 {
		return plan{}, fmt.Errorf("No reproducible main cluster matching this 3090 Ti")
	}
	p := plan{first: anchor - before, last: anchor - before + heldBlocks - 1, anchor: anchor}
	if p.first < 0 || p.last >= len(ds) || heldBlocks > holdLimit {
		return plan{}, fmt.Errorf("Cannot cover both ranges with the required margin")
	}
	for _, d := range ds {
		if d.hits == 0 {
			continue
		}
		if d.bins == 0 || d.mask == 0 {
			return plan{}, fmt.Errorf("Invalid discovery evidence")
		}
		if !p.primary(d.index) && !p.secondary(d.index) {
			return plan{}, fmt.Errorf("Unexpected fault outside either target at chunk %d. No hold", d.index)
		}
	}
	return p, nil
}

// Demand repeat evidence for the main group. Treat the second window
// separately so a quiet intermittent fault can never look like confirmation.
type checkResult struct {
	main      evidence
	secondary [4]uint32
	outside   int
}

func (r checkResult) secondaryBins() int {
	n := 0
	for _, v := range r.secondary {
		n += bits.OnesCount32(v)
	}
	return n
}
func (r checkResult) overlaps(q checkResult) bool {
	for i, v := range r.secondary {
		if v&q.secondary[i] != 0 {
			return true
		}
	}
	return false
}
func (r checkResult) valid() bool { return r.outside == 0 && r.main.credible() && r.main.extra == 0 }
func assess(p plan, ds []*block, seen []uint32) checkResult {
	if len(ds) != heldBlocks || len(seen) != len(ds) {
		return checkResult{outside: 1}
	}
	var r checkResult
	for k, d := range ds {
		if d.index != p.first+k || !d.kept || seen[k]>>16 != 0 {
			r.outside++
			continue
		}
		if p.secondary(d.index) {
			r.secondary[d.index-p.anchor-53] = seen[k]
			continue
		}
		if !p.primary(d.index) || d.hits == 0 {
			if seen[k] != 0 {
				r.outside++
			}
			continue
		}
		r.main.bad++
		r.main.bins += bits.OnesCount32(d.bins)
		if d.bins&seen[k] != 0 {
			r.main.seen++
		}
		r.main.matched += bits.OnesCount32(d.bins & seen[k])
		r.main.extra += bits.OnesCount32(seen[k] &^ d.bins)
	}
	return r
}

type decision struct{ mode, reason string }

func classify(loaded, light checkResult) decision {
	if !loaded.valid() || !light.valid() {
		return decision{reason: "Main pattern changed or a margin failed."}
	}
	if !loaded.overlaps(light) {
		if loaded.secondaryBins()+light.secondaryBins() == 0 {
			return decision{diagnostic, "The second region is reserved by prediction. Neither verification observed the second pattern."}
		}
		return decision{diagnostic, "The second region is held but the loaded and light probes did not reproduce a shared 1 MiB location."}
	}
	return decision{active, "The main pattern matched and the two probes shared a failing 1 MiB region in the second window. Physical placement is unverified."}
}
