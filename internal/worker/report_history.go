package worker

import (
	"bytes"
	"html"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Discovery is independent of the selection and all later probes. Only a
// completed, ordered round can describe the full span of observed failures.
func (s *test) writeDiscovery(h *bytes.Buffer, r roundSummary) {
	if r.number != 1 || r.complete == 0 || r.complete != len(r.blocks) {
		return
	}
	var indices []string
	first, last := -1, -1
	for i, d := range r.blocks {
		if !d.validDiscovery() || d.index != i {
			return
		}
		if d.hits != 0 {
			if first < 0 {
				first = i
			}
			last = i
			indices = append(indices, strconv.Itoa(i))
		}
	}
	printTo(h, `<section class="discovery"><div class="title"><h2>Discovery summary</h2><span class="tag">%d sweeps · %.2f GiB</span></div>`, Passes, float64(r.complete*size)/(1024*mib))
	if len(indices) == 0 {
		printTo(h, `<p>No errors appeared in the %d tested buffers. This cannot rule out intermittent faults.</p></section>`, r.complete)
		return
	}
	span := last - first + 1
	printTo(h, `<p class="summary"><strong>%d of %d buffers affected</strong> &nbsp; · &nbsp; First %d &nbsp; · &nbsp; Last %d &nbsp; · &nbsp; Inclusive span <strong>%s (%d MiB)</strong></p>`,
		len(indices), r.complete, first, last, CountLabel(span, "buffer"), span*size/mib)
	if s.selectionFailed {
		writeRefusal(h, r.blocks)
	}
	p := s.selection
	if s.selectionFailed && span > MaxOriginalBlocks-2*edgeGuard {
		printTo(h, `<p><strong class="mismatch">A shifted range needs %d spare buffers at each end.</strong> The limit of %d buffers (%d MiB) leaves room for a span of at most %d buffers.</p>`, edgeGuard, MaxOriginalBlocks, MaxOriginalBlocks*size/mib, MaxOriginalBlocks-2*edgeGuard)
	} else if p.matchesSize(len(s.held)) {
		if p.shifted() {
			original := p.anchor - before
			printTo(h, `<p>Original range <strong>%d to %d</strong> &nbsp; · &nbsp; Adjusted range <strong>%d to %d</strong></p>`, original, original+HeldBlocks-1, p.first, p.last)
			if p.count() > HeldBlocks {
				printTo(h, `<p><strong class="unexpected">Expanded hold</strong> &nbsp; The usual 2 GiB was too small. Allowing %d buffers at each end needed %d buffers (%d MiB), an extra %d MiB. This selection stays unverified even after clean fresh checks. Stop GPU work.</p>`, edgeGuard, p.count(), p.count()*size/mib, (p.count()-HeldBlocks)*size/mib)
			} else {
				h.WriteString(`<p><strong class="unexpected">Shifted hold</strong> &nbsp; VRAM Live moved the selection to include every affected buffer within 2 GiB. Errors outside the two expected patterns keep this session unverified.</p>`)
			}
		} else {
			printTo(h, `<p>Selected range <strong>%d to %d</strong></p>`, p.first, p.last)
		}
	}
	printTo(h, `<p class="indices" tabindex="0"><strong>Affected buffers</strong> &nbsp; <code>%s</code></p>`, strings.Join(indices, ", "))
	h.WriteString(`<p>The span includes any clean buffers in between. These numbers describe allocation order in this scan. They cannot identify a physical chip or address.</p></section>`)
}

// Logs are written by this worker with fixed, comma-free phase/status names.
// A truncated, missing or malformed log must never break the GPU worker. Bound
// the bytes read and rows rendered independently of total session length.
func recentRows(dir, name string, limit int) [][]string {
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return nil
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil
	}
	offset := max(info.Size()-32*1024, int64(0))
	buf := make([]byte, info.Size()-offset)
	n, _ := f.ReadAt(buf, offset)
	lines := strings.Split(string(buf[:n]), "\n")
	if len(lines) < 2 {
		return nil
	}
	lines = lines[:len(lines)-1]
	if offset != 0 {
		lines = lines[1:]
	}
	var rows [][]string
	for _, line := range lines[max(0, len(lines)-limit):] {
		if len(line) > 512 {
			continue
		}
		fields := strings.Split(strings.TrimSuffix(line, "\r"), ",")
		t, err := time.Parse(time.RFC3339, fields[0])
		if err != nil {
			continue
		}
		fields[0] = t.Format("15:04:05")
		rows = append(rows, fields)
	}
	return rows
}

