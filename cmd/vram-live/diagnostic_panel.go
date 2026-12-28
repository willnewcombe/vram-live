package main

import (
	"fmt"

	"github.com/willnewcombe/vram-live/internal/worker"
)

// Releasing a clean automatic sample does not select Scan only for
// the next launch. Keep this distinction visible after a sleep or stop.
func (d displayState) resultStyle(code string) stateStyle {
	if d.AutoDiscovery {
		switch code {
		case "clear":
			return stateStyle{"blue", "No errors observed · No memory held", "LEARN & HOLD    /    SCAN COMPLETE", "No errors observed"}
		case "paused", "failed", "sleep":
			return style(code)
		}
	}
	return diagnosticStyle(code)
}

// Diagnostics end with a sample result. They never create a reservation or
// make a recommendation about gaming, including when all sweeps were clean.
func diagnosticStyle(code string) stateStyle {
	switch code {
	case "clear":
		return stateStyle{"blue", "Scan only · no errors observed", "SCAN ONLY    /    COMPLETE", "No errors observed"}
	case "faults":
		return stateStyle{"red", "Scan only · errors detected", "SCAN ONLY    /    COMPLETE", "Errors detected"}
	case "failed":
		return stateStyle{"red", "Scan only · stopped", "SCAN ONLY    /    INCOMPLETE", "Scan stopped"}
	case "paused":
		return stateStyle{"gray", "Scan only · paused", "SCAN ONLY    /    PAUSED", "Scan paused"}
	case "sleep":
		return stateStyle{"gray", "Scan only · suspended", "SCAN ONLY    /    SUSPENDED", "Waiting for wake"}
	case "scan":
		return stateStyle{"blue", "Scan only · scanning", "SCAN ONLY    /    KEEP GAMES CLOSED", "Scanning memory"}
	case "hot":
		return stateStyle{"amber", "Scan only · stop GPU work", "SCAN ONLY    /    TEMPERATURE", "Near temperature limit"}
	default:
		return stateStyle{"blue", "Scan only · waiting", "SCAN ONLY    /    WAITING", "Waiting for an idle GPU"}
	}
}

func (d displayState) diagnosticHero(code string) (st stateStyle, body, number, unit string) {
	st = d.resultStyle(code)
	switch code {
	case "clear":
		body = "The sample matched. Intermittent faults and errors elsewhere are still possible."
		if d.AutoDiscovery {
			body = "No memory held. No fault appeared in this sample. Intermittent faults are still possible."
		}
	case "faults":
		body = "Stop GPU work. The data read back differed from what the scan wrote. Review the report."
	case "failed":
		body, number, unit = d.Status.detail, "!", "Stopped"
		if body == "" || d.Status.code != "failed" {
			body = "The scan did not finish. Check the results folder before trying again."
		}
	case "hot":
		body = "Stop GPU work. Pause the scan and let the card cool before testing again."
	case "paused":
		body, number, unit = "Resume scan starts a new test from the beginning. The app stays paused after sleep.", "II", "Paused"
	case "sleep":
		body = "Sleep interrupts the diagnostic. Start a new scan manually after wake."
	default:
		body = d.Status.detail
		if body == "" {
			body = "Close games and other GPU tests. The scan starts when the GPU is idle."
		}
	}
	if d.finishedScan() {
		number, unit = fmt.Sprint(worker.Passes), "sweeps"
	}
	return
}

func (d displayState) diagnosticAdvice() (string, string) {
	switch d.visualCode() {
	case "clear":
		return "No errors appeared in the tested sample.", "A clean sample cannot rule out faults elsewhere."
	case "faults":
		return "Stop GPU work. The scan detected a mismatch.", "Review the report and avoid critical work on this GPU."
	case "failed":
		return "The scan stopped before it could finish.", "Check the reason on Overview before you rescan."
	case "paused":
		return "Choose Resume scan on Overview to start again.", "Sleep keeps a paused scan paused."
	case "sleep":
		return "Sleep interrupted the test.", "After wake, start another scan manually."
	case "hot":
		return "Stop GPU work. Pause the scan on Overview.", "Let the card cool before starting another test."
	case "scan":
		return "Keep games closed until the scan finishes.", "Each sweep writes data and checks what comes back."
	default:
		return "Close games, GPU tests and full-screen videos.", "The scan starts when the GPU is idle."
	}
}

