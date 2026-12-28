package worker

import (
	"bytes"
	"time"
)

// Each bit corresponds to one GPU sweep in block.gpuHits. Keeping the
// sweep numbers lets the report describe outliers after discovery without
// saving new addresses or assuming that every sweep has its own reading.
type sweepBand struct {
	last                     time.Time
	readings, sweeps, failed int
	words                    int64
	passes                   uint64
}

func (t *reportTimeline) discoverySweep(pass, core int, out []observation) {
	if pass < 0 || pass >= nativePasses || len(out) == 0 || core <= 0 || core >= CoreLimitC || t.lastReading.IsZero() {
		return
	}
	bit := uint64(1) << pass
	for _, b := range t.discoveryTemps {
		if b.passes&bit != 0 {
			return
		}
	}
	b := &t.discoveryTemps[coreBand(core)]
	b.passes |= bit
	if b.last != t.lastReading {
		b.last = t.lastReading
		b.readings++
	}
	b.sweeps++
	var words int64
	for _, o := range out {
		words += int64(o.count)
	}
	b.words += words
	if words > 0 {
		b.failed++
	}
}

func (t *reportTimeline) writeDiscoveryTemperatures(h *bytes.Buffer) {
	bands, sweeps := 0, 0
	for _, b := range t.discoveryTemps {
		if b.sweeps > 0 {
			bands++
			sweeps += b.sweeps
		}
	}
	if bands == 0 {
		return
	}
	printTo(h, `<section class="comparison"><div class="title"><h2>Discovery errors by core temperature</h2><span class="tag">%d / %d GPU sweeps</span></div>`, sweeps, nativePasses)
	h.WriteString(`<div class="scroller" tabindex="0" role="region" aria-label="Discovery sweeps by core temperature"><table><thead><tr><th>GPU core</th><th>Readings used</th><th>Sweeps with errors</th><th>Mean incorrect words per sweep</th></tr></thead><tbody>`)
	for i, label := range coreBandLabels {
		b := t.discoveryTemps[i]
		if b.sweeps == 0 {
			continue
		}
		printTo(h, `<tr><td>%s</td><td>%d</td><td>%d / %d</td><td>%.2f</td></tr>`, label, b.readings, b.failed, b.sweeps, float64(b.words)/float64(b.sweeps))
	}
	h.WriteString(`</tbody></table></div><p>`)
	if bands == 1 {
		h.WriteString(`Only one band sampled. There is no temperature comparison yet. `)
	}
	h.WriteString(`Each completed GPU sweep uses the latest core reading. Several sweeps can share a reading. The average includes sweeps with no errors. Test patterns change between sweeps and memory temperature can differ from core temperature. These counts cannot establish a cause or a safe limit.</p></section>`)
}

// Describe only what discovery observed. Classification never substitutes
// for selection or verification, even if every failed region repeats.
func writeFaultProfile(h *bytes.Buffer, a Stats, ds []*block, p scanPattern) {
	if len(p.bins) == 0 {
		h.WriteString(`<p><strong>No errors in discovery.</strong> Intermittent faults can escape a single sample.</p>`)
		return
	}
	if !a.ScanOnly && !a.Learning {
		_, strong := discoveryAnchor(ds)
		label := "Repeated main group"
		switch {
		case strong < 3:
			label = "Insufficient evidence for the main group"
		case p.outside != 0:
			label = "Repeated main group with outlying errors"
		}
		printTo(h, `<p><strong>%s.</strong> The main group needs three buffers within a span of 13, each failing at least 16 sweeps with at least 32 incorrect words. Found %d.`, label, strong)
		if p.outside > 0 {
			printTo(h, ` Outside the normal range, errors affected %s.`, CountLabel(p.outside, "buffer"))
		}
		h.WriteString(`</p>`)
		return
	}

	var footprint learnedFootprint
	affected, repeated := 0, 0
	edge := false
	for i, d := range ds {
		if d.hits == 0 {
			continue
		}
		footprint.include(i)
		affected++
		if i < edgeGuard || i+edgeGuard >= len(ds) {
			edge = true
		}
		if a.Learning {
			if d.trace.matchesDiscovery(d) && d.trace.repeated() {
				repeated++
			}
		} else if d.hits > 1 {
			// Scan-only records totals, without per-region learning traces.
			repeated++
		}
	}
	if a.ScanOnly {
		label := "Repeated buffer errors"
		switch {
		case repeated == 0:
			label = "Single-sweep errors"
		case repeated < affected:
			label = "Repeated and single-sweep errors"
		}
		printTo(h, `<p><strong>%s.</strong> %d of %d affected buffers failed more than once. Different regions in one buffer can fail on different sweeps.</p>`, label, repeated, affected)
		return
	}

	label := "Repeated errors in one group"
	switch {
	case affected > maxLearnedFaulty || len(p.bins) > maxLearnedRegions || footprint.clusters > maxLearnedClusters:
		label = "Errors too widespread for local learning"
	case repeated == 0:
		label = "Insufficient repeat evidence"
	case repeated < affected:
		label = "Mixed repeat evidence"
	case edge:
		label = "Repeated errors too close to a sample edge"
	case footprint.reservation(a.Model, len(ds)) == 0:
		label = "Repeated errors exceed the reservation budget with margins"
	case footprint.clusters > 1:
		label = "Repeated errors in separate groups"
	}
	printTo(h, `<p><strong>%s.</strong> In %d of %d affected buffers, every failing region met the repeat checks. Found %s by joining overlapping margins of %d buffers on each side in allocation order. This describes discovery alone. Check the session result for verification.</p>`, label, repeated, affected, CountLabel(footprint.clusters, "group"), edgeGuard)
}
