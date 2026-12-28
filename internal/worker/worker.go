package worker

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/willnewcombe/vram-live/internal/desktop"
)

type restartNeeded string

const Prefix = "VRAM3|"

const (
	IdleLoadLimit = 25
	IdleReadings  = 4
	IdleInterval  = 2 * time.Second
)

func signalUI(kind, msg string) {
	msg = strings.NewReplacer("\r", " ", "\n", " ", "|", "/").Replace(msg)
	fmt.Println("\n" + Prefix + kind + "|" + msg)
}
func ResultsBase() string {
	root := os.Getenv("LOCALAPPDATA")
	if root == "" {
		var err error
		root, err = os.UserHomeDir()
		must(err)
	}
	return filepath.Join(root, "VRAM-Live", "Results")
}

func (a Stats) scanRequiredMiB() int {
	if a.ScanOnly || a.Learning {
		return (a.minimumBlocks()*size + scanReserve) / mib
	}
	return 22912
}

func (s *test) isIdle() (bool, IdleReading) {
	free, total := s.mem()
	if free > total || (!s.telemetry.ScanOnly && !s.telemetry.Learning && total < 22*1024*mib) || total > 25*1024*mib {
		fail("Unexpected GPU memory capacity.")
	}
	load := s.gpu.(interface{ load() int }).load()
	need := uint64(s.telemetry.scanRequiredMiB() * mib)
	if s.telemetry.Learning {
		if s.telemetry.ScanOnly || int(total/mib) != s.telemetry.TotalMiB {
			fail("GPU capacity changed while learning.")
		}
		if s.live {
			// Regular idle samples leave at least 4 GiB free on every card.
			need = max(4096*mib+256*mib, total*75/100-uint64(len(s.held))*size)
		}
	} else if s.telemetry.ScanOnly {
		if s.live || s.telemetry.TotalMiB < 7680 || int(total/mib) != s.telemetry.TotalMiB {
			fail("Unexpected diagnostic capacity.")
		}
	} else if s.live {
		need = 18 * 1024 * mib
	}
	// Display the same sample that determined readiness. Keep the actual
	// comparison in bytes, including for live probes with fractional MiB.
	if !s.live {
		s.telemetry.FreeMiB = int(free / mib)
	}
	return free >= need && load < IdleLoadLimit, IdleReading{LoadPercent: load, RequiredMiB: int((need + mib - 1) / mib)}
}

// IdleDetail explains the latest pre-scan sample, or returns an empty string
// before the first reading and after the worker leaves the idle gate.
func (a Stats) IdleDetail() string {
	r := a.Idle
	short := r.RequiredMiB - a.FreeMiB
	switch {
	case r.RequiredMiB == 0:
		return ""
	case r.DesktopBusy && r.Reason.ValidBlock():
		return string(r.Reason) + ". Close games and full-screen apps."
	case r.DesktopBusy:
		return "Waiting for the desktop. Close games and full-screen apps."
	case short > 0 && r.LoadPercent >= IdleLoadLimit:
		return fmt.Sprintf("Free %d MiB more VRAM and reduce GPU use from %d%% to below %d%%.", short, r.LoadPercent, IdleLoadLimit)
	case short > 0:
		return fmt.Sprintf("Free %d MiB more VRAM. Close games and other GPU apps.", short)
	case r.LoadPercent >= IdleLoadLimit:
		return fmt.Sprintf("GPU use is %d%%. Waiting for it to drop below %d%%.", r.LoadPercent, IdleLoadLimit)
	default:
		return fmt.Sprintf("%d of %d quiet readings. Keep games closed.", a.IdleChecks, IdleReadings)
	}
}

// Pending heavy scans never take a large allocation while the GPU looks busy.
// Utilisation is sampled. Another program could start between samples.
func (s *test) waitForIdle() {
	signalUI("wait", "Checking available VRAM and GPU activity")
	announced := false
	good := 0
	for good < IdleReadings {
		s.sample()
		idle, reading := s.isIdle()
		if !announced && !s.telemetry.ScanOnly && !s.telemetry.Learning {
			// The tray now knows GPU identification, sensors and capacity
			// checks succeeded. This is not a successful memory test.
			signalUI("device-ready", "")
			announced = true
		}
		reading.Reason = desktop.Activity()
		reading.DesktopBusy = reading.Reason != desktop.Clear
		if idle && !reading.DesktopBusy {
			good++
		} else {
			good = 0
		}
		if good == IdleReadings {
			// Send the reset with the first scan update, so the dashboard
			// never briefly shows a busy GPU after a successful check.
			s.telemetry.IdleChecks = 0
			s.telemetry.Idle = IdleReading{}
			return
		}
		s.telemetry.IdleChecks, s.telemetry.Idle = good, reading
		s.sendStats()
		signalUI("wait", s.telemetry.IdleDetail())
		select {
		case <-s.stop:
			fail("Stopped while waiting for GPU")
		case <-time.After(IdleInterval):
		}
	}
}

