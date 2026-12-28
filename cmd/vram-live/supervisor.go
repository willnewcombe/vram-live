package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/willnewcombe/vram-live/internal/desktop"
	"github.com/willnewcombe/vram-live/internal/worker"
)

const wakeDelay = 12 * time.Second

type update struct{ code, detail string }
type job struct {
	cmd                *exec.Cmd
	pipe               io.WriteCloser
	news               chan update
	done               chan struct{}
	stopping           bool
	started, heartbeat time.Time
}

func launchWorker(now time.Time, origin worker.Origin) (*job, error) {
	line := "VRAM3 " + string(origin) + "\n"
	exe, e := os.Executable()
	if e != nil {
		return nil, e
	}
	cmd := exec.Command(exe, "--worker")
	in, e := cmd.StdinPipe()
	if e != nil {
		return nil, e
	}
	out, e := cmd.StdoutPipe()
	if e != nil {
		in.Close()
		return nil, e
	}
	cmd.Stderr = cmd.Stdout
	if e = cmd.Start(); e != nil {
		in.Close()
		out.Close()
		return nil, e
	}
	j := &job{cmd: cmd, pipe: in, news: make(chan update, 64), done: make(chan struct{}), started: now, heartbeat: now}
	go func() {
		defer close(j.done)
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, worker.Prefix) {
				continue
			}
			code, detail, ok := strings.Cut(strings.TrimPrefix(line, worker.Prefix), "|")
			if !ok {
				continue
			}
			select {
			case j.news <- update{code, detail}:
			default: // Never let a stalled tray consume a GPU worker forever.
				_ = cmd.Process.Kill()
			}
		}
		_ = cmd.Wait()
	}()
	if _, e = io.WriteString(in, line); e != nil {
		j.stop()
		return nil, e
	}
	return j, nil
}
func (j *job) stop() {
	if j == nil || j.stopping {
		return
	}
	j.stopping = true
	if j.pipe != nil {
		_ = j.pipe.Close()
	}
	if j.cmd != nil {
		go func() {
			select {
			case <-j.done:
			case <-time.After(10 * time.Second):
				_ = j.cmd.Process.Kill()
			}
		}()
	}
}
func (j *job) ended() bool {
	select {
	case <-j.done:
		return true
	default:
		return false
	}
}

// LastWakeTime is a system-wide interrupt count. Treat it as an opaque
// generation. A failed read or initial successful sample is never a wake.
type wakeClock struct {
	stamp uint64
	known bool
}

func (w *wakeClock) sample(stamp uint64, ok bool) bool {
	if !ok {
		return false
	}
	changed := w.known && stamp > w.stamp
	if !w.known || changed {
		w.known = true
		w.stamp = stamp
	}
	return changed
}

type controller struct {
	durationHistory                                  timingHistory
	origin                                           worker.Origin
	login                                            bool
	interruption                                     string
	timings                                          [3]scanTiming
	learnCard                                        worker.Stats
	diagnosticOnly                                   bool
	learnOption                                      bool
	startupHint                                      string
	deviceReady, readyRequested                      bool
	previewAt                                        time.Time
	hot, warned, thermalUsed, cooling, requireMemory bool
	lastStop                                         string
	pauseProbes                                      int
	history                                          [45]int
	samples                                          int
	task                                             *job
	startJob                                         func(time.Time, worker.Origin) (*job, error)
	status                                           update
	stats                                            worker.Stats
	reportSession                                    string
	flagged                                          bool
	notice                                           string
	due, last, lastWake, sleepAt                     time.Time
	paused, asleep, stopped, retried                 bool
}

func (c *controller) queue(now time.Time, delay time.Duration, origin worker.Origin, detail string) {
	c.origin, c.interruption = origin, ""
	// A paused cooldown still owes the entire cooling interval. A learned
	// session can only use its own worker, even after a wake or resume.
	if c.cooling {
		c.origin = worker.Cooling
		if c.requireMemory {
			c.origin = worker.CoolingMemory
		}
	} else if c.learning() {
		c.origin = worker.Learn
		if origin == worker.Wake {
			c.origin = worker.LearnWake
		}
	} else if c.diagnosticOnly && origin == worker.Manual {
		c.origin = worker.Diagnostic
	}
	c.readyRequested, c.learnOption = false, false
	c.task.stop()
	c.due = now.Add(delay)
	c.status = update{"queued", detail}
	if c.cooling {
		c.status = update{"cooling", "No memory held. Waiting for a cool, idle desktop."}
	}
}
func (c *controller) failClosed(detail string) {
	c.interruption = ""
	c.task.stop()
	c.due = time.Time{}
	c.cooling, c.hot = false, false
	c.status = update{"failed", detail}
	c.notice = "No valid hold. " + detail
	if c.stats.ScanOnly {
		c.notice = "Test stopped. " + detail
	}
}