type probeRecord struct {
	stamp, phase                                                            string
	seen, total, matched, bins, core, secondary, memory, unexpected, sweeps int
	words                                                                   int64
}

func recentProbes(dir string) []probeRecord {
	var probes []probeRecord
	for _, a := range recentRows(dir, "monitor.csv", 48) {
		if len(a) < 15 {
			continue
		}
		q := probeRecord{stamp: a[0], phase: a[1]}
		ok := true
		for i, to := range [...]*int{
			2: &q.seen, 3: &q.total, 4: &q.matched, 5: &q.bins, 7: &q.core,
			8: &q.secondary, 10: &q.memory, 11: &q.unexpected, 13: &q.sweeps,
		} {
			if to == nil || i == 10 && a[i] == "N/A" {
				continue
			}
			v, err := strconv.Atoi(a[i])
			if err != nil || v < 0 || v > MaxOriginalBlocks*16 {
				ok = false
				break
			}
			*to = v
		}
		words, err := strconv.ParseInt(a[12], 10, 64)
		if !ok || err != nil || words < 0 || q.core > 150 || q.memory > 150 {
			continue
		}
		q.words = words
		probes = append(probes, q)
	}
	return probes
}

type freshRecord struct {
	stamp, status string
	tested        int
	words         int64
}

func (f freshRecord) failed() bool { return f.words > 0 || strings.HasSuffix(f.status, "mismatch") }

func recentFresh(dir string) []freshRecord {
	var samples []freshRecord
	for _, a := range recentRows(dir, "fresh.csv", 12) {
		if len(a) < 4 {
			continue
		}
		tested, e1 := strconv.Atoi(a[2])
		words, e2 := strconv.ParseInt(a[3], 10, 64)
		if e1 != nil || e2 != nil || tested < 0 || words < 0 {
			continue
		}
		samples = append(samples, freshRecord{a[0], a[1], tested, words})
	}
	return samples
}

func (t *reportTimeline) writeFresh(h *bytes.Buffer, samples []freshRecord, rounds []roundSummary) {
	h.WriteString(`<section><h2>Fresh memory</h2>`)
	verdict := "No completed fresh scan."
	for _, r := range rounds {
		if r.number <= 1 {
			continue
		}
		printTo(h, `<p class="summary">Round %d &nbsp; · &nbsp; %.2f GiB allocated &nbsp; · &nbsp; %d of %d buffers fully checked</p>`, r.number, float64(len(r.blocks)*size)/(1024*mib), r.complete, len(r.blocks))
		switch {
		case r.bad > 0:
			verdict = `<strong class="mismatch">Failed. Fresh allocations returned incorrect data.</strong>`
		case r.complete == len(r.blocks):
			verdict = `<strong class="mem">No errors in the completed fresh scan.</strong>`
		default:
			verdict = "Fresh scan incomplete."
		}
	}
	printTo(h, "<p>%s</p>", verdict)
	if t.freshAttempts > 0 {
		printTo(h, `<p><strong>Additional checks</strong> &nbsp; %d of %d tested fresh memory. %d skipped while busy.</p>`, t.freshTested, t.freshAttempts, t.freshBusy)
		if t.freshTested == 0 {
			h.WriteString(`<p class="unexpected">No fresh memory was tested by these additional checks.</p>`)
		}
	} else if len(samples) == 0 {
		h.WriteString(`<p>No additional idle samples recorded.</p>`)
	}
	if len(samples) > 0 {
		h.WriteString(`<div class="scroller" tabindex="0" role="region" aria-label="Latest idle samples"><table><thead><tr><th>Time</th><th>Idle check</th><th>Tested</th><th>Bad words</th></tr></thead><tbody>`)
		for i := len(samples) - 1; i >= 0; i-- {
			f := samples[i]
			name := ""
			if strings.HasPrefix(f.status, "recheck-") {
				name = "Recheck · "
			}
			wordText := "n/a"
			switch {
			case f.failed():
				name += `<strong class="mismatch">Failed</strong>`
				wordText = strconv.FormatInt(f.words, 10)
			case f.status == "deferred-busy" || f.status == "recheck-deferred-busy":
				name += "Deferred (busy)"
			case (f.status == "sampled" || f.status == "recheck-sampled") && f.tested > 0:
				name += "Sampled"
				wordText = "0"
			default:
				name += "Skipped"
			}
			printTo(h, `<tr><td>%s</td><td>%s</td><td>%d MiB</td><td>%s</td></tr>`, f.stamp, name, f.tested, wordText)
		}
		h.WriteString(`</tbody></table></div><p>Up to 12 recent idle checks, newest first. A zero-size sample gives no evidence. Failures count incorrect words on the first failing sweep.</p>`)
	}
	h.WriteString(`<p>These allocations can reuse physical pages. Even a clean sample leaves other memory untested.</p></section>`)
}

