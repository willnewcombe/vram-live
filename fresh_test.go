//go:build simulation

package main

import (
	"testing"
	"time"
)

// Wrap the driver test double to force allocation failures and panic paths.
type freshDriver struct {
	*board
	kind             string
	heldPtr          uintptr
	allocs, launches int
}

func (g *freshDriver) get() uintptr {
	g.allocs++
	if g.kind == "partial" && g.allocs == 7 {
		return 0
	}
	return g.board.get()
}
func (g *freshDriver) mem() (uint64, uint64) {
	free := uint64(4352-16*g.allocs) * mib
	if g.kind == "tight" || (g.kind == "lost" && g.allocs == 16) {
		free--
	}
	return free, 24576 * mib
}
func (g *freshDriver) dispatch(p uintptr, slot int, seed, mode, verify uint32) {
	if p == g.heldPtr {
		panic("held buffer touched")
	}
	g.launches++
	if g.kind == "panic" {
		panic("probe error")
	}
	g.board.dispatch(p, slot, seed, mode, verify)
	if g.kind == "bad" && verify == 0 && slot == 0 {
		g.m[p][3] ^= 1
	}
}
func TestFreshProbe(t *testing.T) {
	for _, tc := range []struct {
		kind                  string
		size, words, launches int
	}{{"ok", 256, 0, 256}, {"tight", 0, 0, 0}, {"lost", 0, 0, 0}, {"partial", 0, 0, 0}, {"bad", 256, 1, 32}, {"panic", 0, 0, 1}} {
		t.Run(tc.kind, func(t *testing.T) {
			g := &freshDriver{board: openGPU(), kind: tc.kind}
			g.cfg = ""
			defer g.close()
			g.heldPtr = g.board.get()
			defer g.board.free(g.heldPtr)
			s := test{gpu: g, held: []*block{{ptr: g.heldPtr}}, owners: map[uintptr]bool{g.heldPtr: true}, live: true, holdStart: time.Now(), start: time.Now(), stats: make([]uint32, maxBlocks*stride)}
			defer func() {
				p := recover()
				if (tc.kind == "panic" && p != "probe error") || (tc.kind != "panic" && p != nil) {
					t.Fatalf("unexpected panic result %v", p)
				}
				if len(s.owners) != 1 || !s.owners[g.heldPtr] || g.m[g.heldPtr] == nil {
					t.Fatal("leak or held buffer changed")
				}
				if g.launches != tc.launches {
					t.Fatalf("%d launches", g.launches)
				}
			}()
			size, words := s.freshProbe()
			if size != tc.size || words != int64(tc.words) {
				t.Fatalf("size %d, bad words %d", size, words)
			}
		})
	}
}
