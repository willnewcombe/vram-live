package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/willnewcombe/vram-live/internal/worker"
)

// UI state is built on the tray thread only. The last thermal stop is a
// historical note. A new session never inherits the previous held map.
type displayState struct {
	CheckClock                                     int64
	ShowBands                                      bool
	ShowOnWake, WakeUnavailable, CanNotify, Notify bool
	Progress                                       scanView
	Updates                                        updateView
	Status                                         update
	CanLearn, CanReturn, AutoDiscovery             bool
	Stats                                          worker.Stats
	History                                        [45]int
	Samples                                        int
	SignIn, CanCheck, CanRescan, CanPause, Report  bool
	Hot                                            bool
	LastStop                                       string
	StartupHint                                    string
}

type stateStyle struct{ colour, caption, eyebrow, heading string }

func expandedHold(a worker.Stats) bool {
	return a.OriginalHoldSize() && a.HeldMiB > worker.HeldBlocks*16
}

func style(code string) stateStyle {
	switch code {
	case "learned":
		return stateStyle{"teal", "Learned hold active", "LEARN & HOLD    /    MONITORING", "Learned hold active"}
	case "held":
		return stateStyle{"teal", "Active · both patterns matched", "HOLD ACTIVE", "Both patterns matched"}
	case "partial":
		return stateStyle{"teal", "Active · partial match", "HOLD ACTIVE", "Partial match"}
	case "unverified":
		return stateStyle{"amber", "Degraded · stop GPU work", "DEGRADED HOLD", "New errors inside hold"}
	case "failed":
		return stateStyle{"red", "Stopped · no valid hold", "STOPPED", "No valid hold"}
	case "cooling":
		return stateStyle{"red", "Cooling · no active hold", "COOLING DOWN", "Hold released"}
	case "heat-pause":
		return stateStyle{"amber", "Heat pause · VRAM reserved, unverified", "VRAM RESERVED    /    UNVERIFIED", "Heat pause"}
	case "heat-recheck":
		return stateStyle{"amber", "Heat recheck · VRAM reserved, unverified", "VRAM RESERVED    /    UNVERIFIED", "Heat recheck"}
	case "hot":
		return stateStyle{"amber", "Near temperature limit · stop GPU work", "TEMPERATURE WARNING", "Near temperature limit"}
	case "weak":
		return stateStyle{"amber", "Degraded · stop GPU work", "DEGRADED HOLD", "Main pattern changed"}
	case "scan":
		return stateStyle{"blue", "Scanning · keep games closed", "MEMORY TEST", "Scanning memory"}
	case "paused":
		return stateStyle{"gray", "Paused", "MONITORING OFF", "Paused"}
	case "sleep":
		return stateStyle{"gray", "Suspended", "SUSPENDED", "Waiting for wake"}
	case "queued":
		return stateStyle{"blue", "Scan pending · no hold", "NO ACTIVE HOLD", "Scan pending"}
	default:
		return stateStyle{"blue", "Waiting for an idle GPU", "NO ACTIVE HOLD", "Waiting for an idle GPU"}
	}
}

// A telemetry update can reach the tray just before its status update.
// Never suggest gaming on incomplete or newly degraded evidence.
func (d displayState) visualCode() string {
	if d.scanOnly() {
		switch d.Status.code {
		case "clear":
			if d.Stats.Faulty > 0 {
				return "faults"
			}
		case "scan", "wait":
			if d.Hot {
				return "hot"
			}
		case "faults", "queued", "paused", "sleep", "failed":
		default:
			// Never interpret a stale hold result as a diagnostic result.
			return "failed"
		}
		return d.Status.code
	}
	if d.Hot && (d.Status.code == "scan" || d.Status.code == "wait") {
		return "hot"
	}
	if d.Status.code == "heat-pause" || d.Stats.HeatPaused && monitoring(d.Status.code) {
		if d.Stats.HeldMiB <= 0 {
			return "failed"
		}
		if d.Stats.Stage == "Heat recheck" {
			return "heat-recheck"
		}
		return "heat-pause"
	}
	if d.Stats.Learning {
		switch d.Status.code {
		case "learned":
			if !d.Stats.LearnedResult() {
				return "failed"
			}
		case "wait", "scan":
		case "queued", "paused", "sleep", "failed":
			return d.Status.code
		default:
			return "failed"
		}
		if d.Hot || worker.NearLimit(d.Stats.CoreC, d.Stats.MemoryC) {
			return "hot"
		}
		return d.Status.code
	}
	switch d.Status.code {
	case "learned":
		return "failed"
	case "held", "partial":
		if !d.Stats.OriginalHoldSize() {
			return "queued"
		}
		if d.Stats.Unexpected > 0 || d.Stats.Pending || d.Stats.Shifted {
			return "unverified"
		}
		if d.Hot {
			return "hot"
		}
	}
	return d.Status.code
}