// An interruption is terminal for the current worker. Queue one brand-new
// scan after cleanup. The normal worker still requires four quiet readings.
// A retry has its own origin and cannot recursively grant another retry.
func (c *controller) desktopInterrupted(reason desktop.Reason, now time.Time) {
	a := c.stats
	if !reason.ValidBlock() || !c.origin.DesktopRetryAllowed() || !c.deviceReady ||
		!c.holdProfile() || a.TotalMiB < 22912 || a.Learning || c.cooling || c.thermalUsed ||
		c.paused || c.asleep || c.stopped || c.hot || c.retried || c.flagged || c.learnOption ||
		(c.status.code != "scan" && c.status.code != "wait") || a.Round < 0 || a.Round > 2 ||
		a.CoreC < 1 || worker.NearLimit(a.CoreC, a.MemoryC) || a.ExtendedSeconds != 0 || a.Pairs != 0 ||
		a.HeatPaused || a.Pending || a.Shifted || a.Unexpected != 0 || a.Probes != 0 {
		c.failClosed("Scan interrupted. Check the report before rescanning.")
		return
	}
	summary := string(reason) + " before the scan."
	if a.Round > 0 {
		summary = fmt.Sprintf("%s. Round %d stopped at %02d:%02d.", reason, a.Round, a.ElapsedSeconds/60, a.ElapsedSeconds%60)
	}
	c.queue(now, 0, worker.DesktopRetry, "Scan interrupted. No hold. One fresh scan when idle.")
	c.interruption = summary
	c.notice = summary + " No hold. One retry when idle."
}