func writeTrends(h *bytes.Buffer, probes []probeRecord) {
	h.WriteString(`<section><div class="title"><h2>Temperature &amp; faults</h2>`)
	if len(probes) == 0 {
		h.WriteString(`</div><p class="empty">No held probe readings available.</p></section>`)
		return
	}
	printTo(h, `<span class="tag">%s</span></div>`, CountLabel(len(probes), "probe"))
	h.WriteString(`<div class="legend"><span><i class="core"></i>GPU core</span><span><i class="mem"></i>Memory</span><span><i class="secondary"></i>Secondary</span><span><i class="extra"></i>Unexpected</span></div>`)
	writeChart(h, probes)
	q := probes[len(probes)-1]
	printTo(h, `<p><strong>Last probe</strong> &nbsp; %d of %d main buffers matched. Failing 1 MiB regions inside the hold &nbsp; <b class="secondary">%d secondary</b> &nbsp; · &nbsp; <b class="unexpected">%d unexpected</b></p>`, q.seen, q.total, q.secondary, q.unexpected)
	h.WriteString(`<p>Each column is one probe, up to the latest 48. Sweep counts and spacing vary.</p>
<details><summary>Probe readings</summary><div class="scroller" tabindex="0" role="region" aria-label="Recent held probes, newest first">
<table><thead><tr><th>Time</th><th>Probe</th><th>Core</th><th>Memory</th><th>Main bins</th><th>Secondary</th><th>Unexpected</th><th>Bad words</th><th>Sweeps</th></tr></thead><tbody>`)
	for i := len(probes) - 1; i >= 0; i-- {
		p := probes[i]
		printTo(h, `<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%d / %d</td><td>%d</td><td>%d</td><td>%d</td><td>%d</td></tr>`, p.stamp, html.EscapeString(p.phase), showTemp(p.core), showTemp(p.memory), p.matched, p.bins, p.secondary, p.unexpected, p.words, p.sweeps)
	}
	h.WriteString(`</tbody></table></div><p>Up to 48 recent probes, newest first. Each bin is 1 MiB. Word counts include repeated reads across sweeps.</p></details></section>`)
}