func (d displayState) finishedScan() bool {
	return d.Status.code == "clear" || d.Status.code == "faults"
}

func (d displayState) scanOnly() bool {
	return d.Stats.ScanOnly || d.finishedScan()
}

func (d displayState) stateStyle() stateStyle {
	if d.scanOnly() {
		return d.resultStyle(d.visualCode())
	}
	code := d.visualCode()
	st := style(code)
	if code == "unverified" && d.Stats.Shifted {
		st.heading = "Shifted hold"
		if expandedHold(d.Stats) {
			st.heading = "Expanded hold"
			st.eyebrow = "VRAM RESERVED    /    UNVERIFIED"
			st.caption = "Expanded hold · stop GPU work"
		}
	}
	return st
}

func (c *controller) canCheck() bool {
	if c.stats.ScanOnly || c.learning() {
		return false
	}
	switch c.status.code {
	case "held", "partial", "unverified":
		return c.task != nil && !c.task.stopping && !c.paused && !c.asleep && !c.hot
	}
	return false
}
func (c *controller) display(signIn, report bool) displayState {
	d := displayState{Status: c.status, CanLearn: c.canLearn(), CanReturn: c.learning() && !c.asleep, SignIn: signIn && !c.learning(), Report: report, CanCheck: c.canCheck(),
		CanRescan: !c.asleep && !c.paused && c.status.code != "scan" && c.status.code != "wait" && c.status.code != "queued" && c.status.code != "cooling",
		CanPause:  !c.asleep, LastStop: c.lastStop, StartupHint: c.startupHint}
	d.AutoDiscovery = !c.diagnosticOnly && c.stats.ScanOnly && c.stats.Faulty == 0 &&
		(c.status.code == "clear" || c.status.code == "paused" || c.status.code == "sleep" || c.status.code == "failed")
	d.CanNotify, d.Notify = c.canRequestReady() && (c.holdProfile() || c.learning()), c.readyRequested
	// A completed diagnostic has no running worker. Keep the result but
	// never present temperatures, usage or reservations as live afterwards.
	a := c.stats
	d.Stats = worker.Stats{ScanOnly: a.ScanOnly, Model: a.Model, TotalMiB: a.TotalMiB, Learning: c.learning()}
	if c.learning() {
		d.StartupHint = ""
	}
	if c.learning() && c.status.code == "failed" {
		d.CanPause = false
	}
	if d.scanOnly() {
		d.SignIn, d.CanCheck, d.StartupHint = false, false, ""
		if d.finishedScan() || c.status.code == "failed" {
			d.CanPause = false
			if d.finishedScan() {
				d.Stats.TestedMiB, d.Stats.Faulty, d.Stats.ElapsedSeconds = a.TestedMiB, a.Faulty, a.ElapsedSeconds
			}
			return d
		}
	}
	if c.task != nil && !c.task.stopping && !c.asleep && !c.paused {
		d.Stats, d.History, d.Samples, d.Hot = c.stats, c.history, c.samples, c.hot
		if d.Status.code == "heat-pause" {
			// Keep the menu and tooltip current as the temperature drops.
			d.Status.detail = "Stop GPU work. Testing will resume after cooling."
			if a.Stage == "Heat recheck" {
				d.Status.detail = "Stop GPU work. Checking the reserved buffers again."
			}
		}
		if d.Status.code == "cooling" {
			// The GPU may still be reporting temperatures during cooldown.
			// Those readings are independent of the discarded hold.
			d.Stats = worker.Stats{Model: a.Model, TotalMiB: a.TotalMiB, CoreC: a.CoreC, MemoryC: a.MemoryC, FreeMiB: a.FreeMiB}
		}
	}
	if monitoring(d.Status.code) && d.Stats.HeldMiB > 0 {
		d.CheckClock = time.Now().Unix()
	}
	d.Progress = c.scanView(d)
	return d
}

