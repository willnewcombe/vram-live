package worker

import (
	"bytes"
	"html"
	"strconv"
	"strings"
)

// Scan-only sessions have no verification pair or live phase. Count actual
// completed reads rather than reporting an allocation or an in-flight sweep
// as tested coverage, particularly when the worker stops early.
func (s *test) writeDiagnostic(h *bytes.Buffer, status string, rounds []roundSummary) {
	var r roundSummary
	if len(rounds) != 0 {
		r = rounds[0]
	}
	var affected []string
	checked, sweeps := 0, 0
	if len(r.blocks) != 0 {
		sweeps = Passes
	}
	complete := s.diagnosticComplete && !s.caution && len(rounds) == 1 &&
		r.number == 1 && len(r.blocks) != 0 && r.complete == len(r.blocks)
	for i, d := range r.blocks {
		if !d.validDiscovery() || d.index != i {
			complete = false
		}
		if d.checks > 0 {
			checked++
		}
		sweeps = min(sweeps, d.checks)
		if d.hits != 0 {
			affected = append(affected, strconv.Itoa(d.index))
		}
	}
	failures := max(r.bad, s.diagnosticFailures)
	errorsFound := failures > 0 || r.words > 0
	thermal := strings.HasPrefix(status, "GPU core reached ") || strings.HasPrefix(status, "VRAM reached ")
	if thermal {
		complete = false
	}
	colour, stage, headline := "scan", "Complete", "No errors observed"
	switch {
	case errorsFound:
		colour, headline = "fail", "VRAM errors detected"
	case thermal:
		colour, headline = "fail", "Temperature limit reached"
	case !complete:
		colour, headline = "fail", "Scan incomplete"
	}
	if !complete {
		stage = "Stopped early"
	}
	mode := "Scan only"
	if s.finishedWithoutHold {
		mode = "Learn &amp; hold"
	}
	printTo(h, `<section class="mast %s"><div class="label">%s · %s</div><h1>%s</h1>`, colour, mode, stage, headline)
	if complete && !errorsFound && s.finishedWithoutHold {
		h.WriteString(`<p class="flag">No memory held. No errors appeared in discovery, so there was no pattern to reserve or verify.</p>`)
	}
	if !complete {
		// Filter out monitor-specific cleanup wording and local file paths.
		reason := strings.TrimSuffix(status, " No active hold.")
		if reason != "" && !strings.ContainsAny(reason, "/\\") && !strings.Contains(strings.ToLower(reason), "hold") {
			printTo(h, `<p>%s</p>`, html.EscapeString(reason))
		}
		h.WriteString(`<p>Only completed checks are included below. The scan ended before it could give a full result.</p>`)
	}
	if thermal {
		h.WriteString(`<p class="flag">Stop GPU work and let the card cool. Check cooling before running another test.</p>`)
	}
	switch {
	case errorsFound:
		h.WriteString(`<p class="flag">Stop games and GPU tests. Data read back from video memory differed from what the test wrote. Avoid critical GPU work and seek an independent hardware diagnosis.</p>`)
		if complete {
			h.WriteString(`<p>This test released all its memory. To try learning the error pattern, choose <strong>Controls → Learn &amp; hold</strong> for a separate experimental scan. Keep games closed.</p>`)
		}
	case !complete && !thermal:
		h.WriteString(`<p class="flag">Review the stop reason before retrying. Save your work and close games and other GPU apps first.</p>`)
	case complete:
		h.WriteString(`<p>The data matched in this sample. Intermittent errors can still occur. If crashes or glitches continue, investigate them separately.</p>`)
	}
	printTo(h, `<dl class="metrics"><div><dt>Memory checked</dt><dd>%d MiB</dd></div><div><dt>Full sweeps</dt><dd>%d / %d</dd></div><div><dt>Affected buffers</dt><dd>%d</dd></div><div><dt>Incorrect words</dt><dd>%d</dd></div></dl>`,
		checked*size/mib, sweeps, Passes, failures, r.words)
	h.WriteString(`<p class="meta">`)
	if total := s.telemetry.TotalMiB; total > 0 && total >= checked*size/mib {
		printTo(h, `The checked buffers total %.1f%% of the GPU’s reported %d MiB. `, 100*float64(checked*size/mib)/float64(total), total)
	}
	printTo(h, `%d of %d allocated buffers had at least one completed check. %d finished all %d sweeps. Each buffer counts once toward memory checked.</p></section>`, checked, len(r.blocks), r.complete, Passes)

	h.WriteString(`<div class="grid"><section><h2>Scan coverage</h2>`)
	if len(r.blocks) > 0 {
		r.drawMap(h, true)
		h.WriteString(`<div class="legend"><span><i class="tested"></i>Fully checked</span><span><i class="mismatch"></i>Errors</span><span><i class="quiet"></i>Incomplete or unallocated</span></div>`)
	}
	if len(affected) > 0 {
		printTo(h, `<p class="indices" tabindex="0"><strong>Affected buffers</strong> &nbsp; <code>%s</code></p>`, strings.Join(affected, ", "))
		h.WriteString(`<p>Repeated reads of the same faulty location can increase the incorrect word count.</p>`)
	}
	if checked == 0 {
		h.WriteString(`<p>No buffer checks finished.</p>`)
	}
	if len(r.blocks) > 0 {
		h.WriteString(`<p>Each square represents a 16 MiB buffer. Numbers start at zero and follow allocation order, with 128 positions per row. These numbers cannot identify a physical chip or address.</p>`)
	}
	h.WriteString(`</section>`)
	s.writeScanTemperatures(h)
	s.writeTimings(h)
	s.writeComparisons(h, rounds)
	h.WriteString(`</div><footer><p><b>What this diagnostic can tell you</b> &nbsp; VRAM Live compares data written to and read from buffers it can allocate. Windows and the driver can move memory. One scan cannot test every physical location, prove stability or repair a fault.</p>
<p><b>Session files</b> &nbsp; <code>blocks.csv</code> lists buffer checks, <code>errors.csv</code> records mismatches and <code>samples.csv</code> contains temperature samples and progress.</p></footer></main></body></html>`)
}

