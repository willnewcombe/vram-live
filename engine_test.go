//go:build simulation

package main

import (
	"testing"
)

func TestLogReconstruction(t *testing.T) {
	// Different values for patterns 5, 7 and 9 in the supplied run.
	for j, x := range []uint32{0x5492e102, 0xc7dcf6ff, 0xd4c58b44} {
		a, _ := params(&block{round: 1, index: 379}, 4*j)
		b, _ := params(&block{round: 1, index: 382}, 4*j)
		expected := hash(a ^ (0x253400 / 4))
		other := hash(b ^ (0x24fc00 / 4))
		got := expected&0xff00ff00 | other&0x00ff00ff
		if got != x {
			t.Fatalf("pattern %d: got %08x", 5+2*j, got)
		}
	}
}
func TestRange(t *testing.T) {
	a := make([]uint32, size/4)
	b := make([]uint32, len(a))
	b[3] = 42
	b[len(a)-1] = 1 << 31
	o := compare(a, b)
	if o.first != 3 || o.count != 2 || o.bins != 0x8001 || o.mask != 0x8000002a {
		t.Fatal(o)
	}
}
func TestEvidence(t *testing.T) {
	for _, tt := range []struct {
		e    evidence
		want bool
	}{
		{evidence{3, 3, 34, 34, 0}, true}, {evidence{3, 2, 34, 33, 0}, false}, {evidence{3, 3, 34, 2, 0}, false}, {evidence{}, false},
	} {
		if tt.e.credible() != tt.want {
			t.Fatal(tt.e)
		}
	}
}
