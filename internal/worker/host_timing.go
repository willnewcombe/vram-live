package worker

import (
	"bytes"
	"fmt"
	"time"
)

type hostTiming struct {
	fill, write, wait, read, compare, total time.Duration
}

// The collected values cover completed CPU passes of the initial scan.
// Report them locally even when the run ended before a full comparison.
func (s *test) writeTimings(h *bytes.Buffer) {
	if s.hostPasses[0][0].total == 0 {
		return
	}
	h.WriteString(`<section><h2>CPU pass timings</h2><p>Elapsed seconds for completed passes of this scan. Generation includes rebuilding the expected data. Transfers include any driver waits. Totals also include sensor and progress checks.</p><div class="scroller" tabindex="0" role="region" aria-label="CPU timing breakdown"><table><thead><tr><th>Round / pass</th><th>Generate</th><th>Write</th><th>Wait</th><th>Read</th><th>Compare</th><th>Total</th></tr></thead><tbody>`)
	for i, r := range s.hostPasses {
		for j, p := range r {
			if p.total > 0 {
				fmt.Fprintf(h, `<tr><td>%d / %d</td><td>%.2f</td><td>%.2f</td><td>%.2f</td><td>%.2f</td><td>%.2f</td><td>%.2f</td></tr>`, i+1, j+1, p.fill.Seconds(), p.write.Seconds(), p.wait.Seconds(), p.read.Seconds(), p.compare.Seconds(), p.total.Seconds())
			}
		}
	}
	h.WriteString(`</tbody></table></div></section>`)
}
