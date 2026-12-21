package main

import (
	"fmt"
	"strings"

	"github.com/willnewcombe/vram-live/internal/worker"
)

func (d displayState) showProgress() bool {
	switch d.Status.code {
	case "scan", "queued", "wait":
		return d.visualCode() == d.Status.code
	}
	return false
}

func (d displayState) progressHero(st stateStyle) (stateStyle, string, string, string) {
	a, v := d.Stats, d.Progress
	switch d.Status.code {
	case "queued":
		if v.wake && v.seconds > 0 {
			st.heading, st.eyebrow = "Waking up", "AFTER SLEEP    /    NO ACTIVE HOLD"
			return st, "Sleep ended the previous scan or hold. We’ll check the GPU, then start a fresh scan.", fmt.Sprintf("%d s", v.seconds), "to GPU check"
		}
		if v.seconds > 0 {
			return st, d.Status.detail, fmt.Sprintf("%d s", v.seconds), "to retry"
		}
		return st, d.Status.detail, "", ""
	case "wait":
		return st, d.waitMessage(), "", ""
	}
	body := "We’ll check a sample of VRAM and then release it. This test ends with a report."
	unit := "overall"
	switch {
	case !d.normalScan():
		st.eyebrow, st.heading = "OPTIONAL    /    60 MINUTES", "Checking this hold"
		body = "Keep games closed. The current round will finish even if it runs past 60 minutes."
		unit = "of target"
	case d.scanOnly():
		// Keep the diagnostic heading and advice.
	case finalChecks(a):
		st.eyebrow, st.heading = "STEP 3 OF 3    /    KEEP GAMES CLOSED", "Checking the hold"
		body = "We’re checking the reserved memory on its own. Wait for a teal result before you try a game."
	case a.Round == 2:
		st.eyebrow, st.heading = "STEP 2 OF 3    /    KEEP GAMES CLOSED", "Testing fresh memory"
		body = "We’ve set aside the suspect memory. Now we’re checking a fresh sample for errors."
	case a.HeldMiB > 0:
		st.eyebrow, st.heading = "STEP 1 OF 3    /    KEEP GAMES CLOSED", "Reserving memory"
		body = "We found a pattern. Next we’ll test more memory while keeping the suspect areas set aside."
	case a.Round == 0:
		st.eyebrow, st.heading = "GETTING READY    /    KEEP GAMES CLOSED", "Preparing the scan"
		body = "We’re checking the GPU test before using it to look for memory errors."
	default:
		st.eyebrow, st.heading = "STEP 1 OF 3    /    KEEP GAMES CLOSED", "Finding faulty memory"
		if a.Learning {
			st.heading = "Learning your pattern"
		}
		body = "We’re looking for repeat errors. The first four sweeps take longer than the rest."
	}
	return st, body, fmt.Sprintf("%d%%", v.percent), unit
}

func (p *panel) progressCard(d displayState) {
	v, a := d.Progress, d.Stats
	p.box(20, 223, 484, 161, 14, card)
	if d.Status.code != "scan" {
		title, detail := "Before the scan", "Keep games and GPU tests closed."
		status := "Waiting to start"
		switch {
		case d.Status.code == "queued" && v.wake:
			status = "After sleep"
			detail = "The timer is for the GPU check. Scan time is separate."
		case d.Status.code == "wait":
			title = "GPU activity"
			status = fmt.Sprintf("%d of 4 quiet readings", a.IdleChecks)
			if strings.Contains(d.Status.detail, "GiB free") {
				detail = d.Status.detail
			}
			if a.IdleChecks > 0 {
				detail = "Checking every two seconds. Activity restarts this count."
			}
		}
		p.text(39, 236, 215, 28, 17, 600, ink, left, title)
		p.text(253, 236, 232, 28, 15, 600, blue, right, status)
		for j := 0; j < 4; j++ {
			c := stroke
			if j < a.IdleChecks {
				c = blue
			}
			p.box(39+j*113, 274, 107, 7, 3, c)
		}
		p.text(39, 290, 446, 39, 14, 400, muted, wrap, detail)
	} else {
		title := "Overall progress"
		if !d.normalScan() {
			title = "Optional check"
		}
		p.text(39, 236, 202, 28, 17, 600, ink, left, title)
		p.text(242, 236, 243, 28, 17, 600, blue, right, v.eta)
		p.box(39, 274, 446, 9, 4, stroke)
		if v.percent > 0 {
			p.box(39, 274, max(4, 446*v.percent/100), 9, 4, blue)
		}
		switch {
		case !d.normalScan():
			p.text(39, 292, 446, 24, 14, 400, muted, left, "This extra check repeats the test on the current hold.")
		case d.scanOnly():
			p.text(39, 292, 446, 24, 14, 400, muted, left, "One round of 68 sweeps, then a local report.")
		default:
			step := 0
			if a.Round == 2 {
				step = 1
			}
			if finalChecks(a) {
				step = 2
			}
			for i, s := range []string{"Find errors", "Test fresh VRAM", "Check hold"} {
				x := []int{39, 176, 362}[i]
				bg, fg, weight := soft, muted, 400
				if i == step {
					bg, fg, weight = blue, ink, 600
				}
				if i < step {
					bg, fg = 0x34567e, ink
				}
				p.dot(x, 296, 20, bg)
				digit := ink
				if i == step {
					digit = canvas
				}
				p.text(x, 295, 20, 21, 12, 600, digit, centre, fmt.Sprint(i+1))
				p.text(x+26, 293, []int{106, 150, 98}[i], 25, 14, weight, fg, left, s)
			}
		}
	}
	if d.CanNotify {
		name, advice := "Notify when ready", "You can hide this window with X."
		if d.Notify {
			name, advice = "Cancel notification", "One quiet alert when the hold is teal."
		}
		p.text(39, 330, 275, 41, 13, 400, muted, left, advice)
		p.button(10, 318, 330, 168, name, true, false)
	} else {
		p.box(39, 329, 446, 1, 0, stroke)
		p.text(39, 335, 446, 36, 13, 400, muted, left, "X hides this window. Click the tray icon to see progress.")
	}
	p.readings(d, 397)
}

