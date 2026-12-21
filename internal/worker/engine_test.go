//go:build simulation

package worker

import (
	"slices"
	"testing"
	"time"
)

type progressBoard struct {
	*board
	worker *test
	parts  []int
}

func (g *progressBoard) write(p uintptr, data []uint32) {
	g.parts = append(g.parts, g.worker.telemetry.PartPermille)
	g.board.write(p, data)
}

func (g *progressBoard) read(p uintptr, data []uint32) {
	g.parts = append(g.parts, g.worker.telemetry.PartPermille)
	g.board.read(p, data)
}

func TestHostProgress(t *testing.T) {
	g := &progressBoard{board: openGPU()}
	g.cfg = "clean"
	defer g.close()
	s := &test{gpu: g, start: time.Now(), a: make([]uint32, g.words), b: make([]uint32, g.words)}
	g.worker = s
	ds := make([]*block, 4)
	for i := range ds {
		ds[i] = &block{ptr: g.get(), round: 1, index: i}
		defer g.free(ds[i].ptr)
	}
	s.host(ds, 1)
	if !slices.Equal(g.parts, []int{0, 100, 200, 300, 400, 550, 700, 850}) {
		t.Fatal("unexpected write and read progress on a reversed sweep", g.parts)
	}
}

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

type damagedResult struct {
	*board
	n, bins, first uint32
}

func (g *damagedResult) read(p uintptr, dst []uint32) {
	g.board.read(p, dst)
	if p == g.results() {
		dst[0], dst[1], dst[2], dst[4] = g.n, 1, g.bins, g.first
	}
}
func TestDamagedMetadataStops(t *testing.T) {
	for _, tc := range []struct {
		n, bins, first uint32
	}{
		{1, 3, 0},         // more bins than bad words
		{mib/4 + 1, 1, 0}, // too many bad words in a single bin
		{2, 3, mib / 4},   // earlier bin than the claimed minimum
	} {
		g := &damagedResult{openGPU(), tc.n, tc.bins, tc.first}
		g.cfg = ""
		s := &test{gpu: g, start: time.Now(), stats: make([]uint32, stride)}
		d := &block{ptr: g.get(), round: 1}
		expectStop(t, "Inconsistent mismatch metadata", func() {
			s.native([]*block{d}, 0, 0)
		})
		g.free(d.ptr)
		g.close()
	}
}

// Model a competing allocation in the final group, after the last preflight.
type budgetDrop struct{ *board }

func (g *budgetDrop) mem() (uint64, uint64) {
	free := uint64(22848*mib - len(g.m)*size)
	if free == 2048*mib {
		free--
	}
	return free, 24576 * mib
}
func TestScanReserve(t *testing.T) {
	g := &budgetDrop{openGPU()}
	g.cfg = ""
	defer g.close()
	s := &test{gpu: g, owners: map[uintptr]bool{}, start: time.Now()}
	defer s.cleanup()
	expectStop(t, "Inadequate free memory", func() { s.scanRound(1) })
	if len(s.owners) != 1300 {
		t.Fatal("expected discovery to stop at the 2 GiB reserve", len(s.owners))
	}
}
