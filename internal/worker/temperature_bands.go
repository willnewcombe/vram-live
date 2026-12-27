package worker

import (
	"bytes"
	"time"
)

// Temperature bands describe the observations in one session only. They
// have no role in deciding whether to keep a hold or when to pause a test.
type TemperatureBand struct {
	Checks, Extra int
}

func (a Stats) validBands() bool {
	for _, b := range a.QuickBands {
		if b.Checks < 0 || b.Checks > 10000000 || b.Extra < 0 || b.Extra > b.Checks ||
			b.Checks > 0 && (a.ScanOnly || a.Learning || a.Pairs < 1 || a.HeldMiB != HeldBlocks*16) {
			return false
		}
	}
	return true
}

func (a *Stats) recordQuickCheck(core, unexpected int) {
	if core <= 0 || core >= HoldLimitC {
		return
	}
	i := 0
	for _, limit := range [...]int{65, 70, 75} {
		if core >= limit {
			i++
		}
	}
	b := &a.QuickBands[i]
	b.Checks++
	if unexpected > 0 {
		b.Extra++
	}
}

// Separate initial verification and recovery from quick checks. An
// interrupted check must not count as a completed observation.
func (a Stats) writeBands(h *bytes.Buffer) {
	n := 0
	for _, b := range a.QuickBands {
		n += b.Checks
	}
	if n == 0 {
		return
	}
	printTo(h, `<section><div class="title"><h2>Extra faults by core temperature</h2><span class="tag">%s</span></div><p>Share of quick checks with unexpected errors inside the reservation. The main and predicted second patterns are excluded.</p><div class="bands">`, CountLabel(n, "check"))
	for i, label := range [...]string{"Below 65 °C", "65–69 °C", "70–74 °C", "75 °C and up"} {
		b := a.QuickBands[i]
		printTo(h, `<div><span>%s</span>`, label)
		if b.Checks == 0 {
			h.WriteString(`<span class="bar empty"></span><span>No checks</span></div>`)
			continue
		}
		rate := float64(b.Extra) * 100 / float64(b.Checks)
		printTo(h, `<span class="bar"><i style="width:%.2f%%"></i></span><span><strong>%d / %d</strong> · %.0f%%</span></div>`, rate, b.Extra, b.Checks, rate)
	}
	h.WriteString(`</div><p>All quick checks in this session, grouped by core reading at completion. Workload and temperature can change together. These bands do not establish a cause or a safe limit.</p></section>`)
}

func (s *test) writeCheckTimes(h *bytes.Buffer) {
	a := s.telemetry
	if a.LastProbeUnix == 0 && a.LastFreshUnix == 0 && a.HeatPauseUnix == 0 && !a.FreshDeferred {
		return
	}
	stamp := func(at int64) string { return time.Unix(at, 0).Format("02 Jan 15:04:05") }
	if a.LastProbeUnix > 0 {
		printTo(h, `<p>Last completed check inside the reservation &nbsp; <strong>%s</strong></p>`, stamp(a.LastProbeUnix))
	}
	if a.LastFreshUnix > 0 {
		printTo(h, `<p>Last successful fresh follow-up &nbsp; <strong>%s · %d MiB</strong></p>`, stamp(a.LastFreshUnix), a.LastFreshMiB)
	} else if s.verifications > 0 {
		h.WriteString(`<p>No successful fresh follow-up yet. See Fresh memory for the initial scan.</p>`)
	}
	if s.live && a.HeatPaused && a.HeatPauseUnix > 0 {
		printTo(h, `<p>Heat pause began at %s. Testing is suspended until the cooling checks pass.</p>`, stamp(a.HeatPauseUnix))
	}
	if s.live && a.FreshDeferred {
		h.WriteString(`<p>A fresh sample is waiting for idle conditions. Deferred attempts give no new evidence.</p>`)
	}
}
