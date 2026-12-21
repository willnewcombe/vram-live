//go:build simulation

package main

import (
	"testing"
	"time"
)

func extraFailure(ds []*block, i, hits int, mask uint32) {
	d := ds[i]
	d.hits, d.errors, d.bins, d.mask = hits, int64(hits)*2, mask, 1
}

func TestAdaptiveRetainsAllEvidence(t *testing.T) {
	ds := splitDiscovery()
	const anchor = 372
	extraFailure(ds, anchor+54, 4, 2)
	extraFailure(ds, anchor+118, 16, 0xF000)
	extraFailure(ds, anchor+119, 1, 1)
	p, err := derivePlan(ds)
	if err != nil || p != (plan{anchor - 4, anchor + 123, anchor}) {
		t.Fatal(p, err)
	}
	held := ds[p.first : p.last+1]
	for _, d := range ds {
		d.kept = p.role(d.index) != "released"
		if d.hits > 0 && !d.kept {
			t.Fatal("dropped discovery evidence", d.index)
		}
	}
	s := test{held: held, selection: p}
	s.discoveryStats()
	a := s.snapshot(time.Now())
	if !a.Shifted || !s.unverified || a.HeldMiB != 2048 || a.Unexpected != 5 || !a.Pending {
		t.Fatal(a)
	}
	seen := make([]uint32, len(held))
	for k, d := range held {
		seen[k] = d.bins
	}
	r := assess(p, held, seen)
	if !r.valid() || r.marginTotal != 5 || r.marginMatched != 5 || r.unexpected != 5 || classify(r, r).mode != unverified {
		t.Fatal(r)
	}
	seen[len(held)-5] = 0
	seen[len(held)-6] = 0
	s.rememberHeld(seen)
	quiet := assess(p, held, seen)
	if !quiet.valid() || !s.unverified || quiet.marginTotal != 5 || quiet.marginMatched != 0 {
		t.Fatal(quiet)
	}
	// Omit the repeatable outlier while leaving the original anchor intact.
	d := held[len(held)-6]
	d.hits, d.errors, d.mask, d.bins = 0, 0, 0, 0
	if assess(p, held, seen).valid() {
		t.Fatal("accepted a shift without its required evidence")
	}
	for _, code := range []string{"held", "partial", "unverified"} {
		d := displayState{Status: update{code, ""}, Stats: liveStats{Shifted: true, HeldMiB: 2048}}
		st, _, _, _ := d.hero()
		if d.visualCode() != "unverified" || st.heading != "Shifted hold" || st.colour != "amber" {
			t.Fatal(code, st)
		}
	}
}

func TestAdaptiveRefusesUnsafeShifts(t *testing.T) {
	for _, tc := range []struct {
		offset, hits int
		extra        bool
	}{
		{100, 15, false}, {120, 16, false}, {117, 16, true},
	} {
		ds := splitDiscovery()
		extraFailure(ds, 372+tc.offset, tc.hits, 1)
		if tc.extra {
			extraFailure(ds, 372+119, 1, 1)
		}
		if p, e := derivePlan(ds); e == nil {
			t.Fatal(tc, p)
		}
	}
	ds := splitDiscovery()
	extraFailure(ds, 372+118, 16, 1)
	if p, err := derivePlan(ds[:372+120]); err == nil {
		t.Fatal("no guard at end", p)
	}
	extraFailure(ds, 372-27, 1, 1)
	if p, err := derivePlan(ds); err == nil {
		t.Fatal("lost earlier weak observation", p)
	}
}