func (c *controller) accept(u update, now time.Time) {
	if c.task == nil || c.task.stopping {
		return
	}
	c.task.heartbeat = now
	if c.automaticEvent(u) {
		return
	}
	if u.code == "desktop-interruption" {
		c.desktopInterrupted(desktop.Reason(u.detail), now)
		return
	}
	if monitoring(u.code) {
		c.interruption = ""
	}
	if c.status.code == "scan" && (u.code == "held" || u.code == "partial" || u.code == "learned" || u.code == "clear" || u.code == "faults") {
		defer c.saveTiming()
	}
	if c.heatEvent(u) || c.learningEvent(u) {
		return
	}
	if c.stats.ScanOnly {
		switch u.code {
		case "lost", "held", "partial", "weak", "unverified", "device-ready", "cooled":
			c.failClosed("Diagnostic interrupted. Start a new test manually.")
			return
		}
	}
	if c.cooling {
		switch u.code {
		case "cooled":
			c.cooling = false
			c.status = update{"scan", u.detail}
			c.stats = worker.Stats{}
			c.samples = 0
			c.history = [45]int{}
			return
		case "cooling":
			c.status = u
			return
		case "stats", "failed", "ping":
		case "lost":
			c.failClosed("Cooling interrupted. Review before rescanning.")
			return
		default:
			return
		}
	}
	switch u.code {
	case "clear", "faults":
		if !c.stats.DiagnosticResult(u.code == "faults") {
			c.failClosed("Diagnostic result incomplete. Review the report.")
			return
		}
		c.task.stop()
		c.due = time.Time{}
		c.hot = false
		c.status = u
		c.notice = u.detail
		return
	case "device-ready":
		if u.detail == "" && c.status.code == "wait" {
			c.deviceReady = true
		}
		return
	case "thermal", "heat-stop":
		c.thermalStop(now, u.detail, u.code == "thermal")
		return
	case "stats":
		v, ok := worker.ReadStats(u.detail)
		if !ok || !c.validHeatUpdate(v) || !c.validLearnUpdate(v) {
			c.failClosed("Invalid worker readings. Stop GPU work and review the report.")
			return
		}
		if c.cooling && (v.Session != "" || v.HeldMiB != 0) {
			return
		}
		if c.stats.Model != "" && (v.Model != c.stats.Model || v.ScanOnly != c.stats.ScanOnly || v.TotalMiB != c.stats.TotalMiB) {
			c.failClosed("GPU identity changed. Review before scanning again.")
			return
		}
		// Expansion is decided once, at discovery. A worker can add fault
		// observations, but cannot resize or replace a selected range.
		old := c.stats
		if (expandedHold(old) || expandedHold(v) && old.HeldMiB > 0) &&
			(v.Session != old.Session || v.HeldMiB != old.HeldMiB || v.First != old.First) {
			c.failClosed("The expanded hold changed. Stop GPU work and review the report.")
			return
		}
		c.stats = v
		if v.HeatPaused {
			c.pauseProbes = v.Probes
		}
		if v.ScanOnly {
			c.deviceReady = false
			c.readyRequested = false
		}
		c.updateHeat(v)
		if v.CoreC > 0 {
			if c.samples == len(c.history) {
				copy(c.history[:], c.history[1:])
				c.samples--
			}
			c.history[c.samples] = v.CoreC
			c.samples++
		}
		if v.Session != "" {
			c.reportSession = v.Session
		}
		return
	case "note":
		c.notice = u.detail
		return
	case "ping":
		return
	case "lost":
		if !c.retried && c.interruption == "" {
			c.retried = true
			c.queue(now, 30*time.Second, worker.HoldRecovery, "Hold lost. Waiting to rescan.")
			c.notice = u.detail + " Close games. One automatic retry when idle."
			return
		}
		c.failClosed(u.detail + " Automatic retry exhausted.")
		return
	case "failed":
		c.failClosed(u.detail)
		return
	case "held", "partial", "weak", "scan", "wait", "unverified":
		if expandedHold(c.stats) && (u.code == "held" || u.code == "partial") {
			u = update{"unverified", "Expanded hold. Stop GPU work and review the report."}
		}
		// Routine startup, scans and healthy probes are silent. Alert once
		// when something changes that merits attention during a session.
		if u.code == "unverified" && !c.flagged {
			c.flagged = true
			c.notice = "New errors inside the hold. Memory is still reserved. Close GPU apps for an idle check."
			if expandedHold(c.stats) {
				c.notice = fmt.Sprintf("Expanded hold. %d MiB reserved but unverified. Stop GPU work and check the report.", c.stats.HeldMiB)
			} else if c.stats.Shifted {
				c.notice = "Shifted hold. Extra errors found. Stop GPU work and check the report."
			}
		}
		if u.code == "weak" && c.status.code != "weak" {
			c.notice = "Evidence changed. Stop GPU work and check the dashboard."
		}
		if c.flagged && (u.code == "held" || u.code == "partial") {
			u = update{"unverified", "Extra errors occurred inside this hold. Check the session report."}
		}
		c.status = u
	}
}

// The tray can receive WM_POWERBROADCAST twice for a single transition.
// In particular PBT_APMRESUMESUSPEND may arrive minutes after the automatic
// wake. It must not reset the retry budget or end a new scan.
func (c *controller) wake(now time.Time) {
	c.suspendLearning(now)
	c.asleep = false
	c.lastWake = now
	c.sleepAt = time.Time{}
	if c.learning() && c.status.code == "failed" {
		return
	}
	if c.stats.ScanOnly {
		c.task.stop()
		c.due = time.Time{}
		c.paused = true
		c.notice = ""
	}
	if c.paused {
		c.status = update{"paused", "Paused until you resume."}
		return
	}
	previouslyFailed := c.status.code == "failed"
	c.retried = false
	c.thermalUsed = c.cooling
	if !c.cooling {
		// A report from before sleep cannot explain the upcoming rescan.
		c.reportSession = ""
	}
	c.queue(now, wakeDelay, worker.Wake, "Woke from sleep. Waiting for the GPU.")
	c.notice = ""
	if previouslyFailed {
		c.notice = "The previous scan failed. Starting a fresh check after wake when the GPU is quiet."
	}
}

