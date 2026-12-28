package worker

import (
	"fmt"
	"math/bits"
	"os"
	"runtime"
	"slices"
	"sync"
	"time"
)

const mib = 1 << 20
const size = 16 * mib
const maxBlocks = 1536
const stride = 8
const holdLimit = 128 // Learn & hold, including manual learning on the RTX 3090 Ti.
const scanReserve = 2048 * mib
const minBlocks = 1152
const nativePasses = 64
const Passes = 4 + nativePasses

type gpu interface {
	get() uintptr
	free(uintptr)
	read(uintptr, []uint32)
	write(uintptr, []uint32)
	mem() (uint64, uint64)
	results() uintptr
	dispatch(uintptr, int, uint32, uint32, uint32)
	sync()
	temp() int
}
type block struct {
	trace            learningTrace
	ptr              uintptr
	id, round, index int
	hits, checks     int
	errors           int64
	mask, bins       uint32
	kept             bool
	gpuHits          uint64
}
type observation struct{ count, mask, bins, first uint32 }
type test struct {
	origin                 Origin
	hostPasses             [2][4]hostTiming
	learned                learnedPlan
	loadedTrace            []learningTrace
	diagnosticComplete     bool
	finishedWithoutHold    bool
	diagnosticFailures     int
	selectionFailed        bool
	timeline               reportTimeline
	autoScan, testingFresh bool
	monitoring             bool
	exportBlocked          bool
	gpu
	dir                                      string
	history                                  [][]*block
	held                                     []*block
	owners                                   map[uintptr]bool
	events, errors, monitor, anchors         *os.File
	start, last, holdStart, pingAt, loggedAt time.Time
	liveProbes                               int
	stop                                     chan os.Signal
	live                                     bool
	full                                     []uint32
	decision                                 decision
	caution                                  bool
	unverified                               bool
	telemetry                                Stats
	lastStats                                time.Time
	loadedWords                              int64
	recheckResult                            string
	reportedBins                             [MaxOriginalBlocks]uint32
	selection                                plan
	heavy, light                             checkResult
	pairs                                    *os.File
	request                                  <-chan struct{}
	extraStart                               time.Time
	verifications, repeats                   int
	secondAtDiscovery                        int
	previousExtra                            string
	memAvailable                             bool
	stage                                    string
	a, b, stats                              []uint32
}

func fail(msg string) { panic(msg) }
func must(e error) {
	if e != nil {
		panic(e)
	}
}
func (s *test) allocate() uintptr {
	p := s.get()
	if p != 0 {
		if s.owners[p] {
			fail("Duplicate device pointer")
		}
		s.owners[p] = true
	}
	return p
}
func (s *test) release(p uintptr) {
	if !s.owners[p] {
		fail("Unknown allocation")
	}
	delete(s.owners, p)
	s.free(p)
}
func (s *test) cleanup() {
	for p := range s.owners {
		s.release(p)
	}
}
func (s *test) check() {
	select {
	case <-s.stop:
		fail("User requested stop")
	default:
	}
	if !s.extraStart.IsZero() && time.Since(s.extraStart) > 70*time.Minute {
		fail("Extended check timed out.")
	}
	if !s.live && time.Since(s.start) > 30*time.Minute {
		fail("Scan time limit reached")
	}
	s.sample()
}
func hash(x uint32) uint32 {
	x ^= x >> 16
	x *= 0x7feb352d
	x ^= x >> 15
	x *= 0x846ca68b
	return x ^ (x >> 16)
}
func params(d *block, pass int) (uint32, uint32) {
	// Adjacent sweeps change ordering. Include the v1 pattern 5 exactly.
	seed := uint32(d.round)*0x85ebca6b ^ uint32(d.index)*0x9e3779b9 ^ uint32(2+pass/4)*0x27d4eb2d
	mode := uint32(pass/2%2) | uint32(pass%2)*8 | uint32((pass/4)%3)*2
	return seed, mode
}

