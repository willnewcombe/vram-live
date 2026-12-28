package worker

import (
	"bytes"
	"html"
	"math/bits"
	"strings"
	"time"
)

// A report may be written before validation or after the GPU has been
// released. A previous decision alone never earns an active result.
func (s *test) learnedSnapshotOK(rounds []roundSummary) bool {
	a := s.snapshot(time.Now())
	p := s.learned
	if !s.live || a.HeatPaused || s.caution || s.unverified || s.selectionFailed ||
		s.decision.mode != learnedActive || !a.LearnedResult() ||
		len(s.held) != len(p.indices) || len(s.owners) != len(s.held) ||
		a.Clusters != p.clusters || a.Total != p.regions || a.Faulty != p.faulty ||
		len(rounds) != 2 || rounds[0].number != 1 || rounds[1].number != 2 ||
		rounds[0].complete != p.sample || rounds[0].complete != len(rounds[0].blocks) || rounds[0].complete*size/mib != a.TestedMiB ||
		rounds[0].bad != p.faulty || rounds[1].complete != len(rounds[1].blocks) ||
		rounds[1].complete*10 < rounds[0].complete*9 || rounds[1].bad != 0 || rounds[1].words != 0 {
		return false
	}
	selected, regions := 0, 0
	for i, d := range rounds[0].blocks {
		if !d.validDiscovery() || d.index != i || (d.hits != 0 && !d.kept) {
			return false
		}
		if d.kept {
			if selected >= len(s.held) || p.indices[selected] != i || s.held[selected] != d || !s.owners[d.ptr] {
				return false
			}
			selected++
			regions += bits.OnesCount32(d.bins)
		}
	}
	return selected == len(s.held) && regions == p.regions
}

func (s *test) writeLearningReport(h *bytes.Buffer, status string, rounds []roundSummary) {
	samples := recentFresh(s.dir)
	var discovery roundSummary
	if len(rounds) > 0 && rounds[0].number == 1 {
		discovery = rounds[0]
	}
	ended := !s.live && len(s.owners) == 0
	verified := s.learnedSnapshotOK(rounds)
	heatTitle, heatAdvice := s.heatSnapshot()
	thermal := strings.HasPrefix(status, "GPU core reached ") || strings.HasPrefix(status, "VRAM reached ")
	colour, title := "fail", "No valid learned hold"
	advice := "Stop games and GPU tests. Review the results before retrying."
	switch {
	case thermal:
		title = "Temperature limit reached"
		advice = "Stop GPU work and let the card cool. Check cooling before retrying."
	case freshFailed(samples, rounds):
		title = "Fresh memory returned errors"
		advice = "Stop GPU work. Errors appeared outside the selected buffers."
	case ended && discovery.complete > 0 && discovery.complete == len(discovery.blocks) && discovery.bad == 0 && !s.caution:
		colour, title = "end", "No errors to learn from"
		advice = "No memory was reserved. Intermittent faults can still occur."
	case s.selectionFailed:
		title = "No reliable pattern to reserve"
	case s.caution || s.unverified:
		title = "The pattern could not be verified"
	case ended && s.verifications == 1 && status == "Hold released. Session ended.":
		colour, title = "end", "Session ended"
		advice = "This hold has ended. A new session must find and verify its own pattern."
	case heatTitle != "":
		colour, title, advice = "warn", heatTitle, heatAdvice
	case !ended && NearLimit(s.telemetry.CoreC, s.telemetry.MemoryC):
		colour, title = "warn", "Near temperature limit"
		advice = "Stop GPU work and let the card cool."
	case verified:
		colour, title = "good", "Learned hold active at this check"
		advice = "Check the tray before playing. Only try gaming cautiously while the hold is teal. Stop at any glitch, driver reset or warning."
	case !ended && !s.live && len(s.held) > 0 && s.verifications == 0:
		colour, title = "scan", "Checking the learned pattern"
		advice = "Keep games and other GPU tests closed until verification finishes."
	}
	printTo(h, `<section class="mast %s"><div class="label">Learn &amp; hold · Experimental</div><h1>%s</h1><p class="flag">%s</p>`, colour, title, advice)
	if verified && colour == "good" {
		h.WriteString(`<p>Errors returned in every suspect region both under load and with the selected buffers alone. The fresh sample passed. Windows can move memory, so a game can still hit a fault.</p>`)
	} else if ended || colour == "fail" {
		// Errors from the operating system may include local paths.
		reason := strings.TrimSuffix(status, " No active hold.")
		if reason != "" && !strings.ContainsAny(reason, "/\\") && !strings.Contains(reason, learnedActive) {
			printTo(h, "<p>%s</p>", html.EscapeString(reason))
		}
	}
	printTo(h, `<dl class="metrics"><div><dt>Fully checked in discovery</dt><dd>%d MiB</dd></div><div><dt>Affected buffers</dt><dd>%d</dd></div><div><dt>Selected memory</dt><dd>%d MiB</dd></div><div><dt>Periodic probes</dt><dd>%d</dd></div></dl>`,
		discovery.complete*size/mib, discovery.bad, len(s.held)*size/mib, s.liveProbes)
	s.writeHeatSummary(h)
	s.writeCheckTimes(h)
	if ended {
		h.WriteString(`<p class="meta"><strong>Historical snapshot.</strong> This session released its memory. The numbers and maps describe past observations only.</p>`)
	} else {
		h.WriteString(`<p class="meta">This page is a snapshot. Check the dashboard for current status. Exiting or sleeping ends the hold.</p>`)
	}
	h.WriteString(`</section><div class="grid">`)
	s.writeLearnedSelection(h, discovery)
	s.timeline.writeFresh(h, samples, rounds)
	s.writeTimings(h)
	s.writeComparisons(h, rounds)
	for _, r := range rounds {
		r.writeMap(h)
	}
	s.writeScanTemperatures(h)
	writeLearningProbes(h, recentProbes(s.dir))
	h.WriteString(reportFooter)
}