func (s *test) mode() (string, string) {
	if s.unverified || len(s.held) > HeldBlocks {
		if s.recheckResult != "" {
			return "unverified", s.recheckResult
		}
		if len(s.held) > HeldBlocks {
			return "unverified", fmt.Sprintf("Expanded hold. %d MiB reserved. Stop GPU work and review the report.", len(s.held)*16)
		}
		if len(s.held) == HeldBlocks && s.selection.shifted() {
			return "unverified", "Shifted hold. Stop GPU work and review the report."
		}
		return "unverified", "New error inside hold. Waiting for idle recheck."
	}
	detail := "Main matched. Second predicted only."
	if s.decision.mode == active {
		return "held", "2 GiB. Both matched in last full pair."
	}
	if s.secondAtDiscovery > 0 || s.heavy.secondaryBins()+s.light.secondaryBins() > 0 {
		detail = "Main matched. Second seen but unconfirmed."
	}
	return "partial", "2 GiB. " + detail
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
		if free, _ := s.mem(); !desktop.GameBusy() && free >= 21056*mib && s.gpu.(interface{ load() int }).load() < 25 {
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
		if free, _ := s.mem(); desktop.GameBusy() || free < 21056*mib || s.gpu.(interface{ load() int }).load() >= 25 {
			s.previousExtra = "GPU busy. Check did not finish."
			s.extraStart = time.Time{}
			return
		}
	}
	s.previousExtra = fmt.Sprintf("Finished %d extended verification pairs. Check pairs.csv.", s.verifications-startCount)
	s.extraStart = time.Time{}
}

const (
	freshPeriod = 5 * time.Minute
	freshIdle   = 20 * time.Second
	recheckIdle = 30 * time.Second
	maxRechecks = 3
)

// A manual check can interrupt the idle countdown, but cannot reset the
// retry budget. A new worker after sleep starts with a different hold.
type watchSchedule struct {
	resumption                                holdGate
	nextCheck, nextFresh, quietSince, retryAt time.Time
	misses, attempts                          int
}

func (w *watchSchedule) resume(now time.Time) {
	w.nextCheck = now.Add(30 * time.Second)
	// Heat rechecks cover only the held buffers. Starting their clock over
	// must not postpone a fresh sample, especially after repeated pauses.
	if w.nextFresh.IsZero() {
		w.nextFresh = now.Add(freshPeriod)
	}
	w.quietSince = time.Time{}
}

func (w *watchSchedule) idle(now time.Time, quiet bool) {
	if !quiet || w.misses != 0 {
		w.quietSince = time.Time{}
	} else if w.quietSince.IsZero() {
		w.quietSince = now
	}
}
func (w *watchSchedule) quiet(now time.Time, d time.Duration) bool {
	return w.misses == 0 && !w.quietSince.IsZero() && now.Sub(w.quietSince) >= d
}
func (w *watchSchedule) due(now time.Time) bool {
	return w.attempts < maxRechecks && !now.Before(w.retryAt) && w.quiet(now, recheckIdle)
}

// A missed deadline stays due until a sample runs. Log one deferral per
// outstanding request, never one per monitoring tick. Recheck load and
// headroom here because a held probe may have run since the idle reading.
func (s *test) pollFresh(w *watchSchedule, fresh *os.File, now time.Time) bool {
	if s.telemetry.HeatPaused || now.Before(w.nextFresh) {
		return false
	}
	// Reserve the end of this quiet interval for the larger 1 GiB check.
	// A retry still minutes away must not starve ordinary samples.
	priority := s.telemetry.Pending && w.attempts < maxRechecks &&
		!now.Add(recheckIdle-freshIdle).Before(w.retryAt)
	if priority {
		// Waiting for the larger sample is not a failed or busy attempt.
		changed := !s.telemetry.FreshDeferred
		s.telemetry.FreshDeferred = true
		return changed
	}
	ready := w.quiet(now, freshIdle)
	if ready {
		idle, _ := s.isIdle()
		if !idle || desktop.GameBusy() {
			w.idle(now, false)
			ready = false
		}
	}
	if !ready && s.telemetry.FreshDeferred {
		return false
	}
	s.checkFresh(w, fresh, ready, false)
	return true
}