// Fill disjoint host slices only. The device context stays on its original
// thread and no CUDA call can start until the entire buffer is ready.
func fillRange(a []uint32, offset int, seed, constant uint32, pattern bool) {
	if pattern {
		for i := range a {
			a[i] = hash(uint32(i+offset) ^ seed)
		}
		return
	}
	for i := range a {
		a[i] = constant
	}
}

func fill(a []uint32, d *block, pass int) {
	seed, _ := params(d, pass)
	// Replicate a per-block ID across byte lanes, with complementary values
	// on adjacent blocks. This catches faults hidden by uniform fills.
	v := uint32(d.index&255)*0x01010101 ^ uint32(d.index>>8)*0x01000100
	if d.index%2 == 1 {
		v = ^v
	}
	// At most three helpers and at least 1 MiB per job. Small buffers and
	// single-core machines use the calling thread alone.
	jobs := min(4, runtime.GOMAXPROCS(0), len(a)/(mib/4))
	if jobs < 2 {
		fillRange(a, 0, seed, v, pass < 2)
		return
	}
	var done sync.WaitGroup
	done.Add(jobs - 1)
	for j := 1; j < jobs; j++ {
		go func() {
			start := len(a) * j / jobs
			fillRange(a[start:len(a)*(j+1)/jobs], start, seed, v, pass < 2)
			done.Done()
		}()
	}
	fillRange(a[:len(a)/jobs], 0, seed, v, pass < 2)
	done.Wait()
}

func compare(a, b []uint32) observation {
	// Array equality checks every byte of a clean 4 KiB page with Go's
	// optimised memory equality routine. Walk every word on a difference
	// and always check the final partial page. Never sample or hash pages.
	var o observation
	const page = 1024
	for start := 0; start < len(a); start += page {
		end := min(len(a), start+page)
		if end-start == page && *(*[page]uint32)(a[start:]) == *(*[page]uint32)(b[start:]) {
			continue
		}
		for j := start; j < end; j++ {
			if z := a[j] ^ b[j]; z != 0 {
				if o.count == 0 {
					o.first = uint32(j)
				}
				o.count++
				o.mask |= z
				o.bins |= 1 << uint(j>>18)
			}
		}
	}
	return o
}
func order(n, i, p int) int {
	if p%2 == 1 {
		return n - 1 - i
	}
	return i
}
func (s *test) host(ds []*block, pass int) []observation {
	var timings hostTiming
	began := time.Now()
	obs := make([]observation, len(ds))
	for i := range ds {
		d := ds[order(len(ds), i, pass)]
		// Reading back includes regenerating and comparing the data.
		// Give the longer read step a larger share of this sweep.
		s.telemetry.PartPermille = 400 * i / len(ds)
		s.check()
		start := time.Now()
		fill(s.a, d, pass)
		generated := time.Now()
		timings.fill += generated.Sub(start)
		s.write(d.ptr, s.a)
		timings.write += time.Since(generated)
	}
	startWait := time.Now()
	time.Sleep(320 * time.Millisecond)
	timings.wait = time.Since(startWait)
	for i, d := range ds {
		s.telemetry.PartPermille = 400 + 600*i/len(ds)
		s.check()
		start := time.Now()
		fill(s.a, d, pass)
		generated := time.Now()
		timings.fill += generated.Sub(start)
		s.read(d.ptr, s.b)
		read := time.Now()
		timings.read += read.Sub(generated)
		obs[i] = compare(s.a, s.b)
		timings.compare += time.Since(read)
		if d.round > 1 && obs[i].count > 0 {
			// A desktop change before the end of this sweep must not
			// turn an observed fresh failure into a retryable interruption.
			s.caution = true
		}
	}
	if round := s.telemetry.Round; round >= 1 && round <= 2 && s.extraStart.IsZero() {
		timings.total = time.Since(began)
		s.hostPasses[round-1][pass] = timings
	}
	return obs
}