// Scan samples predate the periodic probes used in a monitored session. Use
// the in-memory peaks even if a trip prevented the final sample being logged.
func (s *test) writeScanTemperatures(h *bytes.Buffer) {
	h.WriteString(`<section><h2>Temperature history</h2><div class="scroller" tabindex="0" role="region" aria-label="Temperature limits"><table><thead><tr><th>Sensor</th><th>Peak</th><th>Warning</th><th>Stop</th></tr></thead><tbody>`)
	coreStop := showTemp(CoreLimitC)
	if s.telemetry.Learning {
		coreStop += " during scans · " + showTemp(HoldLimitC) + " during a hold"
	}
	printTo(h, `<tr><td>GPU core</td><td>%s</td><td>%d °C</td><td>%s</td></tr><tr><td>Memory</td><td>%s</td><td>%d °C</td><td>%d °C</td></tr></tbody></table></div>`,
		showTemp(s.timeline.peakCore), CoreWarningC, coreStop, showTemp(s.timeline.peakMemory), MemoryWarningC, MemoryLimitC)
	h.WriteString(`<p>These are the app’s limits. Memory temperature checks depend on the card providing that sensor reading.</p>`)
	var readings bytes.Buffer
	for _, a := range recentRows(s.dir, "samples.csv", 48) {
		if len(a) != 5 {
			continue
		}
		core, err := strconv.Atoi(a[1])
		mem, memErr := strconv.Atoi(a[4])
		if err != nil || core <= 0 || core > 130 || (a[4] != "N/A" && (memErr != nil || mem <= 0 || mem > 150)) {
			continue
		}
		printTo(&readings, `<tr><td>%s</td><td>%s</td><td>%s</td></tr>`, a[0], showTemp(core), showTemp(mem))
	}
	if readings.Len() > 0 {
		h.WriteString(`<details><summary>Recent readings</summary><p>Up to 48 logged samples, oldest first. A temperature stop can occur after the last sample.</p><div class="scroller" tabindex="0" role="region" aria-label="Temperature samples"><table><thead><tr><th>Time</th><th>GPU core</th><th>Memory</th></tr></thead><tbody>`)
		h.Write(readings.Bytes())
		h.WriteString(`</tbody></table></div></details>`)
	}
	h.WriteString(`</section>`)
}