func (s *test) checkFresh(w *watchSchedule, fresh *os.File, idle, recheck bool) int {
	status := "deferred-busy"
	tested, bad := 0, int64(0)
	if idle && !desktop.GameBusy() {
		s.testingFresh = true
		defer func() { s.testingFresh = false }()
		s.stage = "Fresh sample"
		if recheck {
			s.stage = "Idle recheck"
			tested, bad = s.recheckFresh()
		} else {
			tested, bad = s.freshProbe()
		}
		status = "skipped"
		if tested > 0 {
			status = "sampled"
		}
		if bad != 0 {
			status = "mismatch"
			s.caution = true
		}
	} else if idle {
		// A desktop transition between readiness and allocation cancels
		// this quiet interval even if it lasts only one tick.
		w.idle(time.Now(), false)
	}
	if recheck {
		status = "recheck-" + status
	}
	now := time.Now()
	// Do not turn a confirmed fresh error into a recoverable heat event.
	var core int
	var memory string
	if bad != 0 {
		core, memory = s.readSensors()
	} else {
		core, memory = s.temperatures()
	}
	printTo(fresh, "%s,%s,%d,%d,%d,%s,%.3f\n", now.Format(time.RFC3339), status, tested, bad, core, memory, now.Sub(s.start).Seconds())
	s.timeline.fresh(status, tested)
	if bad != 0 {
		fail("Fresh memory failed outside the hold. Stop GPU work.")
	}
	if !recheck {
		// The final heartbeat can publish a snapshot before either watch
		// loop announces completion. The temporary buffers are already free.
		s.stage = "Hold"
	}
	if tested > 0 {
		s.telemetry.LastFreshUnix = now.Unix()
		s.telemetry.LastFreshMiB = tested
		s.telemetry.FreshDeferred = false
		w.nextFresh = now.Add(freshPeriod)
	} else if !recheck {
		s.telemetry.FreshDeferred = true
		if status == "skipped" {
			// We had a quiet desktop but allocation failed or headroom
			// changed during the test. Do not hammer the allocator.
			w.nextFresh = now.Add(freshPeriod)
		}
	}
	s.check()
	return tested
}

// Allow the same brief loss of some main evidence as in live monitoring.
// Losing the main pattern entirely or repeatedly invalidates the hold.
func (s *test) acceptProbe(w *watchSchedule, r checkResult) bool {
	if r.outside != 0 {
		s.caution = true
		fail("Invalid evidence or allocation outside the retained range.")
	}
	if !r.valid() {
		w.misses++
		w.quietSince = time.Time{}
		if r.main.matched == 0 || w.misses >= 3 {
			s.caution = true
			panic(restartNeeded("Main pattern lost. Hold invalid."))
		}
		signalUI("weak", "Main evidence changed. Stop GPU work.")
		w.nextCheck = time.Now().Add(15 * time.Second)
		return false
	}
	w.misses = 0
	// Never promote a prediction using a small light probe.
	if s.decision.mode == active && !s.heavy.overlaps(r) {
		s.decision = decision{diagnostic, "The secondary pattern was not confirmed again in monitoring."}
	}
	w.nextCheck = time.Now().Add(time.Minute)
	return true
}

func (s *test) announceHold() {
	s.stage = "Hold"
	s.sendStats()
	mode, detail := s.mode()
	signalUI(mode, detail)
}

// Run at most one successful automatic recheck per hold. Neither repeated
// internal errors nor a later clean pair can reset the warning or retry cap.
func (s *test) revalidate(w *watchSchedule, details, fresh *os.File, now time.Time) bool {
	if !s.telemetry.Pending || !w.due(now) {
		return false
	}
	s.check()
	if idle, _ := s.isIdle(); !idle || desktop.GameBusy() {
		w.idle(now, false)
		return false
	}
	w.attempts++
	w.retryAt = now.Add(freshPeriod)
	w.quietSince = time.Time{}
	if s.checkFresh(w, fresh, true, true) == 1024 {
		s.stage = "Rechecking held memory"
		r := s.probe(details, "Recheck", true)
		s.liveProbes++
		s.check()
		if s.acceptProbe(w, r) {
			s.recheckResult = "1 GiB fresh sample clean. Main repeated. Hold still unverified."
		}
	}
	if s.recheckResult == "" && w.attempts >= maxRechecks {
		s.recheckResult = "Idle check incomplete after 3 attempts. Hold still unverified."
	}
	s.telemetry.Pending = s.recheckResult == ""
	if w.misses == 0 {
		s.announceHold()
	} else {
		s.sendStats()
	}
	return true
}

func (s *test) watch(details, fresh *os.File) {
	if s.telemetry.Learning {
		s.publishLearned()
	} else {
		s.announceHold()
	}
	s.monitoring = true
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	var w watchSchedule
	w.resume(time.Now())
	for {
		extended := false
		select {
		case <-s.stop:
			return
		case <-s.request:
			extended = true
		case <-tick.C:
		}
		s.watchStep(&w, details, fresh, extended)
	}
}

