//go:build simulation

package worker

import (
	"math/bits"
	"os"
	"strings"
)

// Scaled deterministic test double. It models the driver, not real GPU timing.
type board struct {
	m     map[uintptr][]uint32
	cfg   string
	words int
	round int
	low   uintptr
}

func openGPU() *board {
	return &board{m: make(map[uintptr][]uint32), cfg: os.Getenv("SIM"), words: 128, low: 1}
}
func (g *board) get() uintptr {
	p := g.low
	for g.m[p] != nil {
		p++
	}
	g.low = p + 1
	g.m[p] = make([]uint32, g.words)
	return p
}
func (g *board) free(p uintptr) {
	if g.m[p] == nil {
		panic("double release")
	}
	// The first free from a large batch separates discovery from the
	// fresh allocation. The earlier one-buffer self-check does not count.
	if (g.learningCard() || g.expandedCase()) && len(g.m) > 100 {
		g.round = 1
	}
	delete(g.m, p)
	g.low = min(g.low, p)
}
func (g *board) write(p uintptr, a []uint32) {
	if p == g.results() {
		g.m[p] = make([]uint32, len(a))
	}
	if len(g.m[p]) != len(a) {
		fail("bad length")
	}
	copy(g.m[p], a)
	if p != g.results() {
		g.change(p)
		if g.cfg == "learn-weak" && p == 153 {
			// Host-only errors alongside the strong GPU faults.
			g.m[p][1] ^= 1
		}
	}
}
func (g *board) read(p uintptr, a []uint32) {
	if len(g.m[p]) != len(a) {
		fail("bad read")
	}
	copy(a, g.m[p])
}
func (g *board) learningCard() bool { return strings.HasPrefix(g.cfg, "learn-") }
func (g *board) expandedCase() bool { return strings.HasPrefix(g.cfg, "expanded-") }

func (g *board) mem() (uint64, uint64) {
	total := 24576
	if g.cfg == "scanonly" || g.learningCard() {
		total = 8192
	}
	free := total - 1024 - 16*len(g.m)
	if g.cfg == "expanded-short" && g.round > 0 {
		// A competing app leaves room for only 1,174 fresh buffers.
		free -= 640
	}
	return uint64(free) * mib, uint64(total) * mib
}
func (g *board) profile() (Stats, error) {
	_, total := g.mem()
	switch {
	case g.cfg == "scanonly" || g.learningCard():
		return deviceStats("NVIDIA GeForce RTX 4060", 8, 9, total)
	case g.cfg == "scanbad":
		return deviceStats("NVIDIA GeForce RTX 3090", 8, 6, total)
	}
	return deviceStats("NVIDIA GeForce RTX 3090 Ti", 8, 6, total)
}
func (g *board) temp() int {
	// The simulated worker can receive a heat event after it reaches a hold.
	if file := os.Getenv("VRAM_SIMULATED_TRIP"); file != "" {
		if _, e := os.Stat(file); e == nil {
			return HoldLimitC
		}
	}
	if file := os.Getenv("VRAM_SIMULATED_PAUSE"); file != "" {
		if _, e := os.Stat(file); e == nil {
			return CoreLimitC
		}
	}
	if g.cfg == "hot" {
		return 86
	}
	return 55
}
func (g *board) sync()            {}
func (g *board) results() uintptr { return 10000 }
func (g *board) initTest()        {}