func (p *panel) progressFooter(d displayState) {
	a := d.Stats
	if d.Status.code != "scan" {
		text := "The scan starts automatically when the GPU is idle."
		if d.Progress.lastSeconds > 0 {
			text = fmt.Sprintf("Last scan took %02d:%02d   ·   Waiting time varies", d.Progress.lastSeconds/60, d.Progress.lastSeconds%60)
		} else if d.Status.code == "queued" && !d.Progress.wake {
			text = "Waiting to start a fresh scan."
		}
		p.text(22, 491, 480, 27, 13, 500, muted, left, text)
		return
	}
	total := worker.Passes * 2
	if d.scanOnly() {
		total = worker.Passes
	}
	seconds := a.ElapsedSeconds
	line := fmt.Sprintf("%d of %d sweeps complete", a.CompletedSweeps(), total)
	switch {
	case !d.normalScan():
		seconds = a.ExtendedSeconds
		line = "Waiting for a quiet GPU"
		if a.Round > 2 {
			line = fmt.Sprintf("Extra round %d   /   Sweep %d of %d", a.Round-2, a.Sweep, worker.Passes)
		}
	case finalChecks(a):
		line = fmt.Sprintf("%d sweeps complete    ·    Final checks", total)
	case a.Round > 0 && a.Sweep == 0:
		line = "Preparing memory for this round"
	case a.Round == 0:
		line = "Checking the GPU test"
	case a.Sweep <= 4 && a.PartPermille < 400:
		line = "Writing a test pattern to VRAM"
	case a.Sweep <= 4:
		line = "Reading back and checking the data"
	case !d.scanOnly() && a.DeviceDone[min(a.Round, 2)-1] == gpuSweeps:
		line = "Preparing the next check"
	case !d.scanOnly():
		line = "Comparing patterns on the GPU"
	}
	p.text(22, 491, 318, 27, 13, 500, ink, left, line)
	p.text(342, 491, 160, 27, 13, 500, muted, right, fmt.Sprintf("%02d:%02d elapsed", seconds/60, seconds%60))
}

func (p *panel) wakeSwitch(d displayState, y int, hint string) {
	p.text(38, y, 354, 23, 15, 600, ink, left, "Show dashboard after wake")
	bg, fg, label := soft, muted, "Off"
	if d.WakeUnavailable {
		hint = "Setting unavailable. Wake scans stay in the tray."
	} else {
		p.target(toggleWakeID, 414, y+3, 73, 37)
		if d.ShowOnWake {
			bg, fg, label = mint, 0x0d2733, "On"
		} else if p.hover == toggleWakeID {
			bg = 0x304864
		}
	}
	p.text(38, y+22, 368, 21, 13, 400, muted, left, hint)
	p.box(414, y+3, 73, 37, 10, bg)
	p.text(414, y+3, 73, 37, 14, 600, fg, centre, label)
}