func (s *test) pollDefault(w *watchSchedule, details, fresh *os.File, extended bool) {
	if extended {
		s.extended(details, time.Hour)
		s.check()
		if w.misses == 0 {
			s.announceHold()
		} else {
			signalUI("weak", "Main evidence changed. Stop GPU work.")
		}
		signalUI("note", s.previousExtra)
		s.report(s.decision.mode + ". Check the tray for current status.")
		s.pack()
		w.resume(time.Now())
		return
	}
	idle, _ := s.isIdle()
	now := time.Now()
	w.idle(now, idle && !desktop.GameBusy())
	changed := false
	if !now.Before(w.nextCheck) {
		previous, misses := s.decision.mode, w.misses
		r := s.probe(details, "Hold", false)
		s.liveProbes++
		s.check()
		if s.acceptProbe(w, r) {
			s.announceHold()
		}
		changed = previous != s.decision.mode || misses != w.misses
		if changed {
			// Require a new idle interval after the first unexpected bin.
			w.quietSince = time.Time{}
		}
	}
	if s.revalidate(w, details, fresh, time.Now()) {
		changed = true
	} else if s.pollFresh(w, fresh, time.Now()) {
		s.sendStats()
		changed = true
	}
	if changed {
		s.report(s.decision.mode + ". Experimental. See tray for current status.")
		s.pack()
	}
}

func runSession(stop chan os.Signal, request <-chan struct{}, origin Origin) {
	cooling := origin == Cooling || origin == CoolingMemory
	g := openGPU()
	defer g.close()
	s := &test{origin: origin, gpu: g, owners: map[uintptr]bool{}, stop: stop, request: request}
	profile, err := g.profile()
	must(err)
	profile, automatic := profile.forSession(origin)
	s.telemetry = profile
	if automatic {
		s.sendSnapshot("auto-learn")
	} else {
		s.sendStats()
	}
	if origin == Diagnostic && !profile.ScanOnly {
		fail("GPU changed. Reopen VRAM Live to identify the card.")
	}
	if profile.ScanOnly && origin != Diagnostic {
		fail("No automatic test at sign-in or recovery. Choose Rescan when idle to start Learn & hold.")
	}
	s.autoScan = true
	if cooling {
		s.memAvailable = origin == CoolingMemory
		s.waitForCooling()
	} else {
		s.waitForIdle()
	}
	select {
	case <-stop:
		return
	default:
	}
	s.checkDesktop(desktop.Activity())
	s.start = time.Now()
	s.dir = filepath.Join(ResultsBase(), s.start.Format("20060102-150405.000"))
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
		s.live = false
		s.telemetry.HeatPaused = false
		s.telemetry.HeatPauseUnix = 0
		s.telemetry.FreshDeferred = false
		s.telemetry.Pending = false
		status := "Hold released. Session ended."
		if s.telemetry.ScanOnly {
			status = "Test complete."
			if v != nil {
				s.diagnosticComplete = false
			}
		}
		if v != nil {
			status = fmt.Sprint(v) + " No active hold."
		}
		s.report(status)
		s.pack()
		if v != nil {
			panic(v)
		}
		if s.telemetry.ScanOnly && s.diagnosticComplete {
			if s.finishedWithoutHold {
				s.sendSnapshot("sample-clean")
				return
			}
			s.sendStats()
			if s.diagnosticFailures > 0 {
				signalUI("faults", "VRAM errors detected. Stop GPU work and review the report.")
			} else {
				signalUI("clear", "No errors observed in the sample. No memory held.")
			}
		}
	}()
	defer s.cleanup()
	s.execute()
}

// Worker is a separate copy of this program, with no durable background
// service. Closing the parent's private stdin pipe requests cleanup even
// after an unexpected tray exit. A hung CUDA context cannot be reused.
func Run() {
	defer func() {
		if v := recover(); v != nil {
			kind := "failed"
			if trip, ok := v.(thermalTrip); ok {
				kind = "heat-stop"
				if trip.eligible {
					kind = "thermal"
				}
				signalUI(kind, fmt.Sprintf("%d %d", trip.core, trip.memory))
				return
			}
			if reason, ok := v.(desktopInterruption); ok {
				signalUI("desktop-interruption", string(reason))
				return
			}
			if _, ok := v.(restartNeeded); ok {
				kind = "lost"
			}
			signalUI(kind, fmt.Sprint(v))
		}
	}()
	r := bufio.NewReader(os.Stdin)
	line, e := r.ReadString('\n')
	origin, ok := parseOrigin(line)
	if e != nil || !ok {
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
	runSession(stop, request, origin)
}
