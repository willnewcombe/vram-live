package main

import "strings"

// The guide uses the same conservative, live status as Overview. Independent
// status and sensor updates can otherwise give a player conflicting advice.
func (d displayState) guideAdvice() (string, string) {
	if d.scanOnly() {
		return d.diagnosticAdvice()
	}
	switch d.visualCode() {
	case "heat-pause":
		return "Stop GPU work. Memory is reserved but unverified.", "Testing will restart on its own once the card cools."
	case "heat-recheck":
		if expandedHold(d.Stats) {
			return "Stop GPU work. Keep VRAM Live open.", "A cool recheck cannot clear an expanded hold’s warning."
		}
		return "Stop GPU work. Keep VRAM Live open.", "Wait for the check to finish. Only teal means try cautiously."
	}
	if d.Hot && d.Status.code != "cooling" && d.Status.code != "failed" {
		return "Stop GPU work and let the card cool.", "Check Overview again before you start a game."
	}
	switch d.visualCode() {
	case "learned":
		return "Try gaming cautiously. Leave VRAM Live running.", "Stop on glitches or warnings. Windows can move memory."
	case "held":
		return "You can try gaming cautiously. Leave VRAM Live running.", "Both error patterns repeated in the last full check."
	case "partial":
		return "You can try gaming cautiously. Leave VRAM Live running.", "The main pattern matched. The second is still unconfirmed."
	case "unverified":
		if expandedHold(d.Stats) {
			return "Stop GPU work. The faulty areas needed a wider hold.", "This hold stays amber even if the next check looks clean."
		}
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
		if expandedHold(d.Stats) {
			return "Keep games closed. The errors needed more than 2 GiB.", "This expanded hold cannot turn teal. Review the report."
		}
		if d.Stats.Learning {
			if d.Stats.Model != "RTX 3090 Ti" && d.Stats.Round < 2 {
				return "Keep games closed until the scan finishes.", "Repeatable faults start a second round to verify the hold."
			}
			return "Keep games closed until both rounds finish.", "Wait for the app to verify the pattern on this card."
		}
		if !d.normalScan() {
			return "Keep games closed until the optional check ends.", "Pause & release cancels the check and ends the hold."
		}
		return "Keep games closed until both rounds finish.", "You can skip the separate 60-minute check."
	default:
		return "Close games, GPU tests and full-screen videos.", "The scan starts automatically when the GPU is idle."
	}
}

type guideRow struct {
	name, advice string
	colour       int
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

	title, question := "Can I play?", "What is a hold?"
	answer := "A hold reserves 2 GiB, or up to 2.5 GiB for wider patterns. Windows can still move data into faulty memory."
	rows := []guideRow{
		{"Blue", "Wait for the scan. Keep games closed.", blue},
		{"Teal", "Try cautiously. Stop if you see glitches.", mint},
		{"Amber", "Stop GPU work. Check heat or changed errors.", amber},
		{"Red", "Stop GPU work. There is no valid hold.", coral},
		{"Grey", "No hold. Resume or wait for a scan after wake.", muted},
	}
	if d.Stats.Learning {
		question = "What did the app learn?"
		answer = "It checks for repeated errors and tries to reserve those buffers. Windows can still move them. No addresses are saved for reuse."
	} else if d.scanOnly() {
		title, question = "Reading a diagnostic scan", "Does this fix the card?"
		answer = "No. The scan compares data written to VRAM with what it reads back. It releases the memory when it finishes."
		rows = []guideRow{
			{"Waiting", "Close games and other GPU tests.", blue},
			{"Scanning", "Stay nearby during all 68 sweeps.", blue},
			{"No errors", "Other memory or later tests can still fail.", blue},
			{"Errors", "Stop GPU work and review the report.", coral},
			{"Stopped", "Check Overview. The test did not finish.", coral},
		}
	}
	p.text(21, 212, 480, 32, 18, 600, ink, left, title)
	p.box(20, 250, 484, 205, 13, card)
	for i, row := range rows {
		y := 250 + i*41
		if i > 0 {
			p.box(38, y, 448, 1, 0, stroke)
		}
		p.dot(39, y+16, 9, row.colour)
		p.text(57, y, 74, 41, 14, 600, row.colour, left, row.name)
		p.text(135, y, 352, 41, 14, 400, ink, left, row.advice)
	}
	p.text(22, 465, 480, 22, 14, 600, ink, left, question)
	p.text(22, 489, 480, 42, 14, 400, 0xcbd7e7, wrap, answer)
	p.button(guideBack, 20, 546, 236, "Back to overview", true, false)
	p.button(8, 268, 546, 236, "View report", d.Report, false)
}
