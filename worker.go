package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type restartNeeded string

const prefix = "VRAM3|"

func signalUI(kind, msg string) {
	msg = strings.NewReplacer("\r", " ", "\n", " ", "|", "/").Replace(msg)
	fmt.Println("\n" + prefix + kind + "|" + msg)
}
func resultsBase() string {
	root := os.Getenv("LOCALAPPDATA")
	if root == "" {
		var err error
		root, err = os.UserHomeDir()
		must(err)
	}
	return filepath.Join(root, "VRAM-Live31", "Results")
}
func (s *test) isIdle() (bool, string) {
	free, total := s.mem()
	if total < 22*1024*mib || total > 25*1024*mib {
		fail("Unexpected GPU memory capacity.")
	}
	load := s.gpu.(interface{ load() int }).load()
	need := uint64(22848 * mib)
	if s.live {
		need = 18 * 1024 * mib
	}
	return free >= need && load < 25, fmt.Sprintf("%.1f GiB free, GPU %d%%. Need 22.32 GiB and <25%%.", float64(free)/(1024*mib), load)
}

// Pending heavy scans never take a large allocation while the GPU looks busy.
// Utilisation is sampled. Another program could start between samples.
func (s *test) waitForIdle() {
	signalUI("wait", "Checking available VRAM and GPU activity")
	good := 0
	for good < 4 {
		s.sample()
		idle, detail := s.isIdle()
		if idle {
			good++
		} else {
			good = 0
		}
		if good == 4 {
			return
		}
		signalUI("wait", detail)
		select {
		case <-s.stop:
			fail("Stopped while waiting for GPU")
		case <-time.After(2 * time.Second):
		}
	}
}
func (s *test) mode() (string, string) {
	detail := "Main matched. Second predicted only."
	if s.decision.mode == active {
		return "held", "1792 MiB. Both matched in last full pair."
	}
	if s.secondAtDiscovery > 0 || s.heavy.secondaryBins()+s.light.secondaryBins() > 0 {
		detail = "Main matched. Second seen but unconfirmed."
	}
	return "partial", "1792 MiB. " + detail
}

// This command uses the current allocations. It is never queued for a new session.
func (s *test) extended(details *os.File, duration time.Duration) {
	s.extraStart = time.Now()
	s.previousExtra = "In progress or interrupted"
	signalUI("scan", "Extended check starting. Close games and OCCT.")
	// Require enough room to repeat the large allocation without using the desktop's reserve.
	// A click immediately after a scan may still see the previous GPU load.
	quiet := 0
	for i := 0; i < 20 && quiet < 4; i++ {
		s.rest(time.Second)
		if free, _ := s.mem(); free >= 21056*mib && s.gpu.(interface{ load() int }).load() < 25 {
			quiet++
		} else {
			quiet = 0
		}
	}
	if quiet < 4 {
		s.previousExtra = "GPU busy. Check did not finish."
		s.extraStart = time.Time{}
		return
	}
	startCount := s.verifications
	for {
		s.verifyPair(s.verifications+2, details)
		s.report("Extended check in progress")
		s.pack()
		s.check()
		if time.Since(s.extraStart) >= duration {
			break
		}
		s.rest(5 * time.Second)
		if free, _ := s.mem(); free < 21056*mib || s.gpu.(interface{ load() int }).load() >= 25 {
			s.previousExtra = "GPU busy. Check did not finish."
			s.extraStart = time.Time{}
			return
		}
	}
	s.previousExtra = fmt.Sprintf("Finished %d extended verification pairs. Check pairs.csv.", s.verifications-startCount)
	s.extraStart = time.Time{}
}

