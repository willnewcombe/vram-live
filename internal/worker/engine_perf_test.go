//go:build simulation

package worker

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"
)

// Scalar reference for the original four CPU sweeps. Keep this independent
// of the optimized chunk boundaries, jobs and equal-page fast path.
func referenceFill(a []uint32, d *block, pass int) {
	seed, _ := params(d, pass)
	if pass < 2 {
		for i := range a {
			a[i] = hash(uint32(i) ^ seed)
		}
		return
	}
	v := uint32(d.index&255)*0x01010101 ^ uint32(d.index>>8)*0x01000100
	if d.index%2 == 1 {
		v = ^v
	}
	for i := range a {
		a[i] = v
	}
}

func referenceCompare(a, b []uint32) observation {
	var o observation
	for j, v := range a {
		if z := v ^ b[j]; z != 0 {
			if o.count == 0 {
				o.first = uint32(j)
			}
			o.count++
			o.mask |= z
			o.bins |= 1 << uint(j>>18)
		}
	}
	return o
}

func TestHostPatternsAndErrors(t *testing.T) {
	for _, n := range []int{128, size/4 - 7, size / 4} {
		a, b := make([]uint32, n), make([]uint32, n)
		for pass := 0; pass < 4; pass++ {
			d := &block{round: pass + 1, index: 513 + pass}
			referenceFill(a, d, pass)
			fill(b, d, pass)
			if !slices.Equal(a, b) || compare(a, b) != (observation{}) {
				t.Fatalf("different data for pass %d, %d words", pass, n)
			}
			for _, j := range []int{0, 37, 1023, 1024, 1025, n/4 - 1, n / 4, n / 2, n - 1} {
				if j < n {
					b[j] ^= 1 << (j % 32)
				}
			}
			if got, want := compare(a, b), referenceCompare(a, b); got != want {
				t.Fatalf("sparse errors, got %+v want %+v", got, want)
			}
			for j := range b {
				b[j] ^= uint32(j)
			}
			if got, want := compare(a, b), referenceCompare(a, b); got != want {
				t.Fatalf("dense errors, got %+v want %+v", got, want)
			}
		}
	}
}

var observed observation

func BenchmarkHostBuffer(b *testing.B) {
	d := &block{round: 1, index: 23}
	a, read := make([]uint32, size/4), make([]uint32, size/4)
	for _, tc := range []struct {
		label    string
		generate func([]uint32, *block, int)
		check    func([]uint32, []uint32) observation
	}{{"reference", referenceFill, referenceCompare}, {"current", fill, compare}} {
		for i, name := range []string{"pattern", "constant"} {
			b.Run(name+"/"+tc.label, func(b *testing.B) {
				b.SetBytes(size)
				b.ReportAllocs()
				for j := 0; j < b.N; j++ {
					tc.generate(a, d, 2*i)
				}
			})
		}
		copy(read, a)
		for _, name := range []string{"clean", "sparse"} {
			if name == "sparse" {
				for j := 7; j < len(read); j += 250003 {
					read[j] ^= 1
				}
			}
			b.Run(name+"/"+tc.label, func(b *testing.B) {
				b.SetBytes(size)
				b.ReportAllocs()
				for j := 0; j < b.N; j++ {
					observed = tc.check(a, read)
				}
			})
		}
	}
}

func TestHostTimingsAndFreshMismatch(t *testing.T) {
	g := openGPU()
	g.cfg = "fault"
	g.low = 374
	defer g.close()
	s := &test{gpu: g, start: time.Now(), a: make([]uint32, g.words), b: make([]uint32, g.words)}
	var h bytes.Buffer
	s.writeTimings(&h)
	if h.Len() != 0 {
		t.Fatal("empty scan displayed timings")
	}
	d := &block{ptr: g.get(), round: 1, index: 1}
	defer g.free(d.ptr)
	ds := []*block{d}
	s.telemetry.Round = 1
	s.host(ds, 0)
	p := s.hostPasses[0][0]
	if s.caution || p.total < p.fill+p.write+p.wait+p.read+p.compare || p.wait < 320*time.Millisecond {
		t.Fatal("invalid timing", p)
	}
	d.round, s.telemetry.Round = 2, 2
	if got := s.host(ds, 1); !s.caution || got[0].count != 1 {
		t.Fatal("fresh failure not latched")
	}
	s.writeTimings(&h)
	for _, want := range []string{"CPU pass timings", "1 / 1", "2 / 2", "Compare"} {
		if !strings.Contains(h.String(), want) {
			t.Fatal(want)
		}
	}
	if strings.Contains(h.String(), "2 / 1") {
		t.Fatal("displayed uncompleted timing")
	}
}
