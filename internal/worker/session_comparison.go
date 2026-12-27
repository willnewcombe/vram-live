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
	rows []comparisonRow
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
	learn, scan := strings.HasPrefix(label, "Learn &amp; hold"), strings.HasPrefix(label, "Scan only")
	return learn == a.Learning && scan == a.ScanOnly && (learn || scan || a.Model == holdModel)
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
	current := filepath.Base(dir)
	if !ValidSessionName(current) || architecture(a.Model) == 0 {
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
	for k := 0; k < min(24, len(names)) && len(out.rows) < 8; k++ {
		name := names[len(names)-1-k]
		stamp, e := time.Parse("20060102-150405.000", name)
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
		row := comparisonRow{stamp: stamp.Format("02 Jan 2006 15:04"), total: len(p.bins), outside: p.outside}
		for b := range p.bins {
			if now.bins[b] {
				row.shared++
			}
		}
		out.rows = append(out.rows, row)
	}
	return out
}

const blockColumns = "round,index,checked,failed,incorrect_words,xor_hex,one_MiB_bins_hex,selected,role"

func (s *test) writeComparisons(h *bytes.Buffer, rounds []roundSummary) {
	if len(rounds) == 0 || rounds[0].number != 1 || rounds[0].complete != len(rounds[0].blocks) || architecture(s.telemetry.Model) == 0 {
		return
	}
	a := s.telemetry
	original := !a.ScanOnly && !a.Learning
	now, ok := patternOf(rounds[0].blocks, original)
	if !ok {
		return
	}
	if s.timeline.comparisons == nil {
		s.timeline.comparisons = compareHistory(s.dir, a, now, rounds[0].complete)
	}
	rows := s.timeline.comparisons.rows
	printTo(h, `<section class="comparison"><div class="title"><h2>Compare discovery scans</h2><span class="tag">%.2f GiB sampled</span></div>`, float64(rounds[0].complete)/64)
	printTo(h, `<p>Current discovery &nbsp; <strong>%s</strong> with errors. Comparing local scans with the same GPU model, mode and sample size.</p>`, CountLabel(len(now.bins), "1 MiB region"))
	if len(rows) == 0 {
		h.WriteString(`<p>No matching earlier scan found in recent results folders. Keep the local session folders to compare future scans.</p></section>`)
		return
	}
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
		case r.total == r.shared && len(now.bins) == r.shared:
			label = "Same pattern"
		}
		if r.outside > 0 {
			label += " · " + CountLabel(r.outside, "buffer") + " outside normal range"
		}
		printTo(h, `<tr><td>%s</td><td>%d</td><td>%d</td><td>%d</td><td>%d</td><td>%s</td></tr>`, r.stamp, r.total, r.shared, r.total-r.shared, len(now.bins)-r.shared, label)
	}
	h.WriteString(`</tbody></table></div><p>Up to eight earlier completed discoveries. Counts compare relative positions of failing 1 MiB regions, aligned on the first failure`)
	if original {
		h.WriteString(` in the main cluster when present, otherwise the first failure in the scan`)
	}
	h.WriteString(`. A change in alignment can change overlap. Buffers can move, and a matching model may be a different card. Old results never choose memory or clear a warning.</p></section>`)
}
