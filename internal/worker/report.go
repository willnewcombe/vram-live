package worker

import (
	"bytes"
	_ "embed"
	"fmt"
	"html"
	"math/bits"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed report.css
var reportCSS string

const reportHeader = `<!doctype html>
<html lang="en-GB"><head><meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>VRAM Live 3.13 | Session report</title><style>`

const reportBrand = `</style></head><body><main>
<header><div class="brand">
<svg viewBox="0 0 32 32" aria-hidden="true">
<defs><linearGradient id="chip" x2=".35" y2="1"><stop stop-color="#c7fff9"/><stop offset=".56" stop-color="#38f1ce"/><stop offset="1" stop-color="#2894ff"/></linearGradient></defs>
<rect x="1" y="1" width="30" height="30" rx="6" fill="#112a49" stroke="#427198"/>
<path d="M10 4v24m4-24v24m4-24v24m4-24v24M4 10h24M4 14h24M4 18h24M4 22h24" stroke="url(#chip)" stroke-width="2"/>
<rect x="7" y="7" width="18" height="18" rx="3" fill="url(#chip)"/>
<path d="M10 11h4l2.1 6 2.5-6h3.8L18 21.5h-4Z" fill="#0b2140"/>
</svg>VRAM Live <small>3.13</small></div>`

const reportFooter = `</div>
<footer><p><b>What this test can tell you</b> &nbsp; The map follows allocation order. Windows and the driver can move buffers. Matching patterns cannot establish physical isolation, game stability or freedom from silent corruption. Closing the worker releases the allocations. External tests such as OCCT are separate.</p>
<p><b>Session files</b> &nbsp; <code>blocks.csv</code> and <code>errors.csv</code> describe scan results. <code>under-load.csv</code>, <code>probes.csv</code>, <code>monitor.csv</code> and <code>pairs.csv</code> record held checks. <code>fresh.csv</code> covers extra samples. <code>samples.csv</code> records temperatures and scan progress.</p></footer></main></body></html>`

const reportGuide = `<details class="guide"><summary>What do the tray colours mean?</summary>
<p><strong class="core">Blue · Waiting or testing</strong> &nbsp; Keep games and other GPU tests closed.</p>
<p><strong class="mem">Teal · Active hold</strong> &nbsp; Both teal states reserve 2 GiB. A partial match means the second pattern is still unconfirmed. Neither state guarantees stability.</p>
<p><strong class="unexpected">Amber · Warning</strong> &nbsp; Stop games and GPU tests. Check for heat, a changed pattern or extra errors inside the reserved memory.</p>
<p><strong class="mismatch">Red · No valid hold</strong> &nbsp; Stop games and GPU tests. Read the stop reason and check the tray for cooldown or a new scan.</p>
<p><strong>Grey · Paused or suspended</strong> &nbsp; No monitoring. If you paused manually, choose Resume scan when ready.</p></details>`

// Replace closed, complete files in the same directory. An interrupted write
// leaves the previous report readable. No network, browser scripts or GPU calls.
func writeSnapshot(path string, data []byte) error {
	tmp := path + ".partial"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

type roundSummary struct {
	blocks                []*block
	number, complete, bad int
	words                 int64
}

func (s *test) report(status string) {
	var h, csv bytes.Buffer
	var rounds []roundSummary
	csv.WriteString(blockColumns + "\n")
	for _, ds := range s.history {
		if len(ds) == 0 {
			continue
		}
		r := roundSummary{blocks: ds, number: ds[0].round}
		for _, d := range ds {
			if d.hits != 0 {
				r.bad++
			}
			if d.checks == Passes {
				r.complete++
			}
			r.words += d.errors
			role := "test"
			if d.kept && s.telemetry.Learning {
				role = learnedRole(d)
			} else if d.kept {
				role = s.selection.role(d.index)
			}
			printTo(&csv, "%d,%d,%d,%d,%d,%08x,%04x,%v,%s\n", d.round, d.index, d.checks, d.hits, d.errors, d.mask, d.bins, d.kept, role)
		}
		rounds = append(rounds, r)
	}

	h.WriteString(reportHeader)
	h.WriteString(reportCSS)
	h.WriteString(reportBrand)
	model := s.telemetry.Model
	if !s.telemetry.ScanOnly && !s.telemetry.Learning {
		model = "RTX 3090 Ti"
	}
	printTo(&h, `<div class="stamp"><b>Session snapshot &nbsp; · &nbsp; %s</b>%s &nbsp; / &nbsp; Started %s<br>Trigger · %s</div></header>`,
		time.Now().Format("02 Jan 2006, 15:04:05 Z07:00"), html.EscapeString(model), s.start.Format("02 Jan 2006, 15:04:05 Z07:00"), html.EscapeString(s.origin.label()))
	s.writeJournalLink(&h, status, rounds)
	if s.telemetry.ScanOnly {
		s.writeDiagnostic(&h, status, rounds)
	} else if s.telemetry.Learning {
		s.writeLearningReport(&h, status, rounds)
	} else {
		s.writeHoldReport(&h, status, rounds)
	}
	must(writeSnapshot(filepath.Join(s.dir, "blocks.csv"), csv.Bytes()))
	must(writeSnapshot(filepath.Join(s.dir, "Report.html"), h.Bytes()))
}

func freshFailed(samples []freshRecord, rounds []roundSummary) bool {
	for _, f := range samples {
		if f.failed() {
			return true
		}
	}
	for _, r := range rounds {
		if r.number > 1 && (r.bad > 0 || r.words > 0) {
			return true
		}
	}
	return false
}

func (s *test) writeHoldReport(h *bytes.Buffer, status string, rounds []roundSummary) {
	probes, samples := recentProbes(s.dir), recentFresh(s.dir)
	weak := false
	if len(probes) > 0 {
		q := probes[len(probes)-1]
		main := evidence{bad: q.total, seen: q.seen, bins: q.bins, matched: q.matched}
		weak = !main.credible()
	}
	s.writeOverview(h, status, freshFailed(samples, rounds), weak)
	if len(rounds) > 0 {
		s.writeDiscovery(h, rounds[0])
	}
	s.timeline.writeHistory(h)
	h.WriteString(`<div class="grid">`)
	writeTrends(h, probes)
	s.writeHeldMap(h)
	s.telemetry.writeBands(h)
	s.writeAssessment(h)
	s.timeline.writeFresh(h, samples, rounds)
	s.writeTimings(h)
	s.writeQuickPositions(h)
	s.writeComparisons(h, rounds)
	for _, r := range rounds {
		r.writeMap(h)
	}
	h.WriteString(reportFooter)
}

func showTemp(t int) string {
	if t <= 0 || t > 150 {
		return "Unavailable"
	}
	return fmt.Sprintf("%d °C", t)
}

// The last successful result is historical while a hold is cooling or
// being rechecked. Never carry the pause message into a released session.
func (s *test) heatSnapshot() (title, advice string) {
	if !s.live || !s.telemetry.HeatPaused {
		return "", ""
	}
	if s.stage == "Heat recheck" {
		return "Heat recheck", "Stop GPU work. The buffers are still reserved and unverified. VRAM Live is checking them again. Wait for the result in the tray."
	}
	return "Heat pause", fmt.Sprintf("Stop GPU work. The buffers are still reserved and unverified. Testing is paused while temperature monitoring continues. VRAM Live rechecks the buffers automatically after %d continuous seconds with the core at or below %d °C and memory below %d °C if available.", HoldCoolInterval/time.Second, HoldResumeC, MemoryWarningC)
}

func (s *test) writeHeatSummary(h *bytes.Buffer) {
	if s.telemetry.HeatPauses > 0 {
		printTo(h, `<p class="meta"><strong>Heat pauses</strong> &nbsp; %d &nbsp; · &nbsp; <strong>Completed checks after cooling</strong> &nbsp; %d</p>`, s.telemetry.HeatPauses, s.telemetry.HeatRechecks)
		printTo(h, `<p class="meta">During monitoring, a core reading of %d °C pauses tests. At %d °C core or %d °C memory, VRAM Live releases the buffers. Memory readings depend on sensor availability.</p>`, CoreLimitC, HoldLimitC, MemoryLimitC)
	}
}

func (s *test) writeOverview(h *bytes.Buffer, status string, failedFresh, weak bool) {
	ended := !s.live && len(s.owners) == 0
	// Status retains the worker's exact reason, including invalid sensor
	// readings which could otherwise look like a temperature cutoff.
	thermal := ended && (strings.HasPrefix(status, "GPU core reached ") || strings.HasPrefix(status, "VRAM reached "))
	heatTitle, heatAdvice := s.heatSnapshot()
	hot := NearLimit(s.telemetry.CoreC, s.telemetry.MemoryC)
	expanded := len(s.held) > HeldBlocks
	degraded := expanded || s.unverified || s.decision.mode == unverified || s.telemetry.Unexpected > 0 || s.telemetry.Pending
	colour, state, headline := "scan", "Verifying", "Verification in progress"
	switch {
	case thermal:
		colour, state, headline = "fail", "Stopped · no valid hold", "Temperature limit reached"
	case failedFresh:
		colour, state, headline = "fail", "Failed · no valid hold", "Fresh memory returned errors"
	case s.selectionFailed:
		colour, state, headline = "fail", "Stopped · no valid hold", "Could not select a hold"
	case s.caution:
		colour, state, headline = "fail", "Stopped · no valid hold", "Validation failed"
	case ended:
		colour, state, headline = "end", "No active hold", "Session ended"
	case heatTitle != "":
		colour, state, headline = "warn", "Unverified · stop GPU work", heatTitle
		status = ""
	case weak:
		colour, state, headline = "warn", "Degraded · stop GPU work", "Main pattern changed"
	case expanded:
		colour, state, headline = "warn", "Unverified · stop GPU work", "Expanded hold"
	case degraded:
		colour, state, headline = "warn", "Degraded · stop GPU work", "Unexpected faults inside the hold"
	case hot:
		colour, state, headline = "warn", "Temperature warning", "Near temperature limit"
	case !s.extraStart.IsZero():
		headline = "Extended check in progress"
	case s.live && s.decision.mode == active:
		colour, state, headline = "good", "Active · experimental hold", active
	case s.live && s.decision.mode == diagnostic:
		colour, state, headline = "good", "Active · partial match", "Second pattern unconfirmed"
	}
	printTo(h, `<section class="mast %s"><div class="label">%s</div><h1>%s</h1>`, colour, state, headline)
	// Routine updates repeat the state and the same tray reminder. Keep
	// diagnostic and shutdown messages, including the precise stop reason.
	if s.live && s.decision.mode != "" {
		status = strings.TrimPrefix(status, s.decision.mode+". ")
		if status == "Experimental. See tray for current status." || status == "Check the tray for current status." || status == "Independent testing required." {
			status = ""
		}
	}
	if status != "" && status != headline {
		printTo(h, "<p>%s</p>", html.EscapeString(status))
	}
	switch {
	case thermal:
		if !s.timeline.lastReading.IsZero() {
			printTo(h, `<p><strong>Stopped at %s</strong></p>`, s.timeline.lastReading.Format("02 Jan 2006, 15:04:05 Z07:00"))
		}
		h.WriteString(`<p class="flag">Stop GPU work and let the card cool. Check the tray for cooldown or a new scan.</p>`)
		if failedFresh {
			h.WriteString(`<p>Fresh memory also returned errors.</p>`)
		}
	case failedFresh:
		h.WriteString(`<p class="flag">Stop GPU work. A new buffer outside the hold returned errors, so this hold is invalid.</p>`)
	case s.selectionFailed:
		h.WriteString(`<p class="flag">Stop GPU work. The scan found no suitable group of buffers to reserve. Verification could not start.</p>`)
		h.WriteString(`<p>If you want to try a different pattern, choose <strong>Controls → Learn &amp; hold</strong> after reviewing the results. This starts a separate experimental scan. Keep games closed.</p>`)
	case s.caution:
		h.WriteString(`<p class="flag">Stop external GPU tests. Discard this validation.</p>`)
	case ended:
		// Keep past warnings out of the current action summary.
	case heatTitle != "":
		printTo(h, `<p class="flag">%s</p>`, heatAdvice)
		if degraded {
			h.WriteString(`<p>Earlier unexpected errors keep this session unverified even after a clean recheck.</p>`)
		}
	case weak:
		h.WriteString(`<p class="flag">Stop GPU work. The latest main pattern no longer matches reliably.</p>`)
	case degraded && s.live && s.telemetry.Pending:
		h.WriteString(`<p class="flag">Stop GPU work. The memory stays reserved for an idle recheck. This session will remain unverified.</p>`)
	case degraded:
		h.WriteString(`<p class="flag">Stop GPU work. This run remains unverified even after a clean recheck.</p>`)
	case hot:
		h.WriteString(`<p class="flag">Stop GPU work and let the card cool.</p>`)
	case !s.extraStart.IsZero() || !s.live:
		h.WriteString(`<p class="flag">Keep games and other GPU tests closed during verification.</p>`)
	case s.decision.mode == diagnostic:
		h.WriteString(`<p>The main pattern matched. VRAM Live reserved the predicted second region. Game stability remains uncertain.</p>`)
	}
	if colour == "good" && len(s.held) == HeldBlocks && s.verifications > 0 {
		h.WriteString(`<p class="flag">If the tray still shows an active teal hold, you can try gaming cautiously. Keep VRAM Live open. Stop if you see glitches, a driver reset or an amber or red warning.</p>`)
	}
	h.WriteString(`<dl class="metrics">`)
	capacity := fmt.Sprintf("%d MiB", len(s.held)*size/mib)
	if len(s.held)*size == 2048*mib {
		capacity = "2 GiB"
	}
	memoryLabel := "Selected memory"
	if ended && len(s.held) > 0 {
		memoryLabel = "Released memory"
	}
	printTo(h, `<div><dt>%s</dt><dd>%s</dd></div>`, memoryLabel, capacity)
	for _, v := range []struct {
		label, class string
		value        int
	}{
		{"GPU core", "core", s.telemetry.CoreC}, {"Memory", "mem", s.telemetry.MemoryC},
	} {
		if v.value <= 0 || v.value > 150 {
			v.class = "missing"
		}
		printTo(h, `<div><dt>%s</dt><dd class="%s">%s</dd></div>`, v.label, v.class, showTemp(v.value))
	}
	printTo(h, `<div><dt>Periodic probes</dt><dd>%d</dd></div></dl>`, s.liveProbes)
	s.writeHeatSummary(h)
	s.writeCheckTimes(h)
	if ended {
		h.WriteString(`<p class="meta"><strong>Historical snapshot.</strong> This session ended and released all its allocations. The readings and maps below describe that session only.</p>`)
	} else {
		h.WriteString(`<p class="meta">This snapshot does not update automatically. Check the tray for current status. Temperatures are the last readings recorded by the worker.</p>`)
	}
	h.WriteString(reportGuide)
	h.WriteString(`</section>`)
}

func (s *test) writeHeldMap(h *bytes.Buffer) {
	h.WriteString(`<section><div class="title"><h2>Selected allocations</h2>`)
	if !s.selection.matchesSize(len(s.held)) {
		h.WriteString(`</div><p class="empty">No complete set of buffers was selected.</p></section>`)
		return
	}
	p := s.selection
	printTo(h, `<span class="tag">%d × 16 MiB</span></div>`, len(s.held))
	h.WriteString(`<div class="legend"><span><i class="main"></i>Main</span><span><i class="secondary"></i>Secondary</span><span><i class="extra"></i>Unexpected</span><span><i class="quiet"></i>Margin</span></div><div class="cells" role="group" aria-label="Selected buffers in discovery order">`)
	var marked []string
	var rows bytes.Buffer
	for j, d := range s.held {
		mask := d.bins | s.reportedBins[j]
		extra := p.unexpectedBins(d, mask)
		role := p.role(d.index)
		class := role
		if mask != 0 {
			class += " hit"
		}
		if extra != 0 {
			class += " extra"
			marked = append(marked, fmt.Sprint(d.index))
		}
		summary := fmt.Sprintf("Buffer %d, %s. Discovery %04x, observed %04x, unexpected %04x (1 MiB masks)", d.index, role, d.bins, mask, extra)
		printTo(h, `<span class="%s" title="%s">%d</span>`, class, summary, d.index)
		if mask != 0 {
			printTo(&rows, `<tr><td>%d</td><td>%s</td><td>%04x</td><td>%04x</td><td>%d</td><td>%d</td></tr>`, d.index, role, d.bins, mask, bits.OnesCount32(mask), bits.OnesCount32(extra))
		}
	}
	h.WriteString(`</div>`)
	if len(marked) > 0 {
		printTo(h, `<p><strong class="unexpected">Unexpected inside the selection</strong> &nbsp; %s</p>`, strings.Join(marked, ", "))
	}
	printTo(h, `<p>Main window %d to %d. Secondary window %d to %d. Bright tiles mark buffers with errors in discovery or a completed held probe. Underlines mark unexpected faults.</p>`, p.anchor, p.anchor+12, p.anchor+53, p.anchor+56)
	if rows.Len() > 0 {
		h.WriteString(`<details><summary>Buffers with observed faults</summary><p>Each bit in the hexadecimal masks represents 1 MiB. The combined mask includes all completed probes and discovery.</p>
<div class="scroller" tabindex="0" role="region" aria-label="Buffer observations"><table><thead><tr><th>Buffer</th><th>Role</th><th>Initial</th><th>Combined</th><th>Bins</th><th>Unexpected</th></tr></thead><tbody>`)
		h.Write(rows.Bytes())
		h.WriteString(`</tbody></table></div></details>`)
	}
	h.WriteString("</section>")
}

func (s *test) writeAssessment(h *bytes.Buffer) {
	h.WriteString(`<section><h2>Verification pairs</h2>`)
	printTo(h, `<p>%d completed &nbsp; · &nbsp; %d with a repeated secondary pattern</p>`, s.verifications, s.repeats)
	if s.live && s.telemetry.HeatPaused {
		h.WriteString(`<p class="summary">Checks before the heat pause cannot verify the current hold.</p>`)
	} else if !s.live && len(s.owners) == 0 && s.decision.mode != "" {
		printTo(h, `<p class="summary">Assessment before release &nbsp; <strong>%s</strong></p>`, html.EscapeString(s.decision.mode))
	} else if s.decision.mode != "" {
		printTo(h, `<p class="summary">Last assessment &nbsp; <strong>%s</strong><br>%s</p>`, html.EscapeString(s.decision.mode), html.EscapeString(s.decision.reason))
	}
	if s.verifications > 0 {
		h.WriteString(`<div class="scroller" tabindex="0" role="region" aria-label="Most recent full pair"><table><thead><tr><th>Last pair</th><th>Main buffers</th><th>Main bins</th><th>Secondary</th><th>Unexpected</th></tr></thead><tbody>`)
		for i, r := range []checkResult{s.heavy, s.light} {
			label := []string{"Loaded", "Held alone"}[i]
			printTo(h, `<tr><td>%s</td><td>%d / %d</td><td>%d / %d</td><td>%d</td><td>%d</td></tr>`, label, r.main.seen, r.main.bad, r.main.matched, r.main.bins, r.secondaryBins(), r.unexpected)
		}
		h.WriteString(`</tbody></table></div><p>Main columns show matches against discovery. Secondary and unexpected counts are failing 1 MiB regions inside the hold.</p>`)
		if s.heavy.marginTotal > 0 && s.light.marginTotal > 0 {
			printTo(h, `<p class="summary"><strong class="unexpected">Repeated margin errors</strong><br>Loaded <strong>%d / %d</strong> &nbsp; · &nbsp; Held alone <strong>%d / %d</strong></p>`,
				s.heavy.marginMatched, s.heavy.marginTotal, s.light.marginMatched, s.light.marginTotal)
			h.WriteString(`<p>The margin is the reserved space around the two expected patterns. Each count shows how many 1 MiB regions with errors there failed again. The session stays unverified even if all or none repeat.</p>`)
		}
	}
	if len(s.held) > 0 {
		printTo(h, `<p>Secondary buffers with discovery errors &nbsp; <strong>%d</strong></p>`, s.secondAtDiscovery)
	}
	if s.previousExtra != "" {
		printTo(h, `<p>Optional 60-minute check &nbsp; <strong>%s</strong></p>`, html.EscapeString(s.previousExtra))
	}
	if s.telemetry.Pending && s.live {
		h.WriteString(`<p class="unexpected">An automatic recheck is pending.</p>`)
	} else if s.recheckResult != "" {
		printTo(h, `<p>Automatic recheck &nbsp; <strong>%s</strong></p>`, html.EscapeString(s.recheckResult))
	}
	h.WriteString("</section>")
}

// Collapse adjacent identical scan blocks into one labelled rectangle. The
// overlay separates the 16 MiB cells without emitting thousands of DOM nodes.
func (r roundSummary) writeMap(h *bytes.Buffer) {
	name := "Fresh verification"
	if r.number == 1 {
		name = "Discovery"
	}
	printTo(h, `<section><div class="title"><h2>%s</h2><span class="tag">Round %d</span></div><p>%.2f GiB fully checked &nbsp; · &nbsp; %d affected buffers &nbsp; · &nbsp; %d incorrect words</p>`, name, r.number, float64(r.complete*size)/(1024*mib), r.bad, r.words)
	r.drawMap(h, false)
	h.WriteString(`<div class="legend"><span><i class="main"></i>Checked</span><span><i class="mismatch"></i>Errors</span>`)
	if r.number == 1 {
		h.WriteString(`<span><i class="secondary"></i>Selected without errors</span>`)
	}
	h.WriteString(`<span><i class="quiet"></i>Incomplete or unallocated</span></div><p>Each row covers 128 positions in this round’s allocation order. Each square represents 16 MiB. Positions may change between rounds.</p></section>`)
}

func (r roundSummary) drawMap(h *bytes.Buffer, scanOnly bool) {
	rows, checked := max(1, (len(r.blocks)+127)/128), "#54e5c2"
	if scanOnly {
		checked = "#6ddfff"
	}
	printTo(h, `<svg class="round" role="img" aria-label="Scan map by allocation order. %d affected out of %d buffers." viewBox="0 0 128 %d"><defs><pattern id="grid%d" width="1" height="1" patternUnits="userSpaceOnUse"><path d="M0 1V0H1" stroke="#141f30" stroke-width=".32" fill="none"/></pattern></defs><rect width="128" height="%d" fill="#415b79"/>`, r.bad, len(r.blocks), rows, r.number, rows)
	for i := 0; i < len(r.blocks); {
		d := r.blocks[i]
		end := i + 1
		for end < len(r.blocks) && end%128 != 0 {
			n := r.blocks[end]
			if n.hits != d.hits || n.errors != d.errors || n.checks != d.checks || n.kept != d.kept {
				break
			}
			end++
		}
		fill := "#415b79"
		switch {
		case d.hits != 0:
			fill = "#ff8386"
		case d.kept && !scanOnly:
			fill = "#72b8ff"
		case d.checks == Passes:
			fill = checked
		}
		printTo(h, `<rect x="%d" y="%d" width="%d" height="1" fill="%s"><title>%d to %d · %d failures in %d checks · %d incorrect words per buffer</title></rect>`, i%128, i/128, end-i, fill, d.index, r.blocks[end-1].index, d.hits, d.checks, d.errors)
		i = end
	}
	printTo(h, `<rect width="128" height="%d" fill="url(#grid%d)" pointer-events="none"/></svg>`, rows, r.number)
}

// CountLabel formats a probe count for the report and the tray.
func CountLabel(n int, label string) string {
	if n != 1 {
		label += "s"
	}
	return fmt.Sprintf("%d %s", n, label)
}