func (s *test) watch(details, fresh *os.File) {
	mode, desc := s.mode()
	signalUI(mode, desc)
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	nextCheck, nextFresh := time.Now().Add(30*time.Second), time.Now().Add(5*time.Minute)
	quiet, misses := 0, 0
	for {
		select {
		case <-s.stop:
			return
		case <-s.request:
			s.extended(details, time.Hour)
			mode, desc = s.mode()
			signalUI(mode, desc)
			signalUI("note", s.previousExtra)
			s.report(s.decision.mode + ". Check the tray for current status.")
			s.pack()
			nextCheck, nextFresh = time.Now().Add(30*time.Second), time.Now().Add(5*time.Minute)
			quiet, misses = 0, 0
			continue
		case <-tick.C:
		}
		s.stage = "Hold"
		s.check()
		now := time.Now()
		idle, _ := s.isIdle()
		if idle {
			quiet++
		} else {
			quiet = 0
		}
		if !now.Before(nextCheck) {
			s.liveProbes++
			r := s.probe(details, "Hold", false)
			s.timing(time.Now())
			if r.outside > 0 || r.main.extra > 0 {
				s.caution = true
				fail("A new region failed in the hold. Review the report.")
			}
			if !r.valid() {
				misses++
				signalUI("weak", "Main evidence changed. Stop GPU work.")
				if r.main.matched == 0 || misses >= 3 {
					s.caution = true
					panic(restartNeeded("Main pattern lost. Hold invalid."))
				}
				nextCheck = time.Now().Add(15 * time.Second)
			} else {
				misses = 0
				// A quiet secondary probe is inconclusive. Never promote a prediction
				// using a small light probe. Require a new full verification pair.
				if mode == "held" && !s.heavy.overlaps(r) {
					mode = "partial"
					desc = "1792 MiB. Second not repeated on last probe."
					s.decision = decision{diagnostic, "The secondary pattern was not confirmed again in monitoring."}
					s.report(s.decision.mode)
					s.pack()
				}
				signalUI(mode, desc+"  "+now.Format("15:04:05"))
				nextCheck = time.Now().Add(time.Minute)
			}
		}
		if time.Now().Before(nextFresh) {
			continue
		}
		result := "deferred-busy"
		tested, bad := 0, int64(0)
		if quiet >= 10 && misses == 0 {
			s.stage = "Fresh sample"
			tested, bad = s.freshProbe()
			result = "skipped"
			if tested > 0 {
				result = "sampled"
			}
			if bad > 0 {
				result = "mismatch"
			}
		}
		printTo(fresh, "%s,%s,%d,%d\n", time.Now().Format(time.RFC3339), result, tested, bad)
		if bad != 0 {
			s.caution = true
			fail("Fresh VRAM sample failed. Stop gaming.")
		}
		nextFresh = time.Now().Add(5 * time.Minute)
		s.report(s.decision.mode + ". Experimental. See tray for current status.")
		s.pack()
	}
}

func runSession(stop chan os.Signal, request <-chan struct{}) {
	g := openGPU()
	defer g.close()
	s := &test{gpu: g, owners: map[uintptr]bool{}, stop: stop, request: request}
	s.waitForIdle()
	s.start = time.Now()
	s.dir = filepath.Join(resultsBase(), s.start.Format("20060102-150405.000"))
	must(os.MkdirAll(filepath.Dir(s.dir), 0755))
	must(os.Mkdir(s.dir, 0755))
	g.initTest()
	count := size / 4
	if m, ok := s.gpu.(interface{ simulationWords() int }); ok {
		count = m.simulationWords()
	}
	s.a = make([]uint32, count)
	s.b = make([]uint32, count)
	s.stats = make([]uint32, maxBlocks*stride)
	defer func() {
		v := recover()
		status := "Hold released. Session ended."
		if v != nil {
			status = fmt.Sprint(v) + " No active hold."
		}
		s.report(status)
		s.pack()
		if v != nil {
			panic(v)
		}
	}()
	defer s.cleanup()
	s.execute()
}

// Worker is a separate copy of this program, with no durable background
// service. Closing the parent's private stdin pipe requests cleanup even
// after an unexpected tray exit. A hung CUDA context cannot be reused.
func workerMain() {
	defer func() {
		if v := recover(); v != nil {
			kind := "failed"
			if _, ok := v.(restartNeeded); ok {
				kind = "lost"
			}
			signalUI(kind, fmt.Sprint(v))
		}
	}()
	r := bufio.NewReader(os.Stdin)
	line, e := r.ReadString('\n')
	if e != nil || line != "VRAM3 start\n" {
		return
	}
	stop := make(chan os.Signal)
	request := make(chan struct{}, 1)
	go func() {
		for {
			cmd, err := r.ReadString('\n')
			if err != nil {
				break
			}
			if cmd == "extended\n" {
				select {
				case request <- struct{}{}:
				default:
				}
			}
		}
		close(stop)
		time.Sleep(8 * time.Second)
		os.Exit(1)
	}()
	runSession(stop, request)
}