// Show discovery positions rather than a single first-to-last span. Separate
// error groups can have unselected buffers between them.
func (s *test) writeLearnedSelection(h *bytes.Buffer, r roundSummary) {
	h.WriteString(`<section><h2>Learning from this scan</h2>`)
	if len(s.held) > 0 {
		printTo(h, `<p><strong>%s</strong> &nbsp; · &nbsp; %s &nbsp; · &nbsp; %d × 16 MiB selected</p>`,
			CountLabel(s.learned.clusters, "group"), CountLabel(s.learned.regions, "affected 1 MiB region"), len(s.held))
		if s.telemetry.Model != holdModel {
			var f learnedFootprint
			for _, d := range s.held {
				if d.hits > 0 {
					f.include(d.index)
				}
			}
			if f.required > 0 && f.reservation(s.telemetry.Model, s.learned.sample) == len(s.held) {
				printTo(h, `<p>Of the %d MiB selected, %d MiB covers suspect buffers and their required neighbours. The remaining %d MiB adds nearby buffers. The limit for this sample is %d MiB. Neighbours follow allocation order, which can differ from physical placement.</p>`, len(s.held)*16, f.required*16, (len(s.held)-f.required)*16, min(holdLimit, s.learned.sample/10)*16)
			}
		}
		h.WriteString(`<div class="cells" role="group" aria-label="Selected buffers in discovery order">`)
		for _, d := range s.held {
			class := "margin"
			if d.hits > 0 {
				class = "hit"
			}
			printTo(h, `<span class="%s" title="Buffer %d, %s">%d</span>`, class, d.index, learnedRole(d), d.index)
		}
		h.WriteString(`</div><div class="legend"><span><i class="main"></i>Affected</span><span><i class="quiet"></i>Reserve</span></div>
<p>The total includes spare buffers around the errors. It does not measure how much memory is damaged. Gaps in the numbers mark buffers left out.</p>`)
	} else {
		h.WriteString(`<p>No buffers selected.</p>`)
	}
	printTo(h, `<p>Discovery counts a buffer as fully checked after all %d sweeps. Each suspect 1 MiB region needs errors on at least %d of %d GPU sweeps, with at least %d in each half. Matching the counts alone is insufficient.</p>`, Passes, learnMinHits, nativePasses, learnMinHalf)
	if r.bad > 0 {
		printTo(h, `<details><summary>Discovery errors by region</summary><p>Numbers start at zero. Each row shows how many GPU sweeps found errors in one region. A CPU check can find an error even when both counts are zero. Up to %d affected regions are listed.</p><div class="scroller" tabindex="0" role="region" aria-label="Regional failures"><table><thead><tr><th>Buffer</th><th>1 MiB region</th><th>First half</th><th>Second half</th></tr></thead><tbody>`, maxLearnedRegions)
		shown := 0
		for _, d := range r.blocks {
			for mask := d.bins & 0xffff; mask != 0 && shown < maxLearnedRegions; mask &= mask - 1 {
				bin := bits.TrailingZeros32(mask)
				passes := d.trace.passes[bin]
				printTo(h, `<tr><td>%d</td><td>%d</td><td>%d</td><td>%d</td></tr>`, d.index, bin, bits.OnesCount32(uint32(passes)), bits.OnesCount32(uint32(passes>>32)))
				shown++
			}
		}
		h.WriteString(`</tbody></table></div></details>`)
	}
	h.WriteString(`</section>`)
}

func writeLearningProbes(h *bytes.Buffer, probes []probeRecord) {
	h.WriteString(`<section><h2>Repeat checks</h2><p>The same suspect regions must fail again under load and when checked alone. Missing or new errors invalidate the pattern. Every fresh allocation must pass.</p>`)
	if len(probes) > 0 {
		h.WriteString(`<p>Up to 48 recent checks, newest first. Counts show matching 1 MiB regions. The worker also checks how often errors repeat and which bits changed.</p><div class="scroller" tabindex="0" role="region" aria-label="Learning checks"><table><thead><tr><th>Time</th><th>Check</th><th>Matched</th><th>Unexpected</th><th>Sweeps</th></tr></thead><tbody>`)
		for i := len(probes) - 1; i >= 0; i-- {
			p := probes[i]
			printTo(h, `<tr><td>%s</td><td>%s</td><td>%d / %d</td><td>%d</td><td>%d</td></tr>`, p.stamp, html.EscapeString(p.phase), p.matched, p.bins, p.unexpected, p.sweeps)
		}
		h.WriteString(`</tbody></table></div>`)
	} else {
		h.WriteString(`<p>No repeat checks logged.</p>`)
	}
	h.WriteString(`</section>`)
}