func (d displayState) paused() bool { return d.Status.code == "paused" }

func (d displayState) normalScan() bool {
	return d.Status.code == "scan" && d.Stats.Round <= 2 &&
		!strings.Contains(strings.ToLower(d.Status.detail), "extended")
}

func (d displayState) hero() (st stateStyle, body, number, unit string) {
	code := d.visualCode()
	if d.showProgress() {
		return d.progressHero(d.stateStyle())
	}
	if d.scanOnly() {
		return d.diagnosticHero(code)
	}
	st, body = d.stateStyle(), d.Status.detail
	a := d.Stats
	if a.HeldMiB > 0 {
		number, unit = fmt.Sprintf("%.1f", float64(a.HeldMiB)/1024), "GiB held"
		if a.Learning || expandedHold(a) {
			number, unit = fmt.Sprint(a.HeldMiB), "MiB held"
		}
	}
	switch code {
	case "learned":
		body = "The same errors repeated and fresh memory tested clean. Try gaming cautiously. Memory can still move."
	case "held":
		body = "You can try gaming now. Both patterns matched in the last full check. Memory can still move."
	case "partial":
		body = "You can try gaming now. The main pattern matched. The second region is reserved but unconfirmed."
	case "heat-pause":
		body = fmt.Sprintf("Stop GPU work. Checks resume after %d s at %d °C core or cooler and below %d °C memory if available.", worker.HoldCoolInterval/time.Second, worker.HoldResumeC, worker.MemoryWarningC)
	case "heat-recheck":
		body = "Stop GPU work. VRAM Live is checking the same buffers again. Wait for a teal result."
		if expandedHold(a) {
			body = "Stop GPU work. We’re checking the same buffers again. This expanded hold stays unverified."
		}
	case "hot":
		body = fmt.Sprintf("Stop GPU work and let the card cool. Testing stops at %d °C core or %d °C memory.", worker.CoreLimitC, worker.MemoryLimitC)
		if monitoring(d.Status.code) {
			body = fmt.Sprintf("Stop GPU work. Testing pauses at %d °C core. The hold ends at %d °C core or %d °C memory.", worker.CoreLimitC, worker.HoldLimitC, worker.MemoryLimitC)
		}
	case "unverified":
		if expandedHold(a) {
			body = fmt.Sprintf("Stop GPU work. Extra faults and their margins needed %d MiB more than 2 GiB. This hold stays unverified.", a.HeldMiB-worker.HeldBlocks*16)
		} else if a.Shifted {
			body = "Stop GPU work. Extra errors changed which 2 GiB we kept. This hold remains unverified."
		} else if a.Pending || d.Status.code != "unverified" {
			body = "Stop GPU work. The memory stays reserved while VRAM Live waits to recheck it when idle."
		} else {
			body = "Stop GPU work. " + body
		}
	case "queued":
		if d.Status.code != "queued" {
			body = "Waiting for current memory readings. Keep games closed."
		}
		number, unit = "", ""
	case "cooling":
		number, unit = "0", "GiB held"
	case "failed":
		number, unit = "!", "Stopped"
		if d.Status.code != "failed" {
			body = "Stop GPU work. The app could not confirm a valid hold."
		}
	case "paused":
		body = "Resume starts both rounds from the beginning when the GPU is idle. Sleep keeps the app paused."
		if a.Learning && a.Model != "RTX 3090 Ti" {
			body = "Resume starts Learn & hold again when the GPU is idle. Sleep keeps the app paused."
		}
		number, unit = "II", "Offline"
	case "sleep":
		number, unit = "II", "Offline"
	case "weak":
		body = "Stop GPU work while VRAM Live checks whether the original errors still repeat."
	}
	return
}