// Writes complete over the entire group before read-back. Limit queued
// work to 32 short launches, so Ctrl+C and temperature checks stay responsive.
func (s *test) native(ds []*block, pass int, pause time.Duration) []observation {
	n := len(ds)
	if n > maxBlocks || n == 0 {
		fail("Invalid batch")
	}
	// Live batches contain at most MaxOriginalBlocks buffers. Once verification
	// starts, consume all results before a heat pause can unwind it. This
	// keeps real mismatches, including fresh-memory errors, authoritative.
	liveBatch := s.monitoring && s.extraStart.IsZero()
	if liveBatch {
		s.check()
	}
	a := s.stats[:stride*n]
	clear(a)
	for i := range ds {
		a[i*stride+4] = 0xffffffff
	}
	s.write(s.results(), a)
	for op := 0; op < 2; op++ {
		for i := range ds {
			j := order(n, i, pass)
			d := ds[j]
			seed, mode := params(d, pass)
			s.dispatch(d.ptr, j, seed, mode, uint32(op))
			if i%32 == 31 || i == n-1 {
				s.sync()
				if op == 0 || !liveBatch {
					s.check()
				} else {
					s.timing(time.Now())
					select {
					case <-s.stop:
						fail("User requested stop")
					default:
					}
				}
			}
		}
		if op == 0 && pause > 0 {
			time.Sleep(pause)
		}
	}
	s.read(s.results(), a)
	out := make([]observation, n)
	for i, d := range ds {
		seed, _ := params(d, pass)
		v := a[i*stride:]
		if v[3] != seed^0xa7ca32e1 || v[5]|v[6]|v[7] != 0 || v[0] > size/4 || v[2] > 65535 {
			fail("Invalid GPU test metadata. Do not rely on this run.")
		}
		if v[0] == 0 {
			if v[1] != 0 || v[2] != 0 || v[4] != 0xffffffff {
				fail("Inconsistent clean read")
			}
			continue
		}
		// Each set bin needs at least one bad word. The recorded minimum
		// address must also be in the first set bin.
		bins := uint32(bits.OnesCount32(v[2]))
		if v[1] == 0 || bins == 0 || v[0] < bins || v[0] > bins*(mib/4) ||
			v[4] >= size/4 || v[4]>>18 != uint32(bits.TrailingZeros32(v[2])) {
			fail("Inconsistent mismatch metadata")
		}
		out[i] = observation{v[0], v[1], v[2], v[4]}
	}
	return out
}
func (s *test) selftest() {
	// Independent CPU verification of the embedded GPU program, plus a
	// deliberate one-bit mismatch in this process's own scratch buffer.
	p := s.allocate()
	if p == 0 {
		fail("Cannot allocate self-check scratch")
	}
	defer s.release(p)
	d := &block{ptr: p, index: 0, round: 1}
	seed, mode := params(d, 0)
	s.dispatch(p, 0, seed, mode, 0)
	s.sync()
	s.read(p, s.b)
	fill(s.a, d, 0)
	if !slices.Equal(s.a, s.b) {
		fail("Self-test GPU pattern disagrees with CPU. No hold.")
	}
	s.a[37] ^= 0x80000000
	s.write(p, s.a)
	a := s.stats[:stride]
	clear(a)
	a[4] = 0xffffffff
	s.write(s.results(), a)
	s.dispatch(p, 0, seed, mode, 1)
	s.sync()
	s.read(s.results(), a)
	if a[0] != 1 || a[1] != 0x80000000 || a[2] != 1 || a[3] != seed^0xa7ca32e1 || a[4] != 37 {
		fail("GPU did not report the injected single-bit error correctly. No hold.")
	}
}
func (s *test) record(ds []*block, obs []observation, label string, pass int) {
	for i, o := range obs {
		d := ds[i]
		d.checks++
		if o.count == 0 {
			continue
		}
		d.hits++
		d.mask |= o.mask
		d.bins |= o.bins
		d.errors += int64(o.count)
		_, e := fmt.Fprintf(s.errors, "%d,%d,%s,%d,%d,%d,%08x,%04x\n", d.round, d.index, label, pass+1, o.count, o.first*4, o.mask, o.bins)
		must(e)
	}
}
func (s *test) scanRound(n int) bool {
	f, t := s.mem()
	if s.telemetry.ScanOnly && (n != 1 || len(s.held) > 0 || int(t/mib) != s.telemetry.TotalMiB) {
		fail("Unexpected diagnostic allocation state.")
	}
	if s.telemetry.Learning {
		s.checkLearningRound(n, t)
	}
	if f < scanReserve || f > t || t > 25*1024*mib {
		fail("Unexpected memory budget")
	}
	want := min(int((f-scanReserve)/size), int((t*85/100)/size), maxBlocks)
	var ds []*block
	s.stage = fmt.Sprintf("Round %d allocation", n)
	s.telemetry.Round, s.telemetry.Sweep = n, 0
	s.check()
	for i := 0; i < want; i++ {
		if i%16 == 0 {
			s.check()
			free, _ := s.mem()
			if free < scanReserve+uint64(min(want-i, 16))*size {
				break
			}
		}
		p := s.allocate()
		if p == 0 {
			break
		}
		ds = append(ds, &block{ptr: p, id: n*maxBlocks + i, round: n, index: i})
	}
	if len(s.history) > 1 {
		s.history = s.history[:1]
	}
	s.history = append(s.history, ds)
	fmt.Printf("\nRound %d | %.2f GiB | %d chunks | %d MiB already held\n", n, float64(len(ds))/64, len(ds), len(s.held)*16)
	minimum := s.telemetry.minimumBlocks()
	if s.telemetry.Learning && n == 2 {
		// Up to a tenth of discovery is still owned. The same 90% coverage
		// rule applies even if discovery was right at the minimum sample.
		minimum = (len(s.history[0])*9 + 9) / 10
	}
	if free, _ := s.mem(); free < scanReserve || len(ds) < minimum || len(ds)*100 < len(s.history[0])*90 {
		fail("Inadequate free memory for comparable coverage. Close other apps.")
	}
	// Use the same native write/verify batch for retained and new buffers.
	// Each buffer carries its original seed coordinates. Only the free set
	// contributes to the retest verdict; the suffix is evidence for the hold.
	batch := append(slices.Clone(ds), s.held...)
	if len(batch) > maxBlocks {
		fail("Combined GPU batch exceeds metadata capacity")
	}
	s.full = make([]uint32, len(s.held))
	if s.telemetry.Learning {
		s.loadedTrace = make([]learningTrace, len(s.held))
	}

	var total int64
	s.loadedWords = 0
	for pass := 0; pass < Passes; pass++ {
		s.telemetry.Round, s.telemetry.Sweep = n, pass+1
		var out []observation
		label := "GPU"
		p := pass - 4
		if pass < 4 {
			label = "CPU"
			p = pass
		}
		s.stage = fmt.Sprintf("Round %d %s %d", n, label, p+1)
		if pass < 5 || pass%8 == 0 {
			if s.extraStart.IsZero() {
				signalUI("scan", fmt.Sprintf("Round %d  /  Sweep %d of %d", n, pass+1, Passes))
			} else {
				signalUI("scan", fmt.Sprintf("Extended check  /  %d min elapsed  /  sweep %d of %d", int(time.Since(s.extraStart).Minutes()), pass+1, Passes))
			}
		}
		started := time.Now()
		if pass < 4 {
			out = s.host(ds, p)
		} else {
			combined := s.native(batch, p, 0)
			out = combined[:len(ds)]
			for i, o := range combined[len(ds):] {
				if s.telemetry.Learning {
					s.loadedTrace[i].add(p, o)
				}
				s.full[i] |= o.bins
				s.loadedWords += int64(o.count)
				if o.count > 0 {
					d := s.held[i]
					printTo(s.anchors, "%d,%d,%d,%d,%d,%04x\n", n, d.round, d.index, p+1, o.count, o.bins)
				}
			}
			for i, o := range out {
				if s.telemetry.Learning && n == 1 {
					ds[i].trace.add(p, o)
				}
				if o.count > 0 {
					ds[i].gpuHits |= uint64(1) << p
				}
			}
		}
		s.record(ds, out, label, p)
		if n == 1 && label == "GPU" {
			s.timeline.discoverySweep(p, s.telemetry.CoreC, out)
		}
		s.finishSweep(n, pass, time.Since(started))
		for _, o := range out {
			total += int64(o.count)
		}
		fmt.Printf("\r  %s | sweep %d/%d | %d incorrect words       ", label, pass+1, Passes, total)
		if n > 1 && total > 0 {
			s.caution = true
			fail(fmt.Sprintf("Round %d. Error outside hold on sweep %d. Stop games and review results.", n, pass+1))
		}
		if total > 100000000 {
			fail("Excessive corruption, ending scan")
		}
	}
	fmt.Println()
	// A clean discovery needs no reservation. Only the general learner
	// can end this way. Both 3090 Ti modes retain their original rules.
	clean := n == 1 && s.telemetry.Learning && s.telemetry.Model != holdModel && total == 0
	if s.telemetry.Learning && n == 1 && !clean {
		s.selectLearned(ds)
		return false
	}
	// A diagnostic finishes here, even if the result looks exactly like
	// the 3090 Ti fingerprint. No plan selection or background probing.
	if s.telemetry.ScanOnly || clean {
		for i, d := range ds {
			if i%16 == 0 {
				s.check()
			}
			if !d.validDiscovery() || d.index != i || d.kept {
				fail("Incomplete diagnostic evidence.")
			}
			if d.hits > 0 {
				s.diagnosticFailures++
			}
			s.release(d.ptr)
		}
		s.check()
		if len(s.owners) != 0 || (s.diagnosticFailures > 0) != (total > 0) {
			fail("Inconsistent diagnostic results.")
		}
		if clean {
			s.finishedWithoutHold = true
			s.telemetry.Learning, s.telemetry.ScanOnly = false, true
		}
		s.telemetry.TestedMiB = len(ds) * 16
		s.telemetry.Faulty = s.diagnosticFailures
		s.stage = "Test complete"
		s.diagnosticComplete = true
		return true
	}
	// Never accept an empty baseline as evidence of a successful hold.
	if total == 0 {
		for j, d := range ds {
			if j%16 == 0 {
				s.check()
			}
			s.release(d.ptr)
		}
		if n == 1 {
			fail("No baseline errors reproduced. Nothing was isolated.")
		}
		return true
	}
	p, err := derivePlan(ds)
	s.selectionFailed = err != nil
	if s.selectionFailed {
		signalUI("learn-option", "")
	}
	must(err)
	if p.count() > HeldBlocks && (s.telemetry.Model != holdModel || s.telemetry.TotalMiB < 22912 ||
		s.telemetry.TotalMiB > 24576 || int(t/mib) != s.telemetry.TotalMiB) {
		fail("Expanded hold requires the original 24 GB RTX 3090 Ti profile.")
	}
	// Progress checks may send a snapshot during release. Never publish
	// a partial reservation or a map before ownership has been checked.
	keep := make([]*block, 0, p.count())
	for i, d := range ds {
		if i%16 == 0 {
			s.check()
		}
		if i >= p.first && i <= p.last {
			d.kept = true
			keep = append(keep, d)
			if d.hits > 0 && p.secondary(i) {
				s.secondAtDiscovery++
			}
		} else {
			if d.hits != 0 {
				fail("Selection omitted a failing buffer.")
			}
			s.release(d.ptr)
		}
	}
	if !p.matchesSize(len(keep)) || len(s.owners) != len(keep) {
		fail("Unexpected retained buffer count.")
	}
	s.selection, s.held = p, keep
	s.discoveryStats()
	return false
}

type evidence struct{ bad, seen, bins, matched, extra int }

func (e evidence) credible() bool {
	return e.bad > 0 && e.seen == e.bad && e.bins > 0 && 4*e.matched >= 3*e.bins
}