func (c *controller) dispatch(event string, now time.Time) {
	if c.stopped {
		return
	}
	defer c.preview(now)
	defer c.finishReadyRequest()
	switch event {
	case "learn":
		c.beginLearning(now)
	case "default":
		if c.learning() && !c.asleep {
			c.returnToDefault()
		}
	case "notify-ready":
		if c.canRequestReady() {
			c.readyRequested = !c.readyRequested
		}
	case "preview":
		c.previewAt = now.Add(previewDelay)
	case "stop":
		c.interruption = ""
		c.stopped = true
		c.task.stop()
		c.due = time.Time{}
		return
	case "sleep":
		c.interruption = ""
		c.suspendLearning(now)
		if !c.asleep {
			c.sleepAt = now
		}
		c.asleep = true
		c.task.stop()
		c.due = time.Time{}
		c.notice = ""
		if c.status.code != "failed" && !c.paused {
			c.status = update{"sleep", "Suspended. The old hold is invalid."}
		}
	case "wake", "wake-stamp", "wake-user", "wake-auto":
		if !c.asleep {
			// User presence is secondary. Only an outstanding suspension, a
			// changed system wake stamp or the primary event proves a new wake.
			if event == "wake-user" || event == "wake" && !c.lastWake.IsZero() {
				return
			}
			if !c.lastWake.IsZero() && now.Sub(c.lastWake) >= 0 && now.Sub(c.lastWake) < 10*time.Second {
				return
			}
		}
		c.wake(now)
	case "pause":
		c.interruption = ""
		c.paused = true
		c.notice = ""
		c.task.stop()
		c.due = time.Time{}
		c.status = update{"paused", "Paused until you resume."}
	case "resume", "rescan", "start":
		origin := worker.Manual
		if event == "start" {
			origin = worker.AppLaunch
			if c.login {
				origin = worker.SignIn
			}
		}
		if c.cooling && event == "rescan" {
			return
		}
		if !c.cooling {
			c.thermalUsed = false
		}
		c.paused = false
		c.retried = false
		if !c.asleep {
			c.queue(now, 0, origin, "Starting GPU checks")
		}
	case "tick":
		// If Windows issued a suspension but missed the resume, a running
		// timer following the clock gap (or 12 s of timer activity) recovers
		// even when the native wake stamp is unavailable. A gap without a
		// suspend never grants a failed worker a new attempt.
		if c.asleep && (worker.Interrupted(c.last, now) || now.Sub(c.sleepAt) >= 12*time.Second) {
			c.wake(now)
			break
		}
		// A missing power broadcast must not leave an old success visible.
		if !c.paused && !c.asleep && c.task != nil && !c.task.stopping && worker.Interrupted(c.last, now) {
			// An interruption is not a confirmed resume. Preserve any hard
			// failure already sent and charge a retry to this same session.
			j := c.task
			for len(j.news) > 0 {
				if u := <-j.news; u.code == "failed" || u.code == "desktop-interruption" || u.code == "thermal" || u.code == "heat-stop" {
					c.accept(u, now)
				}
			}
			if !j.stopping {
				if j.ended() || c.retried || c.interruption != "" || c.cooling || c.stats.ScanOnly || c.learning() {
					c.failClosed("Monitoring interrupted. Review results before rescanning.")
				} else {
					c.retried = true
					c.queue(now, 12*time.Second, worker.HoldRecovery, "Clock gap. Waiting for a fresh scan.")
					c.notice = "Monitoring interrupted. Previous evidence discarded. One automatic retry."
				}
			}
		}
	}
	c.last = now
	if c.task != nil {
		j := c.task
		ended := j.ended()
		for len(j.news) > 0 {
			c.accept(<-j.news, now)
		}
		if ended {
			if !j.stopping {
				c.failClosed("GPU process ended unexpectedly. Check the results folder.")
			}
			c.task = nil
		} else if !j.stopping && now.Sub(j.heartbeat) > 20*time.Second {
			c.failClosed("GPU process stopped responding.")
		}
	}
	if !c.paused && !c.asleep && c.task == nil && !c.due.IsZero() && !now.Before(c.due) {
		c.due = time.Time{}
		if !c.cooling {
			c.reportSession = ""
		}
		if c.startJob == nil {
			c.failClosed("GPU worker unavailable.")
			return
		}
		j, e := c.startJob(now, c.origin)
		if e != nil {
			c.failClosed(fmt.Sprintf("Could not start the GPU process. %v", e))
			return
		}
		c.task = j
		if !c.cooling {
			c.deviceReady = false
		}
		c.stats = c.learnCard
		c.learnOption = false
		c.samples = 0
		c.history = [45]int{}
		c.flagged, c.hot, c.warned = false, false, false
		if c.cooling {
			c.status = update{"cooling", "Waiting for a cool card and idle desktop."}
			return
		}
		c.status = update{"wait", "Waiting for GPU activity to settle"}
	}
}