// Two aligned lanes keep temperature and bin count scales independent. Place
// readings by probe order, with gaps for unavailable sensors, even mid-session.
func writeChart(h *bytes.Buffer, points []probeRecord) {
	n := len(points)
	low, high, peak := 150, 0, 0
	for _, p := range points {
		for _, temp := range []int{p.core, p.memory} {
			if temp > 0 {
				low = min(low, temp)
				high = max(high, temp)
			}
		}
		peak = max(peak, p.secondary, p.unexpected)
	}
	if high == 0 {
		low, high = 0, 100
	}
	low = max(0, (low/10-1)*10)
	high = max(low+20, ((high+10)/10)*10)
	peak = max(4, ((peak+3)/4)*4)
	barWidth := min(16, 440/n/2)
	x := func(i int) int { return 58 + (2*i+1)*488/(2*n) }
	y := func(t int) int { return 120 - (t-low)*96/(high-low) }
	h.WriteString(`<svg class="plot" role="img" aria-label="GPU and memory temperature in degrees Celsius above secondary and unexpected faulty 1 MiB bins. Values follow in Probe readings." viewBox="0 0 560 278">`)
	for _, line := range []struct{ at, label int }{{24, high}, {72, (high + low) / 2}, {120, low}, {166, peak}, {202, peak / 2}, {238, 0}} {
		units := ""
		if line.at <= 120 {
			units = "°"
		}
		printTo(h, `<path class="guide" d="M58 %dh488"/><text x="46" y="%d" text-anchor="end">%d%s</text>`, line.at, line.at+5, line.label, units)
	}
	h.WriteString(`<text x="58" y="154">Failing 1 MiB bins</text>`)
	for _, class := range []string{"core", "mem"} {
		var path bytes.Buffer
		move := "M"
		for i, p := range points {
			t := p.core
			if class == "mem" {
				t = p.memory
			}
			if t <= 0 {
				move = "M"
				continue
			}
			printTo(&path, `%s%d %d`, move, x(i), y(t))
			move = "L"
			printTo(h, `<circle class="%s" cx="%d" cy="%d" r="3" fill="currentColor"/>`, class, x(i), y(t))
		}
		if path.Len() > 0 {
			printTo(h, `<path class="line %s" d="%s"/>`, class, path.String())
		}
	}
	for i, p := range points {
		for j, count := range []int{p.secondary, p.unexpected} {
			if count == 0 {
				continue
			}
			height := max(2, 72*count/peak)
			class := []string{"secondary", "unexpected"}[j]
			printTo(h, `<rect class="%s" x="%d" y="%d" width="%d" height="%d" rx="1" fill="currentColor"/>`, class, x(i)+(j-1)*barWidth, 238-height, barWidth, height)
		}
		if i == 0 || i == n-1 || n >= 5 && i == n/2 {
			printTo(h, `<text x="%d" y="264" text-anchor="middle">%s</text>`, min(x(i), 519), p.stamp)
		}
		printTo(h, `<rect class="target" x="%d" y="14" width="%d" height="226" fill="white" fill-opacity="0"><title>%s · %s · Core %s · Memory %s · Secondary %d · Unexpected %d · %d sweeps</title></rect>`, 58+i*488/n, 488/n, p.stamp, html.EscapeString(p.phase), showTemp(p.core), showTemp(p.memory), p.secondary, p.unexpected, p.sweeps)
	}
	h.WriteString("</svg>")
}

// Keep session-wide facts even after the relevant rows have scrolled out of
// the bounded charts. These counters are observational and never drive the GPU.
type reportTimeline struct {
	discoveryTemps                        [4]sweepBand
	quickPositions                        [MaxOriginalBlocks]bandCounts
	comparisons                           *priorScans
	lastReading                           time.Time
	peakCore, peakMemory                  int
	withExtra, withoutExtra               probeGroup
	firstExtra, peakExtra, lastExtra      extraPoint
	freshAttempts, freshBusy, freshTested int
}

type extraPoint struct {
	at         time.Time
	core, bins int
}

type probeGroup struct {
	count, low, high int
}

func (g *probeGroup) add(core int) {
	g.count++
	if core <= 0 || core > 150 {
		return
	}
	if g.low == 0 || core < g.low {
		g.low = core
	}
	g.high = max(g.high, core)
}

func (g probeGroup) span() string {
	if g.low == g.high {
		return showTemp(g.high)
	}
	return strconv.Itoa(g.low) + " to " + showTemp(g.high)
}

func (t *reportTimeline) reading(now time.Time, core, memory int) {
	t.lastReading = now
	if core <= 150 {
		t.peakCore = max(t.peakCore, core)
	}
	if memory <= 150 {
		t.peakMemory = max(t.peakMemory, memory)
	}
}

func (t *reportTimeline) probe(now time.Time, core, extra int) {
	if extra == 0 {
		t.withoutExtra.add(core)
		return
	}
	t.withExtra.add(core)
	t.lastExtra = extraPoint{now, core, extra}
	if t.withExtra.count == 1 {
		t.firstExtra = t.lastExtra
	}
	if extra > t.peakExtra.bins {
		t.peakExtra = t.lastExtra
	}
}

func (t *reportTimeline) fresh(status string, tested int) {
	t.freshAttempts++
	if strings.TrimPrefix(status, "recheck-") == "deferred-busy" {
		t.freshBusy++
	}
	if tested > 0 {
		t.freshTested++
	}
}

