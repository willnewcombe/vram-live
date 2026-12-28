package worker

import (
	"bufio"
	"bytes"
	"io"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// This code runs only while writing a local report. Keep a bounded summary
// for this report, never a second source of evidence for the GPU worker.
type scanPattern struct {
	bins    map[int]bool
	outside int
}

func patternOf(ds []*block, original bool) (scanPattern, bool) {
	var p scanPattern
	if len(ds) == 0 || len(ds) > maxBlocks {
		return p, false
	}
	first := -1
	for i, d := range ds {
		if !d.validDiscovery() || d.index != i {
			return p, false
		}
		if d.bins != 0 && first < 0 {
			first = i*16 + bits.TrailingZeros32(d.bins)
		}
	}
	anchor, strong := discoveryAnchor(ds)
	p.bins = map[int]bool{}
	if original && strong >= 3 {
		first = anchor*16 + bits.TrailingZeros32(ds[anchor].bins)
	}
	for i, d := range ds {
		if d.hits == 0 {
			continue
		}
		if original && strong >= 3 && (i < anchor-before || i >= anchor-before+HeldBlocks) {
			p.outside++
		}
		for m := d.bins; m != 0; m &= m - 1 {
			p.bins[i*16+bits.TrailingZeros32(m)-first] = true
		}
	}
	return p, true
}

type comparisonRow struct {
	stamp                  string
	total, shared, outside int
}
type priorScans struct {
	rows                              []comparisonRow
	samples, clean, exact, containing int
	days, exactDays, seen, repeated   int
}

// Read only recognisable local folders, never archives, links or unfinished
// lines. Historical data is optional. A bad report cannot stop a live hold.
func historyFile(path string) *os.File {
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() {
		return nil
	}
	f, e := os.Open(path)
	if e != nil {
		return nil
	}
	if opened, e := f.Stat(); e != nil || !os.SameFile(info, opened) {
		f.Close()
		return nil
	}
	return f
}

func sameMode(dir string, a Stats) bool {
	f := historyFile(filepath.Join(dir, "Report.html"))
	if f == nil {
		return false
	}
	defer f.Close()
	page, e := io.ReadAll(io.LimitReader(f, 48*1024))
	if e != nil || !bytes.HasPrefix(page, []byte("<!doctype html>")) {
		return false
	}
	_, body, ok := strings.Cut(string(page), "</style></head><body>")
	if !ok {
		return false
	}
	header, main, ok := strings.Cut(body, "</header>")
	if !ok || !strings.Contains(header, "</b>"+a.Model+" &nbsp; / &nbsp; Started ") {
		return false
	}
	_, after, ok := strings.Cut(main, `<div class="label">`)
	if !ok {
		return false
	}
	label, _, ok := strings.Cut(after, "</div>")
	if !ok || label == "" {
		return false
	}
	switch {
	case a.Learning && !a.ScanOnly:
		return strings.HasPrefix(label, "Learn &amp; hold")
	case a.ScanOnly && !a.Learning:
		return strings.HasPrefix(label, "Scan only")
	case !a.Learning && !a.ScanOnly && a.Model == holdModel:
		// Historical dedicated reports label their state instead of the
		// mode. Reject unrecognised modes even on the same GPU model.
		state, _, _ := strings.Cut(label, " · ")
		switch state {
		case "Verifying", "Stopped", "Failed", "No active hold", "Unverified", "Degraded", "Temperature warning", "Active":
			return true
		}
	}
	return false
}

// Require the same fully checked discovery size. An early cancellation or
// damaged CSV must not appear as fewer errors in a historical comparison.
func readPattern(dir string, a Stats, n int) (scanPattern, bool) {
	var empty scanPattern
	if !sameMode(dir, a) {
		return empty, false
	}
	f := historyFile(filepath.Join(dir, "blocks.csv"))
	if f == nil {
		return empty, false
	}
	defer f.Close()
	r := bufio.NewReaderSize(io.LimitReader(f, 256*1024), 512)
	line, e := r.ReadSlice('\n')
	if e != nil || strings.TrimSpace(string(line)) != blockColumns {
		return empty, false
	}
	ds := make([]*block, 0, n)
	for i := 0; i < n; i++ {
		line, e = r.ReadSlice('\n')
		if e != nil {
			return empty, false
		}
		v := strings.Split(strings.TrimSpace(string(line)), ",")
		if len(v) != 9 || v[0] != "1" || v[1] != strconv.Itoa(i) || v[2] != strconv.Itoa(Passes) {
			return empty, false
		}
		hits, e1 := strconv.Atoi(v[3])
		words, e2 := strconv.ParseInt(v[4], 10, 64)
		mask, e3 := strconv.ParseUint(v[5], 16, 32)
		bins, e4 := strconv.ParseUint(v[6], 16, 16)
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil {
			return empty, false
		}
		ds = append(ds, &block{round: 1, index: i, checks: Passes, hits: hits, errors: words, mask: uint32(mask), bins: uint32(bins)})
	}
	line, e = r.ReadSlice('\n')
	if e != io.EOF || len(line) != 0 {
		// An extended test replaces the second half of blocks.csv with
		// the latest verification round. The discovery must still end here.
		fields := strings.Split(string(line), ",")
		round, err := strconv.Atoi(fields[0])
		if e != nil || len(fields) != 9 || err != nil || round < 2 || fields[1] != "0" {
			return empty, false
		}
	}
	return patternOf(ds, !a.Learning && !a.ScanOnly)
}

func compareHistory(dir string, a Stats, now scanPattern, n int) *priorScans {
	out := &priorScans{}
	const sessionLayout = "20060102-150405.000"
	current := filepath.Base(dir)
	if _, err := time.Parse(sessionLayout, current); err != nil || !ValidSessionName(current) || architecture(a.Model) == 0 {
		return out
	}
	parent := filepath.Dir(dir)
	f, e := os.Open(parent)
	if e != nil {
		return out
	}
	entries, _ := f.ReadDir(4096)
	f.Close()
	var names []string
	for _, item := range entries {
		if item.IsDir() && item.Type()&os.ModeSymlink == 0 && ValidSessionName(item.Name()) && item.Name() < current {
			names = append(names, item.Name())
		}
	}
	slices.Sort(names)
	// One bit per distinct date among at most 24 older folders. Bit zero
	// represents earlier scans today. Drop all offsets after summarising.
	lastDate, lastExactDate := current[:8], current[:8]
	seenOn := make(map[int]uint32)
	for k := 0; k < min(24, len(names)); k++ {
		name := names[len(names)-1-k]
		stamp, e := time.Parse(sessionLayout, name)
		if e != nil {
			continue
		}
		folder := filepath.Join(parent, name)
		if info, e := os.Lstat(folder); e != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		p, ok := readPattern(folder, a, n)
		if !ok {
			continue
		}
		date := name[:8]
		if date != lastDate {
			out.days++
			lastDate = date
		}
		out.samples++
		row := comparisonRow{stamp: stamp.Format("02 Jan 2006 15:04"), total: len(p.bins), outside: p.outside}
		for b := range p.bins {
			if now.bins[b] {
				row.shared++
				if b != 0 { // Alignment forces the anchor to match.
					seenOn[b] |= 1 << out.days
				}
			}
		}
		if row.total == 0 {
			out.clean++
		} else if row.shared > 0 && row.shared == len(now.bins) {
			out.containing++
			if row.total == row.shared {
				out.exact++
				if date != lastExactDate {
					out.exactDays++
					lastExactDate = date
				}
			}
		}
		if len(out.rows) < 8 {
			out.rows = append(out.rows, row)
		}
	}
	out.seen = len(seenOn)
	for _, dates := range seenOn {
		if bits.OnesCount32(dates>>1) >= 2 {
			out.repeated++
		}
	}
	return out
}

const blockColumns = "round,index,checked,failed,incorrect_words,xor_hex,one_MiB_bins_hex,selected,role"

func (p *priorScans) writeRecurrence(h *bytes.Buffer, regions int) {
	printTo(h, `<p><strong>%s</strong> · %s before the current date · %s without errors</p>`, CountLabel(p.samples, "comparable scan"), CountLabel(p.days, "distinct date"), CountLabel(p.clean, "scan"))
	switch regions {
	case 0:
		if p.samples != p.clean {
			printTo(h, `<p>Errors appeared in %d of %d earlier scans. This clear sample cannot rule them out.</p>`, p.samples-p.clean, p.samples)
		}
	case 1:
		printTo(h, `<p>Exactly one region failed in %d of %d earlier scans. A single region always aligns with the first failure, so there is no spacing to compare.</p>`, p.exact, p.samples)
	default:
		h.WriteString(`<p>Matches compare only the spacing of failing 1 MiB regions. The same spacing can occur at different error rates and in different physical memory.</p>`)
		printTo(h, `<p><strong>Same relative pattern in %d of %d earlier scans.</strong>`, p.exact, p.samples)
		if p.days > 0 {
			printTo(h, ` An exact match appeared on %d of %d earlier dates.`, p.exactDays, p.days)
		}
		if p.containing > p.exact {
			printTo(h, ` Another %s contained every current position plus other errors.`, CountLabel(p.containing-p.exact, "scan"))
		}
		h.WriteString(`</p>`)
		printTo(h, `<p>Excluding the first aligned failure, %d of %d current positions appeared before.`, p.seen, regions-1)
		if p.days >= 2 {
			printTo(h, ` %d of %d appeared on at least two earlier dates. Each date counts once, even with several scans.`, p.repeated, regions-1)
		} else {
			h.WriteString(` At least two earlier dates are needed to assess recurrence across days.`)
		}
		h.WriteString(`</p>`)
	}
}

func (s *test) writeComparisons(h *bytes.Buffer, rounds []roundSummary) {
	a := s.telemetry
	if s.finishedWithoutHold {
		a.Learning, a.ScanOnly = true, false
	}
	if architecture(a.Model) == 0 {
		return
	}
	original := !a.ScanOnly && !a.Learning
	s.timeline.writeDiscoveryTemperatures(h)
	var now scanPattern
	var ok bool
	if len(rounds) > 0 && rounds[0].number == 1 && rounds[0].complete == len(rounds[0].blocks) {
		now, ok = patternOf(rounds[0].blocks, original)
	}
	if !ok {
		h.WriteString(`<section class="comparison"><h2>Discovery pattern inconclusive</h2><p>There is no complete, consistent discovery sample. Classification and comparison require every buffer to finish all checks.</p></section>`)
		return
	}
	if original {
		s.timeline.writeDiscoveryPositions(h, rounds[0].blocks)
	}
	if s.timeline.comparisons == nil {
		s.timeline.comparisons = compareHistory(s.dir, a, now, rounds[0].complete)
	}
	rows := s.timeline.comparisons.rows
	printTo(h, `<section class="comparison"><div class="title"><h2>Compare discovery scans</h2><span class="tag">%.2f GiB sampled</span></div>`, float64(rounds[0].complete)/64)
	writeFaultProfile(h, a, rounds[0].blocks, now)
	printTo(h, `<p>Current discovery &nbsp; <strong>%s</strong> with errors. Comparing local scans with the same GPU model, mode and sample size.</p>`, CountLabel(len(now.bins), "1 MiB region"))
	if len(rows) == 0 {
		h.WriteString(`<p>No matching earlier scan found in recent results folders. Keep the local session folders to compare future scans.</p></section>`)
		return
	}
	s.timeline.comparisons.writeRecurrence(h, len(now.bins))
	h.WriteString(`<div class="scroller" tabindex="0" role="region" aria-label="Previous discovery scans"><table><thead><tr><th>Earlier scan</th><th>Regions then</th><th>In both</th><th>Earlier only</th><th>Current only</th><th>Comparison</th></tr></thead><tbody>`)
	for _, r := range rows {
		label := "Different pattern"
		switch {
		case len(now.bins) == 0 && r.total == 0:
			label = "Both samples clean"
		case r.total == 0:
			label = "Earlier sample clean"
		case len(now.bins) == 0:
			label = "Current sample clean"
		case r.total == 1 && len(now.bins) == 1:
			label = "One region each"
		case r.total == r.shared && len(now.bins) == r.shared:
			label = "Same pattern"
		}
		if r.outside > 0 {
			label += " · " + CountLabel(r.outside, "buffer") + " outside normal range"
		}
		printTo(h, `<tr><td>%s</td><td>%d</td><td>%d</td><td>%d</td><td>%d</td><td>%s</td></tr>`, r.stamp, r.total, r.shared, r.total-r.shared, len(now.bins)-r.shared, label)
	}
	h.WriteString(`</tbody></table></div><p>Summary from up to 24 recent local folders. The table shows up to eight comparable scans. Counts compare relative positions of failing 1 MiB regions, aligned on the first failure`)
	if original {
		h.WriteString(` in the main cluster when present, otherwise the first failure in the scan`)
	}
	h.WriteString(`. The table counts the aligned region in both samples whenever both have errors. A change in alignment can change overlap. Buffers can move, and a matching model may be a different card. Old results never choose memory or clear a warning.</p></section>`)
}