func (g *board) close() {
	delete(g.m, g.results())
	if len(g.m) > 0 {
		panic("leaked memory")
	}
}
func (g *board) change(p uintptr) {
	if g.expandedCase() {
		// Main and secondary patterns keep matching, even if the
		// outlier that triggered expansion goes quiet after discovery.
		if p == 374 || p == 377 || p == 380 || p == 428 ||
			g.cfg == "expanded-limit" && p == 374+151 {
			g.m[p][42] ^= 1
		}
		return
	}
	if g.learningCard() {
		// From 319 discovery buffers, one isolated fault retains 17.
		// A second, distant fault reaches the sample cap of 31.
		loaded := g.round > 0 && len(g.m) > 100
		alone := g.round > 0 && len(g.m) <= 100
		switch {
		case p == 47 && !(loaded && g.cfg == "learn-loaded-lost"):
			g.m[p][18] ^= 4
		case p == 249 && g.cfg != "learn-single":
			if alone && g.cfg == "learn-alone-mask" {
				g.m[p][42] ^= 2
			} else {
				g.m[p][42] ^= 1
			}
		case p == 250 && alone && g.cfg == "learn-reserve":
			g.m[p][12] ^= 1
		case p == 4 && loaded && g.cfg == "learn-fresh":
			g.m[p][12] ^= 1
		}
		return
	}
	switch g.cfg {
	case "scanbad", "fault", "late", "loaded", "escaped", "newheld", "inside", "shifted", "shiftedescape":
		if (g.cfg == "shifted" || g.cfg == "shiftedescape") && (p == 492 || p == 493) {
			g.m[p][15] ^= 1
		}
		if p == 374 || p == 377 || p == 380 {
			g.m[p][42] ^= 0xff00ff
		}
	case "alias":
		if p == 374 || p == 377 {
			q := uintptr(751) - p
			if x := g.m[q]; x != nil {
				x[45] = g.m[p][45]
			}
		}
	case "wide":
		if p == 374 || p == 377 || p == 380 || (p > 450 && p%50 == 0) {
			g.m[p][17] ^= 1
		}
	case "shift":
		if p == 374 && g.round == 0 {
			g.m[p][15] ^= 2
		}
	}
}
func (g *board) dispatch(p uintptr, slot int, seed, mode, verify uint32) {
	a := g.m[p]
	r := g.m[g.results()][slot*stride:]
	for j := range a {
		x := hash(uint32(j) ^ seed)
		if mode&2 != 0 {
			x ^= bits.RotateLeft32(0x55555555, j%2)
		}
		if mode&4 != 0 {
			x = uint32(j)*0x01010101 ^ seed
		}
		if mode&1 != 0 {
			x = ^x
		}
		if verify == 0 {
			a[j] = x
			continue
		}
		if diff := x ^ a[j]; diff != 0 {
			r[0]++
			r[1] |= diff
			r[2] |= 1 << (j >> 18)
			r[4] = min(r[4], uint32(j))
		}
	}
	if verify == 0 {
		g.change(p)
		if p == 374+120 && g.expandedCase() && g.cfg != "expanded-limit" && g.round == 0 && mode&9 == 0 {
			// Two bad words in every fourth GPU sweep, right at the
			// minimum strong evidence of 16 hits and 32 bad words.
			a[15] ^= 1
			a[16] ^= 1
		}
		if p == 700 && (g.cfg == "escaped" || g.cfg == "shiftedescape" || g.cfg == "expanded-fresh") && g.round > 0 {
			a[12] ^= 1
		}
		// Block 438 first fails when the selected buffers are probed alone.
		if p == 439 && g.cfg == "inside" && len(g.m) == HeldBlocks+1 {
			a[12] ^= 1
		}
		if p == 428 && g.cfg == "newheld" && g.round > 0 {
			a[12] ^= 1
		}
		if p == 428 && (g.cfg == "late" || (g.cfg == "loaded" && len(g.m) > 1000)) {
			for _, num := range []int{18, 27, 31, 42, 45, 47, 48, 49, 50, 51, 52, 53, 54, 55, 56, 57, 58, 60, 62, 63, 64} {
				sk, mk := params(&block{round: 1, index: 427}, num-1)
				if seed == sk && mode == mk {
					a[101] ^= 2
				}
			}
		}
	} else if g.cfg != "invalid" {
		r[3] = seed ^ 0xa7ca32e1
	}
}

func (b *board) load() int            { return 0 }
func (b *board) simulationWords() int { return b.words }