func (t *reportTimeline) writeHistory(h *bytes.Buffer) {
	total := t.withExtra.count + t.withoutExtra.count
	if total == 0 && t.lastReading.IsZero() {
		return
	}
	h.WriteString(`<section class="history"><div class="title"><h2>Session history</h2>`)
	printTo(h, `<span class="tag">%s</span></div>`, CountLabel(total, "held probe"))
	printTo(h, `<p>Highest readings &nbsp; <strong class="core">Core %s</strong> &nbsp; · &nbsp; <strong class="mem">Memory %s</strong></p>`, showTemp(t.peakCore), showTemp(t.peakMemory))
	if total > 0 {
		h.WriteString(`<p>Held probes include verification and periodic checks.</p>`)
	}
	if t.withExtra.count == 0 {
		if total > 0 {
			h.WriteString(`<p>No unexpected regions appeared in the recorded held probes.</p>`)
		}
		h.WriteString(`</section>`)
		return
	}

	h.WriteString(`<div class="events"><dl class="milestones">`)
	for _, e := range []struct {
		label string
		p     extraPoint
	}{{"First extra", t.firstExtra}, {"Peak count", t.peakExtra}, {"Last extra", t.lastExtra}} {
		printTo(h, `<div><dt>%s</dt><dd><strong class="unexpected">%s</strong><span>%s core</span><span>%s</span></dd></div>`, e.label, CountLabel(e.p.bins, "region"), showTemp(e.p.core), e.p.at.Format("02 Jan 15:04:05"))
	}
	h.WriteString(`</dl><div>`)
	printTo(h, `<p><strong>Core with extra errors</strong> &nbsp; %s · %s</p>`, t.withExtra.span(), CountLabel(t.withExtra.count, "probe"))
	if t.withoutExtra.count > 0 {
		printTo(h, `<p><strong>Core without extra errors</strong> &nbsp; %s · %s</p>`, t.withoutExtra.span(), CountLabel(t.withoutExtra.count, "probe"))
	} else {
		h.WriteString(`<p>Every held probe recorded extra errors.</p>`)
	}
	h.WriteString(`<p>Each extra region is an unexpected 1 MiB area inside the hold. Counts are per probe. Core readings at probe completion cannot establish a thermal cause.</p></div></div></section>`)
}

// Explain every outlier, including weak hits too far apart for a shift.
// The selection decision itself is made solely by derivePlan and fitPlan.
func writeRefusal(h *bytes.Buffer, ds []*block) {
	anchor, strong := discoveryAnchor(ds)
	if strong < 3 {
		printTo(h, `<p><strong class="unexpected">Insufficient repeat evidence</strong> &nbsp; %d of 3 required strong buffers in the first 13-buffer group. A strong buffer fails at least 16 checks with at least 32 incorrect words.</p>`, strong)
		return
	}
	lo, hi := anchor-before, anchor-before+HeldBlocks-1
	if lo < 0 || hi >= len(ds) {
		h.WriteString(`<p>The normal window extends beyond the tested memory. Both margins must fit in this scan.</p>`)
	}
	var rows bytes.Buffer
	count := 0
	for i, d := range ds {
		if d.hits == 0 || i >= lo && i <= hi {
			continue
		}
		count++
		reason := "Repeated strongly"
		if isolated(ds, i) {
			reason = "Isolated, insufficient repeats"
		} else if !d.strong() {
			reason = "Next to a strong failure"
		}
		printTo(&rows, `<tr><td>%d</td><td>%+d</td><td>%d / %d</td><td>%d</td><td>%s</td></tr>`, i, i-anchor, d.hits, d.checks, d.errors, reason)
	}
	if count == 0 {
		return
	}
	printTo(h, `<p><strong class="unexpected">%s outside the normal range</strong> &nbsp; The main group starts at buffer %d. A shift needs strong evidence for every outlying buffer or its immediate neighbour.</p>`, CountLabel(count, "buffer"), anchor)
	h.WriteString(`<div class="scroller" tabindex="0" role="region" aria-label="All errors beyond the planned hold"><table><thead><tr><th>Buffer</th><th>Offset</th><th>Checks failed</th><th>Incorrect words</th><th>Evidence</th></tr></thead><tbody>`)
	h.Write(rows.Bytes())
	h.WriteString(`</tbody></table></div><p>Strong evidence requires at least 16 failing checks and 32 incorrect words. Even a single isolated error blocks selection. A later quiet scan cannot rule out intermittent faults.</p>`)
}
