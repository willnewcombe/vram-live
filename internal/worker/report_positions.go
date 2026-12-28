package worker

import (
	"bytes"
	"math/bits"
	"slices"
)

type bandCounts [4]int

func (b bandCounts) total() int { return b[0] + b[1] + b[2] + b[3] }

type faultPosition struct {
	index int
	hits  bandCounts
}

// Only called after a full, consistent discovery in the original mode.
// The main group can fail on every sweep, hiding a less frequent outlier
// in the all-buffer totals. Show the other positions even if selection failed.
func (t *reportTimeline) writeDiscoveryPositions(h *bytes.Buffer, ds []*block) {
	anchor, strong := discoveryAnchor(ds)
	if strong < 3 {
		return
	}
	p := plan{anchor: anchor}
	var totals bandCounts
	for i, b := range t.discoveryTemps {
		totals[i] = b.sweeps
	}
	var rows []faultPosition
	for i, d := range ds {
		if d.gpuHits == 0 || p.primary(i) || p.secondary(i) {
			continue
		}
		row := faultPosition{index: i}
		for j, b := range t.discoveryTemps {
			row.hits[j] = bits.OnesCount64(d.gpuHits & b.passes)
		}
		if row.hits.total() > 0 {
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		return
	}
	h.WriteString(`<section class="comparison"><h2>Discovery faults beyond the two expected patterns</h2><p>Each cell shows GPU sweeps with errors in that buffer out of all sweeps in the temperature band. The four CPU passes are excluded. Sweeps can share a sensor reading and use different test patterns.</p>`)
	writePositionTable(h, rows, totals, anchor)
}

// Each completed quick check visits the entire reservation. This makes the
// same denominator valid for every position, including rarely failing ones.
func (s *test) writeQuickPositions(h *bytes.Buffer) {
	var totals bandCounts
	for i, b := range s.telemetry.QuickBands {
		totals[i] = b.Checks
	}
	var rows []faultPosition
	for i, hits := range s.timeline.quickPositions {
		if hits.total() > 0 {
			rows = append(rows, faultPosition{index: s.selection.first + i, hits: hits})
		}
	}
	if len(rows) == 0 {
		return
	}
	h.WriteString(`<section class="comparison"><h2>Where extra faults appeared during monitoring</h2><p>Each cell shows quick checks with extra faults in that buffer out of all completed quick checks in the band. This includes new faults in the main window. Full rechecks and interrupted checks are excluded.</p>`)
	writePositionTable(h, rows, totals, s.selection.anchor)
}

func writePositionTable(h *bytes.Buffer, rows []faultPosition, totals bandCounts, anchor int) {
	// Both callers supply rows in allocation order. Preserve it for ties.
	slices.SortStableFunc(rows, func(a, b faultPosition) int { return b.hits.total() - a.hits.total() })
	const limit = 8
	if len(rows) > limit {
		printTo(h, `<p>Showing the %d most frequently affected buffers out of %d.</p>`, limit, len(rows))
		rows = rows[:limit]
	}
	printTo(h, `<p>Offsets count 16 MiB buffers from the start of the main pattern at buffer %d. They describe allocation order in this scan only.</p>`, anchor)
	h.WriteString(`<div class="scroller" tabindex="0" role="region" aria-label="Extra faults by buffer and GPU core temperature"><table><thead><tr><th>Buffer</th><th>Offset</th>`)
	for _, label := range coreBandLabels {
		printTo(h, `<th>%s</th>`, label)
	}
	h.WriteString(`<th>All bands</th></tr></thead><tbody>`)
	for _, row := range rows {
		printTo(h, `<tr><td>%d</td><td>%+d</td>`, row.index, row.index-anchor)
		for i, n := range totals {
			if n == 0 {
				h.WriteString(`<td>No sample</td>`)
			} else {
				printTo(h, `<td>%d / %d</td>`, row.hits[i], n)
			}
		}
		printTo(h, `<td><strong>%d / %d</strong></td></tr>`, row.hits.total(), totals.total())
	}
	h.WriteString(`</tbody></table></div><p>Workload and GPU core temperature can rise together. These counts cannot prove a thermal cause or tell you a safe temperature. They never change a hold or its limits.</p></section>`)
}
