package main

import (
	"fmt"
	"strings"
)

// UI state is built on the tray thread only. Released sessions keep their
// report link, but old readings never become live readings on the next scan.
type displayState struct {
	Status                                        update
	Stats                                         liveStats
	History                                       [45]int
	Samples                                       int
	SignIn, CanCheck, CanRescan, CanPause, Report bool
}

type stateStyle struct{ colour, caption, eyebrow, heading string }

func style(code string) stateStyle {
	switch code {
	case "held":
		return stateStyle{"teal", "Held · both patterns observed", "EXPERIMENTAL HOLD", "Both patterns matched"}
	case "partial":
		return stateStyle{"amber", "Held · second pattern uncertain", "PARTIAL MATCH", "Second pattern uncertain"}
	case "unverified":
		return stateStyle{"amber", "Held · new errors inside", "UNVERIFIED HOLD", "New errors inside hold"}
	case "failed":
		return stateStyle{"red", "No valid hold", "CHECK STOPPED", "No valid hold"}
	case "weak":
		return stateStyle{"amber", "Evidence changed", "CHECK IN PROGRESS", "Main pattern changed"}
	case "scan":
		return stateStyle{"blue", "Scanning · keep games closed", "MEMORY TEST", "Scanning memory"}
	case "paused":
		return stateStyle{"gray", "Paused", "MONITORING OFF", "Paused"}
	case "sleep":
		return stateStyle{"gray", "Suspended", "SUSPENDED", "Waiting for wake"}
	default:
		return stateStyle{"blue", "Waiting for an idle GPU", "AUTOMATIC SCAN", "Waiting for an idle GPU"}
	}
}
func (c *controller) canCheck() bool {
	switch c.status.code {
	case "held", "partial", "unverified":
		return c.task != nil && !c.task.stopping && !c.paused && !c.asleep
	}
	return false
}
func (c *controller) display(signIn, report bool) displayState {
	d := displayState{Status: c.status, SignIn: signIn, Report: report, CanCheck: c.canCheck(),
		CanRescan: !c.asleep && !c.paused && c.status.code != "scan" && c.status.code != "wait" && c.status.code != "queued",
		CanPause:  !c.asleep}
	if c.task != nil && !c.task.stopping && !c.asleep && !c.paused {
		d.Stats, d.History, d.Samples = c.stats, c.history, c.samples
	}
	return d
}
func (d displayState) paused() bool { return d.Status.code == "paused" }
func (d displayState) hero() (st stateStyle, body, number, unit string) {
	st, body = style(d.Status.code), d.Status.detail
	a := d.Stats
	if a.HeldMiB > 0 {
		number, unit = fmt.Sprintf("%.1f", float64(a.HeldMiB)/1024), "GiB held"
	}
	switch d.Status.code {
	case "held":
		body = "Both patterns repeated in a full check. Physical memory can still move."
	case "partial":
		body = "Main pattern matched. The second region is reserved but still unconfirmed."
		if a.Secondary > 0 {
			body = "The second pattern appeared in a probe. A full comparison has yet to confirm it."
		}
	case "unverified":
		if a.Pending {
			body = "Memory stays reserved. Close GPU apps to let the idle check run."
		}
	case "scan":
		if a.Round > 0 && a.Sweep > 0 {
			switch {
			case strings.HasPrefix(body, "Extended") || a.Round > 2:
				st.eyebrow = "OPTIONAL CHECK"
				st.heading = "Checking this hold"
			case a.Round == 1:
				st.eyebrow = "1 OF 2    /    DISCOVERY"
				st.heading = "Looking for errors"
			default:
				st.eyebrow = "2 OF 2    /    VERIFICATION"
				st.heading = "Testing fresh memory"
			}
			body = fmt.Sprintf("Sweep %d of %d. Keep games and other GPU tests closed.", a.Sweep, passes)
			if a.Stage == "Held alone" {
				body = "Checking the held buffers on their own. Keep GPU apps closed."
			}
			number, unit = fmt.Sprint(a.Sweep), "of 68"
		}
	case "wait":
		if a.FreeMiB > 0 {
			body = "Auto-start. " + d.Status.detail
		}
	case "paused":
		body = "Resume to start a fresh scan. Sleep and wake will keep the app paused."
	case "weak":
		body = "Stop GPU work while VRAM Live checks the main pattern again."
	}
	return
}