func (p *panel) diagnosticOverview(d displayState) {
	a := d.Stats
	if d.finishedScan() {
		colour := ink
		if d.visualCode() == "faults" {
			colour = coral
		}
		for i, metric := range []struct {
			name, value string
			colour      int
		}{
			{"Tested sample", fmt.Sprintf("%.2f GiB", float64(a.TestedMiB)/1024), ink},
			{"Buffers with errors", fmt.Sprint(a.Faulty), colour},
			{"Elapsed", fmt.Sprintf("%02d:%02d", a.ElapsedSeconds/60, a.ElapsedSeconds%60), ink},
		} {
			x := 20 + i*165
			p.box(x, 223, 154, 85, 12, card)
			p.text(x+13, 233, 128, 22, 13, 500, muted, left, metric.name)
			p.text(x+13, 257, 132, 36, 22, 600, metric.colour, left, metric.value)
		}
	} else {
		p.readings(d, 223)
	}

	p.box(20, 321, 484, 161, 14, card)
	p.text(39, 333, 204, 26, 16, 600, ink, left, "VRAM sample")
	if d.finishedScan() && a.TotalMiB > 0 && a.TestedMiB > 0 {
		p.text(247, 333, 238, 26, 13, 500, muted, right, fmt.Sprintf("%d of %d MiB", a.TestedMiB, a.TotalMiB))
		p.box(39, 373, 446, 10, 5, soft)
		p.box(39, 373, max(1, min(446, 446*a.TestedMiB/a.TotalMiB)), 10, 5, blue)
		p.text(39, 391, 446, 23, 13, 500, blue, left, fmt.Sprintf("%d tested buffers   ×   16 MiB", a.TestedMiB/16))
		p.text(39, 422, 446, 48, 14, 400, ink, wrap, "A buffer counts once even if it failed repeatedly. A buffer number cannot identify a physical memory chip.")
	} else {
		if a.TotalMiB > 0 {
			p.text(247, 333, 238, 26, 13, 500, muted, right, fmt.Sprintf("%d MiB total", a.TotalMiB))
		}
		p.text(39, 372, 446, 44, 14, 400, ink, wrap, "The scan checks a sample of available VRAM. It cannot test every physical location.")
		next := "When the test finishes, the app releases the sample. It cannot repair or disable faulty memory."
		if d.AutoDiscovery {
			next = "The next scan will try to reserve repeatable faults and test fresh memory. No memory is held now."
		}
		p.text(39, 429, 446, 40, 14, 400, muted, wrap, next)
	}

	detail := "Single scan    ·    68 sweeps"
	if d.AutoDiscovery {
		detail = "Learn & hold    ·    Up to two rounds of 68 sweeps"
	}
	if d.finishedScan() {
		detail = "Scan complete    ·    Monitoring off"
	}
	p.text(22, 491, 480, 27, 13, 500, muted, left, detail)
	p.diagnosticActions(d)
}
func (p *panel) diagnosticActions(d displayState) {
	if d.CanLearn {
		p.button(learnID, 20, 530, 154, "Learn & hold", true, false)
	} else if d.finishedScan() || d.Status.code == "failed" {
		p.button(5, 20, 530, 154, "Status guide", true, false)
	} else {
		action := "Pause"
		if d.paused() {
			action = "Resume scan"
		}
		p.button(1, 20, 530, 154, action, d.CanPause, false)
	}
	p.button(2, 185, 530, 154, "Rescan when idle", d.CanRescan, false)
	p.button(8, 350, 530, 154, "View report", d.Report, false)
	foot := "Diagnostic only   ·   A scan cannot guarantee stability."
	if d.AutoDiscovery {
		foot = "The next scan starts Learn & hold. Close games first."
	}
	if d.CanLearn {
		foot = "Learn & hold starts a new experimental scan. Close games first."
	}
	p.text(18, 575, 488, 30, 12, 400, muted, centre, foot)
}

func (p *panel) diagnosticControls(d displayState) {
	title, detail := "Scan only", "A diagnostic checks a sample of VRAM and then finishes. The app does not reserve memory between tests."
	scope := "One round of 68 sweeps"
	if d.AutoDiscovery {
		scope = "Up to two rounds of 68 sweeps"
		title, detail = "Learn & hold", "The next scan looks for repeatable errors. If a pattern qualifies, the app reserves the suspect buffers and tests fresh memory."
		if d.Status.code == "clear" {
			detail = "No errors appeared in this sample, so there was no pattern to reserve. Rescan starts a fresh discovery."
		}
	}
	p.text(21, 66, 455, 32, 19, 600, ink, left, title)
	p.box(20, 105, 484, 138, 12, card)
	p.text(38, 118, 448, 24, 15, 600, ink, left, scope)
	p.text(38, 150, 448, 45, 14, 400, muted, wrap, detail)
	p.text(38, 201, 448, 28, 14, 500, blue, left, "No automatic scans at sign-in or after sleep.")
	p.box(20, 304, 484, 124, 12, card)
	if d.CanLearn {
		p.text(21, 263, 455, 29, 19, 600, ink, left, "Experimental workaround")
		p.text(38, 318, 448, 45, 14, 400, ink, wrap, "Learn & hold starts a fresh scan. If errors repeat, it tries to keep games away from the suspect memory.")
		p.text(38, 371, 448, 45, 14, 400, muted, wrap, "Close games first. An active hold restarts learning after sleep. Crashes are still possible.")
		p.button(learnID, 20, 461, 236, "Learn & hold", true, false)
	} else {
		p.text(21, 263, 455, 29, 19, 600, ink, left, "Your results")
		p.text(38, 318, 448, 45, 14, 400, ink, wrap, "The app saves reports on this PC. Keep logs and ZIPs private. They can contain timestamps and file paths.")
		p.text(38, 371, 448, 45, 14, 400, muted, wrap, "Closing the dashboard leaves the app in the tray. Open Overview to start another scan or check progress.")
		p.button(8, 20, 461, 236, "View report", d.Report, false)
	}
	p.button(3, 268, 461, 236, "Open results folder", true, false)
	p.button(5, 20, 514, 236, "Status guide", true, false)
	p.button(99, 268, 514, 236, "Exit VRAM Live", true, false)
	p.text(18, 566, 488, 32, 13, 400, muted, centre, fmt.Sprintf("Scan limits    ·    GPU core %d °C    /    Memory %d °C", worker.CoreLimitC, worker.MemoryLimitC))
}
