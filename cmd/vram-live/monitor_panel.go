package main

import (
	"fmt"
	"time"

	"github.com/willnewcombe/vram-live/internal/worker"
)

const temperatureViewID = 106

func (d displayState) canShowBands() bool {
	a := d.Stats
	return !a.ScanOnly && !a.Learning && a.HeldMiB == worker.HeldBlocks*16 && a.Pairs > 0 && monitoring(d.Status.code)
}

// Times are local presentation only. No estimate or old check drives status.
func checkAge(now, stamp int64) string {
	if stamp <= 0 || now < stamp {
		return "time unknown"
	}
	s := now - stamp
	switch {
	case s < 60:
		return fmt.Sprintf("%ds", s)
	case s < 3600:
		return fmt.Sprintf("%dm %02ds", s/60, s%60)
	case s < 86400:
		return fmt.Sprintf("%dh %02dm", s/3600, s/60%60)
	default:
		return fmt.Sprintf("%dd %dh", s/86400, s/3600%24)
	}
}

func (p *panel) checkTimes(a worker.Stats, now int64) {
	held := "Held check   ·   pending"
	if a.LastProbeUnix > 0 && a.LastProbeUnix <= now {
		held = "Held check   ·   " + checkAge(now, a.LastProbeUnix) + " ago"
	} else if a.LastProbe != "" {
		held = "Held check   ·   " + a.LastProbe
	}
	fresh := "Fresh follow-up   ·   none yet"
	if a.LastFreshUnix > 0 && a.LastFreshUnix <= now {
		fresh = fmt.Sprintf("Fresh %d MiB   ·   %s ago", a.LastFreshMiB, checkAge(now, a.LastFreshUnix))
	}
	p.text(22, 484, 268, 20, 13, 500, ink, left, held)
	p.text(22, 505, 286, 20, 13, 500, ink, left, fresh)
	detail := worker.CountLabel(a.Probes, "probe")
	if a.HeatPauses > 0 {
		detail = worker.CountLabel(a.HeatPauses, "heat pause")
	}
	if a.HeatPaused && a.HeatPauseUnix > 0 {
		detail = fmt.Sprintf("Pause %d   ·   %s", a.HeatPauses, checkAge(now, a.HeatPauseUnix))
	}
	p.text(293, 484, 209, 20, 13, 500, muted, right, detail)
	state, colour := "Idle sampling", muted
	switch {
	case a.HeatPaused:
		state, colour = "Waiting for cooling", amber
	case a.Stage == "Fresh sample":
		state, colour = "Checking fresh memory", blue
	case a.Pending:
		state, colour = "Idle recheck pending", amber
	case a.FreshDeferred:
		state, colour = "Waiting for idle", blue
	}
	p.text(307, 505, 195, 20, 13, 500, colour, right, state)
}

func (p *panel) viewSwitch(label string) {
	bg := soft
	if p.hover == temperatureViewID {
		bg = 0x304864
	}
	p.target(temperatureViewID, 365, 330, 122, 29)
	p.box(365, 330, 122, 29, 8, bg)
	p.text(366, 330, 120, 29, 13, 600, blue, centre, label)
}

func (p *panel) bandChart(a worker.Stats) {
	p.text(39, 333, 310, 24, 16, 600, ink, left, "Quick checks with extra faults")
	p.viewSwitch("Buffer map")
	for i, name := range [...]string{"Below 65 °C", "65–69 °C", "70–74 °C", "75 °C and up"} {
		b := a.QuickBands[i]
		y := 363 + i*23
		p.text(40, y, 90, 22, 13, 500, muted, left, name)
		p.box(136, y+7, 202, 8, 4, stroke)
		label, c := "No checks", dim
		if b.Checks > 0 {
			rate := float64(b.Extra) / float64(b.Checks)
			label = fmt.Sprintf("%d / %d   ·   %.0f%%", b.Extra, b.Checks, rate*100)
			c = ink
			if b.Extra > 0 {
				p.box(136, y+7, max(2, int(rate*202+0.5)), 8, 4, amber)
			}
		}
		p.text(341, y, 144, 22, 13, 500, c, right, label)
	}
	p.text(40, 456, 445, 20, 12, 400, muted, left, "Core reading at check end. Workload can also affect errors.")
}

func (p *panel) monitoringFooter(d displayState) {
	now := d.CheckClock
	if now == 0 {
		now = time.Now().Unix()
	}
	p.checkTimes(d.Stats, now)
	p.holdActions(d)
}
