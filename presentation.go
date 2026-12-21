package main

import (
	"fmt"
	"strings"
)

// UI state is built on the tray thread only. The last thermal stop is a
// historical note. A new session never inherits the previous held map.
type displayState struct {
	Status                                        update
	Stats                                         liveStats
	History                                       [45]int
	Samples                                       int
	SignIn, CanCheck, CanRescan, CanPause, Report bool
	Hot                                           bool
	LastStop                                      string
	StartupHint                                   string
}

type stateStyle struct{ colour, caption, eyebrow, heading string }

func style(code string) stateStyle {
	switch code {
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
	switch d.Status.code {
	case "held", "partial":
		if d.Stats.HeldMiB != heldBlocks*16 {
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

func (d displayState) stateStyle() stateStyle { return style(d.visualCode()) }

func (c *controller) canCheck() bool {
	switch c.status.code {
	case "held", "partial", "unverified":
		return c.task != nil && !c.task.stopping && !c.paused && !c.asleep && !c.hot
	}
	return false
}
func (c *controller) display(signIn, report bool) displayState {
	d := displayState{Status: c.status, SignIn: signIn, Report: report, CanCheck: c.canCheck(),
		CanRescan: !c.asleep && !c.paused && c.status.code != "scan" && c.status.code != "wait" && c.status.code != "queued" && c.status.code != "cooling",
		CanPause:  !c.asleep, LastStop: c.lastStop, StartupHint: c.startupHint}
	if c.task != nil && !c.task.stopping && !c.asleep && !c.paused {
		d.Stats, d.History, d.Samples, d.Hot = c.stats, c.history, c.samples, c.hot
		if d.Status.code == "cooling" {
			// The GPU may still be reporting temperatures during cooldown.
			// Those readings are independent of the discarded hold.
			d.Stats = liveStats{CoreC: c.stats.CoreC, MemoryC: c.stats.MemoryC, FreeMiB: c.stats.FreeMiB}
		}
	}
	return d
}

func (d displayState) paused() bool { return d.Status.code == "paused" }

func (d displayState) normalScan() bool {
	return d.Status.code == "scan" && d.Stats.Round <= 2 &&
		!strings.Contains(strings.ToLower(d.Status.detail), "extended")
}

// Sweep is set before the work starts. The two progress bars count only
// sweeps known to have finished, never the one currently on the ring.
func (a liveStats) completedSweeps() int {
	switch a.Round {
	case 1:
		if a.HeldMiB == heldBlocks*16 {
			return passes
		}
		return max(0, a.Sweep-1)
	case 2:
		if a.Stage == "Held alone" || a.Pairs > 0 {
			return 2 * passes
		}
		return passes + max(0, a.Sweep-1)
	}
	return 0
}

func (d displayState) hero() (st stateStyle, body, number, unit string) {
	code := d.visualCode()
	st, body = style(code), d.Status.detail
	a := d.Stats
	if a.HeldMiB > 0 {
		number, unit = fmt.Sprintf("%.1f", float64(a.HeldMiB)/1024), "GiB held"
	}
	switch code {
	case "held":
		body = "You can try gaming now. Both patterns matched in the last full check. Memory can still move."
	case "partial":
		body = "You can try gaming now. The main pattern matched. The second region is reserved but unconfirmed."
	case "hot":
		body = fmt.Sprintf("Stop GPU work and let the card cool. The hold ends at %d °C core or %d °C memory.", coreLimitC, memoryLimitC)
	case "unverified":
		if a.Shifted {
			st.heading = "Shifted hold"
			body = "Stop GPU work. Extra errors changed which 2 GiB we kept. This hold remains unverified."
		} else if a.Pending || d.Status.code != "unverified" {
			body = "Stop GPU work. The memory stays reserved while VRAM Live waits to recheck it when idle."
		} else {
			body = "Stop GPU work. " + body
		}
	case "scan":
		if a.Round > 0 {
			switch {
			case !d.normalScan():
				st.eyebrow = "OPTIONAL CHECK"
				st.heading = "Checking this hold"
			case a.Round == 1:
				st.eyebrow = "1 OF 2    /    DISCOVERY"
				st.heading = "Looking for errors"
			default:
				st.eyebrow = "2 OF 2    /    VERIFICATION"
				st.heading = "Testing fresh memory"
			}
			body = "Keep games and other GPU tests closed until the scan finishes."
			number, unit = fmt.Sprint(a.Sweep), "of 68"
			if a.Sweep == 0 {
				body = "Preparing memory for this round. Keep games and other GPU tests closed."
			}
			if a.Stage == "Held alone" {
				body = "Checking the held buffers on their own. Keep GPU apps closed."
			}
		}
	case "wait":
		if a.FreeMiB > 0 {
			body = "Auto-start. " + d.Status.detail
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
	case "paused":
		body = "Resume starts both rounds from the beginning when the GPU is idle. Sleep keeps the app paused."
		number, unit = "II", "Offline"
	case "sleep":
		number, unit = "II", "Offline"
	case "weak":
		body = "Stop GPU work while VRAM Live checks whether the original errors still repeat."
	}
	return
}
