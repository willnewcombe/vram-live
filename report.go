package main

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
<title>VRAM Live 3.2 | Session report</title><style>`

const reportBrand = `</style></head><body><main>
<header><div class="brand">
<svg viewBox="0 0 32 32" aria-hidden="true">
<defs><linearGradient id="chip" x2=".35" y2="1"><stop stop-color="#c7fff9"/><stop offset=".56" stop-color="#38f1ce"/><stop offset="1" stop-color="#2894ff"/></linearGradient></defs>
<rect x="1" y="1" width="30" height="30" rx="6" fill="#112a49" stroke="#427198"/>
<path d="M10 4v24m4-24v24m4-24v24m4-24v24M4 10h24M4 14h24M4 18h24M4 22h24" stroke="url(#chip)" stroke-width="2"/>
<rect x="7" y="7" width="18" height="18" rx="3" fill="url(#chip)"/>
<path d="M10 11h4l2.1 6 2.5-6h3.8L18 21.5h-4Z" fill="#0b2140"/>
</svg>VRAM Live <small>3.2 beta</small></div>`

const reportFooter = `</div>
<footer><p><b>What this test can tell you</b> &nbsp; The map follows allocation order. Windows and the driver can move buffers. Matching patterns cannot establish physical isolation, game stability or freedom from silent corruption. Closing the worker releases the allocations. External tests such as OCCT are separate.</p>
<p><b>Session files</b> &nbsp; <code>blocks.csv</code> and <code>errors.csv</code> describe scan results. <code>under-load.csv</code>, <code>probes.csv</code>, <code>monitor.csv</code> and <code>pairs.csv</code> record held checks. <code>fresh.csv</code> covers extra samples. <code>samples.csv</code> records temperatures and scan progress.</p></footer></main></body></html>`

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
	csv.WriteString("round,index,checked,failed,incorrect_words,xor_hex,one_MiB_bins_hex,selected,role\n")
	probes, samples := recentProbes(s.dir), recentFresh(s.dir)
	failedFresh := false
	for _, f := range samples {
		failedFresh = failedFresh || f.failed()
	}
	for _, ds := range s.history {
		if len(ds) == 0 {
			continue
		}
		r := roundSummary{blocks: ds, number: ds[0].round}
		for _, d := range ds {
			if d.hits != 0 {
				r.bad++
			}
			if d.checks == passes {
				r.complete++
			}
			r.words += d.errors
			role := "test"
			if d.kept {
				role = s.selection.role(d.index)
			}
			printTo(&csv, "%d,%d,%d,%d,%d,%08x,%04x,%v,%s\n", d.round, d.index, d.checks, d.hits, d.errors, d.mask, d.bins, d.kept, role)
		}
		if r.number > 1 && r.bad > 0 {
			failedFresh = true
		}
		rounds = append(rounds, r)
	}

	h.WriteString(reportHeader)
	h.WriteString(reportCSS)
	h.WriteString(reportBrand)
	printTo(&h, `<div class="stamp"><b>Session snapshot &nbsp; · &nbsp; %s</b>RTX 3090 Ti &nbsp; / &nbsp; Started %s</div></header>`,
		time.Now().Format("02 Jan 2006, 15:04:05 Z07:00"), s.start.Format("02 Jan 2006, 15:04:05 Z07:00"))
	weak := false
	if len(probes) > 0 {
		q := probes[len(probes)-1]
		main := evidence{bad: q.total, seen: q.seen, bins: q.bins, matched: q.matched}
		weak = !main.credible()
	}
	s.writeOverview(&h, status, failedFresh, weak)
	h.WriteString(`<div class="grid">`)
	s.writeHeldMap(&h)
	writeTrends(&h, probes)
	s.writeAssessment(&h)
	writeFresh(&h, samples, rounds)
	for _, r := range rounds {
		r.writeMap(&h)
	}
	h.WriteString(reportFooter)
	must(writeSnapshot(filepath.Join(s.dir, "blocks.csv"), csv.Bytes()))
	must(writeSnapshot(filepath.Join(s.dir, "Report.html"), h.Bytes()))
}

func showTemp(t int) string {
	if t <= 0 || t > 150 {
		return "Unavailable"
	}
	return fmt.Sprintf("%d °C", t)
}

func (s *test) writeOverview(h *bytes.Buffer, status string, failedFresh, weak bool) {
	ended := !s.live && len(s.owners) == 0
	colour, state, headline := "scan", "Verifying", "Verification in progress"
	switch {
	case failedFresh:
		colour, state, headline = "fail", "Failed · no valid hold", "Fresh memory returned errors"
	case s.caution:
		colour, state, headline = "fail", "Stopped · no valid hold", "Validation failed"
	case ended:
		colour, state, headline = "end", "No active hold", "Session ended"
	case weak:
		colour, state, headline = "warn", "Rechecking", "Main pattern changed"
	case s.unverified || s.decision.mode == unverified:
		colour, state, headline = "warn", "Unverified", "Unexpected faults inside the hold"
	case !s.extraStart.IsZero():
		headline = "Extended check in progress"
	case s.live && s.decision.mode == active:
		colour, state, headline = "good", "Experimental hold", active
	case s.live && s.decision.mode == diagnostic:
		colour, state, headline = "warn", "Partial match", "Second pattern unconfirmed"
	}
	printTo(h, `<section class="mast %s"><div class="label">%s</div><h1>%s</h1>`, colour, state, headline)
	// Routine updates repeat the state and the same tray reminder. Keep
	// diagnostic and shutdown messages, including the precise stop reason.
	if s.live && s.decision.mode != "" {
		status = strings.TrimPrefix(status, s.decision.mode+". ")
		if status == "Experimental. See tray for current status." || status == "Check the tray for current status." {
			status = ""
		}
	}
	if status != "" && status != headline {
		printTo(h, "<p>%s</p>", html.EscapeString(status))
	}
	switch {
	case failedFresh:
		h.WriteString(`<p class="flag">Stop GPU work. An error in a fresh allocation invalidates this hold.</p>`)
	case s.caution:
		h.WriteString(`<p class="flag">Stop external GPU tests. Discard this validation.</p>`)
	case weak && !ended:
		h.WriteString(`<p class="flag">Stop GPU work. The latest main pattern no longer matches reliably.</p>`)
	case s.unverified && s.live && s.telemetry.Pending:
		h.WriteString(`<p class="flag">Memory stays reserved. Close GPU apps to let the idle recheck run. This session will remain unverified.</p>`)
	case s.unverified:
		h.WriteString(`<p class="flag">Stop external tests. This run remains unverified even after a clean recheck.</p>`)
	}
	h.WriteString(`<dl class="metrics">`)
	capacity := fmt.Sprintf("%d MiB", len(s.held)*size/mib)
	if len(s.held)*size == 2048*mib {
		capacity = "2 GiB"
	}
	printTo(h, `<div><dt>Selected memory</dt><dd>%s</dd></div>`, capacity)
	for _, v := range []struct {
		label, class string
		value        int
	}{
		{"GPU core", "core", s.telemetry.CoreC}, {"Memory", "mem", s.telemetry.MemoryC},
	} {
		if v.value <= 0 {
			v.class = "missing"
		}
		printTo(h, `<div><dt>%s</dt><dd class="%s">%s</dd></div>`, v.label, v.class, showTemp(v.value))
	}
	printTo(h, `<div><dt>Periodic probes</dt><dd>%d</dd></div></dl><p class="meta">Check the tray for current status. Temperatures are the last readings recorded by the worker.</p></section>`, s.liveProbes)
}

func (s *test) writeHeldMap(h *bytes.Buffer) {
	h.WriteString(`<section><div class="title"><h2>Selected allocations</h2>`)
	if len(s.held) != heldBlocks {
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
	if s.decision.mode != "" {
		printTo(h, `<p class="summary">Last assessment &nbsp; <strong>%s</strong><br>%s</p>`, html.EscapeString(s.decision.mode), html.EscapeString(s.decision.reason))
	}
	if s.verifications > 0 {
		h.WriteString(`<div class="scroller" tabindex="0" role="region" aria-label="Most recent full pair"><table><thead><tr><th>Last pair</th><th>Main buffers</th><th>Main bins</th><th>Secondary</th><th>Unexpected</th></tr></thead><tbody>`)
		for i, r := range []checkResult{s.heavy, s.light} {
			label := []string{"Loaded", "Held alone"}[i]
			printTo(h, `<tr><td>%s</td><td>%d / %d</td><td>%d / %d</td><td>%d</td><td>%d</td></tr>`, label, r.main.seen, r.main.bad, r.main.matched, r.main.bins, r.secondaryBins(), r.unexpected)
		}
		h.WriteString(`</tbody></table></div><p>Main columns show matches against discovery. Secondary and unexpected counts are failing 1 MiB regions inside the hold.</p>`)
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
	printTo(h, `<svg class="round" role="img" aria-label="Scan map by allocation order. %d affected out of %d buffers." viewBox="0 0 128 12"><defs><pattern id="grid%d" width="1" height="1" patternUnits="userSpaceOnUse"><path d="M0 1V0H1" stroke="#141f30" stroke-width=".32" fill="none"/></pattern></defs><rect width="128" height="12" fill="#415b79"/>`, r.bad, len(r.blocks), r.number)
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
		case d.kept:
			fill = "#72b8ff"
		case d.checks == passes:
			fill = "#54e5c2"
		}
		printTo(h, `<rect x="%d" y="%d" width="%d" height="1" fill="%s"><title>%d to %d · %d failures in %d checks · %d incorrect words per buffer</title></rect>`, i%128, i/128, end-i, fill, d.index, r.blocks[end-1].index, d.hits, d.checks, d.errors)
		i = end
	}
	printTo(h, `<rect width="128" height="12" fill="url(#grid%d)" pointer-events="none"/></svg>`, r.number)
	h.WriteString(`<div class="legend"><span><i class="main"></i>Checked</span><span><i class="mismatch"></i>Errors</span>`)
	if r.number == 1 {
		h.WriteString(`<span><i class="secondary"></i>Selected without errors</span>`)
	}
	h.WriteString(`<span><i class="quiet"></i>Incomplete or unallocated</span></div><p>Each row covers 128 positions in this round’s allocation order. Each square represents 16 MiB. Positions may change between rounds.</p></section>`)
}
