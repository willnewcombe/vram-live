package worker

import (
	"fmt"
	"math/bits"
)

// All positions count 16 MiB allocations made in *this* discovery round.
// There is no device address or previous session index in this plan.
const HeldBlocks = 128
const before = 28
const active = "Both patterns repeated"
const diagnostic = "Second region reserved, match incomplete"
const unverified = "UNVERIFIED"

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

// A margin bin is unexpected even if it already failed during discovery.
// The secondary window is deliberately predictive and can be quiet at first.
func (p plan) unexpectedBins(d *block, seen uint32) uint32 {
	if d.index < p.first || d.index > p.last || p.secondary(d.index) {
		return 0
	}
	if p.primary(d.index) {
		return seen &^ d.bins
	}
	return seen
}

func (d *block) validDiscovery() bool {
	if d == nil || d.round != 1 || d.checks != Passes || d.hits < 0 || d.hits > d.checks || d.bins>>16 != 0 {
		return false
	}
	if d.hits == 0 {
		return d.errors == 0 && d.mask == 0 && d.bins == 0
	}
	return d.mask != 0 && d.bins != 0 && d.errors >= int64(max(d.hits, bits.OnesCount32(d.bins))) &&
		d.errors <= int64(d.hits)*(size/4)
}

func discoveryAnchor(ds []*block) (int, int) {
	anchor := -1
	strong := 0
	for i, d := range ds {
		if d.strong() {
			if anchor < 0 {
				anchor = i
			}
			if i-anchor <= 12 {
				strong++
			}
		}
	}
	return anchor, strong
}

func derivePlan(ds []*block) (plan, error) {
	for i, d := range ds {
		if !d.validDiscovery() || d.index != i || d.kept {
			return plan{}, fmt.Errorf("Invalid discovery evidence at chunk %d", i)
		}
	}
	anchor, strong := discoveryAnchor(ds)
	if strong < 3 {
		return plan{}, fmt.Errorf("Only %d of 3 required repeatable buffers in the main group. Review the report", strong)
	}
	return fitPlan(ds, anchor, len(ds))
}

// A shift is a diagnostic fallback only. It must be justified by a repeatable
// outer failure. Keep every failure, including a weak neighbouring chunk,
// plus the predicted second window. Never widen the allocation budget.
const edgeGuard = 4

func (p plan) shifted() bool  { return p.first != p.anchor-before }
func (d *block) strong() bool { return d.hits >= 16 && d.errors >= 32 }

func isolated(ds []*block, k int) bool {
	return !ds[k].strong() && !(k > 0 && ds[k-1].strong()) && !(k+1 < len(ds) && ds[k+1].strong())
}

// ds contains validated, consecutive discovery entries, either the whole
// discovery or its retained portion when rechecking the choice during probes.
func fitPlan(ds []*block, anchor, count int) (plan, error) {
	p := plan{first: anchor - before, last: anchor - before + HeldBlocks - 1, anchor: anchor}
	if p.first < 0 || p.last >= count || HeldBlocks > holdLimit {
		return plan{}, fmt.Errorf("Cannot cover both ranges with the required margin")
	}
	lo, hi := anchor, anchor+56
	outside, weak := 0, 0
	for k, d := range ds {
		if d.hits == 0 {
			continue
		}
		lo, hi = min(lo, d.index), max(hi, d.index)
		if d.index >= p.first && d.index <= p.last {
			continue
		}
		outside++
		if isolated(ds, k) {
			weak++
		}
	}
	if weak > 0 {
		return plan{}, fmt.Errorf("%s outside the planned hold. %d isolated. See report for details", CountLabel(outside, "buffer"), weak)
	}
	if lo >= p.first && hi <= p.last {
		return p, nil
	}
	slack := HeldBlocks - (hi - lo + 1)
	if slack < 2*edgeGuard {
		return plan{}, fmt.Errorf("Errors outside the planned hold need %d buffers with margins. Only %d fit in 2 GiB", hi-lo+1+2*edgeGuard, HeldBlocks)
	}
	p.first = lo - slack/2
	p.last = p.first + HeldBlocks - 1
	if p.first < 0 || p.last >= count || lo < p.first+edgeGuard || hi > p.last-edgeGuard {
		return plan{}, fmt.Errorf("Cannot cover the extra errors with both margins. No hold")
	}
	return p, nil
}

// Demand repeat evidence for the main group. Treat the second window
// separately so a quiet intermittent fault can never look like confirmation.
type checkResult struct {
	marginTotal, marginMatched int
	main                       evidence
	secondary                  [4]uint32
	unexpected                 int // 1 MiB bins inside the hold, including main.extra
	outside                    int // invalid evidence or an allocation outside the hold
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
func (r checkResult) valid() bool { return r.outside == 0 && r.main.credible() }
func assess(p plan, ds []*block, seen []uint32) checkResult {
	if len(ds) != HeldBlocks || len(seen) != len(ds) || p.first < 0 || p.first >= maxBlocks || p.anchor < p.first || p.anchor > p.last-56 ||
		p.last != p.first+HeldBlocks-1 || p.last >= maxBlocks {
		return checkResult{outside: 1}
	}
	var r checkResult
	for k, d := range ds {
		if !d.validDiscovery() || d.index != p.first+k || !d.kept || seen[k]>>16 != 0 {
			r.outside++
			continue
		}
		if p.secondary(d.index) {
			r.secondary[d.index-p.anchor-53] = seen[k]
			continue
		}
		extra := bits.OnesCount32(p.unexpectedBins(d, seen[k]))
		r.unexpected += extra
		if !p.primary(d.index) {
			r.marginTotal += bits.OnesCount32(d.bins)
			r.marginMatched += bits.OnesCount32(d.bins & seen[k])
			continue
		}
		r.main.extra += extra
		if d.hits == 0 {
			continue
		}
		r.main.bad++
		r.main.bins += bits.OnesCount32(d.bins)
		if d.bins&seen[k] != 0 {
			r.main.seen++
		}
		r.main.matched += bits.OnesCount32(d.bins & seen[k])
	}
	if r.outside == 0 {
		// A malformed window must never be accepted as a new selection.
		expected, err := fitPlan(ds, p.anchor, maxBlocks)
		if err != nil || expected != p {
			r.outside++
		}
	}
	return r
}

type decision struct{ mode, reason string }

func classify(loaded, light checkResult) decision {
	if loaded.outside != 0 || light.outside != 0 {
		return decision{reason: "Invalid probe metadata or an allocation outside the hold."}
	}
	if !loaded.valid() || !light.valid() {
		return decision{reason: "The main pattern did not repeat reliably."}
	}
	if loaded.unexpected > 0 || light.unexpected > 0 {
		return insideWarning()
	}
	if !loaded.overlaps(light) {
		if loaded.secondaryBins()+light.secondaryBins() == 0 {
			return decision{diagnostic, "The second region is reserved by prediction. Neither verification observed the second pattern."}
		}
		return decision{diagnostic, "The second region is held but the loaded and light probes did not reproduce a shared 1 MiB location."}
	}
	return decision{active, "The main pattern matched and the two probes shared a failing 1 MiB region in the second window. Physical placement is unverified."}
}
