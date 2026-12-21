package main

import "strings"

// The guide uses the same conservative, live status as Overview. Independent
// status and sensor updates can otherwise give a player conflicting advice.
func (d displayState) guideAdvice() (string, string) {
	if d.Hot && d.Status.code != "cooling" && d.Status.code != "failed" {
		return "Stop GPU work and let the card cool.", "Check Overview again before you start a game."
	}
	switch d.visualCode() {
	case "held":
		return "You can try gaming cautiously. Leave VRAM Live running.", "Both error patterns repeated in the last full check."
	case "partial":
		return "You can try gaming cautiously. Leave VRAM Live running.", "The main pattern matched. The second is still unconfirmed."
	case "unverified":
		if d.Stats.Shifted {
			return "Stop GPU work. The hold shifted to include extra faults.", "This hold stays amber even if the next check looks clean."
		}
		if d.Stats.Pending {
			return "Stop GPU work. Extra errors need another check.", "Close games and tests so the idle check can run."
		}
		return "Stop GPU work. The reserved memory had extra errors.", "Review the report. A quiet check cannot clear this warning."
	case "weak":
		return "Stop GPU work. The original pattern changed.", "Leave the GPU idle while VRAM Live checks again."
	case "failed":
		if d.Report {
			return "Stop GPU work. No memory is held.", "Check the reason on Overview and read the latest report."
		}
		return "Stop GPU work. No memory is held.", "Check the reason on Overview before you rescan."
	case "cooling":
		return "Stop GPU work. Heat ended the hold.", "Let the card cool and leave the PC idle for a fresh scan."
	case "paused":
		return "No memory is held. Close games and other GPU tests.", "Choose Resume scan on Overview when you are ready."
	case "sleep":
		return "Sleep ended the hold. Wait for a fresh result after wake.", "The scan starts again when the GPU is idle."
	case "scan":
		if !d.normalScan() {
			return "Keep games closed until the optional check ends.", "Pause & release cancels the check and ends the hold."
		}
		return "Keep games closed until both rounds finish.", "You can skip the separate 60-minute check."
	default:
		return "Close games, GPU tests and full-screen videos.", "The scan starts automatically when the GPU is idle."
	}
}

func (p *panel) guide(d displayState) {
	st, _, _, _ := d.hero()
	accent, tint := statePalette(st.colour)
	colour := strings.ToUpper(st.colour)
	if colour == "GRAY" {
		colour = "GREY"
	}
	p.box(20, 69, 484, 134, 15, tint)
	p.dot(39, 89, 8, accent)
	p.text(55, 81, 430, 22, 12, 700, accent, left, "RIGHT NOW    /    "+colour)
	p.text(38, 104, 448, 34, 23, 600, ink, left, st.heading)
	next, why := d.guideAdvice()
	p.text(39, 143, 446, 22, 14, 600, ink, left, next)
	p.text(39, 166, 446, 22, 14, 400, 0xcbd7e7, left, why)

	p.text(21, 212, 480, 32, 18, 600, ink, left, "Can I play?")
	p.box(20, 250, 484, 205, 13, card)
	for i, row := range []struct {
		name, advice string
		colour       int
	}{
		{"Blue", "Wait for the scan. Keep games closed.", blue},
		{"Teal", "Try cautiously. Stop if you see glitches.", mint},
		{"Amber", "Stop GPU work. Check heat or changed errors.", amber},
		{"Red", "Stop GPU work. There is no valid hold.", coral},
		{"Grey", "No hold. Resume or wait for a scan after wake.", muted},
	} {
		y := 250 + i*41
		if i > 0 {
			p.box(38, y, 448, 1, 0, stroke)
		}
		p.dot(39, y+16, 9, row.colour)
		p.text(57, y, 69, 41, 14, 600, row.colour, left, row.name)
		p.text(131, y, 356, 41, 14, 400, ink, left, row.advice)
	}
	p.text(22, 465, 480, 22, 14, 600, ink, left, "What is a hold?")
	p.text(22, 489, 480, 42, 14, 400, 0xcbd7e7, wrap,
		"The app keeps 2 GiB of VRAM reserved. Windows can move the data, so games can still hit faulty memory and crash.")
	p.button(guideBack, 20, 546, 236, "Back to overview", true, false)
	p.button(8, 268, 546, 236, "View report", d.Report, false)
}
