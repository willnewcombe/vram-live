//go:build simulation

package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/willnewcombe/vram-live/internal/worker"
)

func expandedReading(n int) worker.Stats {
	tiles := []byte(strings.Repeat(".", n))
	tiles[4], tiles[7], tiles[10], tiles[58], tiles[n-5] = 'm', 'm', 'm', 's', 'x'
	return worker.Stats{
		Model: "RTX 3090 Ti", TotalMiB: 24576, Session: "20010101-010101.001",
		Stage: "Hold", Round: 2, Sweep: worker.Passes, Pairs: 1, CoreC: 67,
		First: 100, HeldMiB: n * 16, Tiles: string(tiles), Shifted: true,
		Unexpected: 1, Primary: 3, Total: 3, Secondary: 1, LastProbe: "01:02:03",
	}
}

func TestExpandedMapAndTemperatureView(t *testing.T) {
	for n := worker.HeldBlocks + 1; n <= worker.MaxOriginalBlocks; n++ {
		a := expandedReading(n)
		a.QuickBands[1] = worker.TemperatureBand{Checks: 10, Extra: 3}
		d := displayState{Status: update{"unverified", "Stop GPU work."}, Stats: a}
		p := makePanel(d, tabOverview, 0, 0)
		if !p.hasMap || p.tileCount != n || !panelHasText(p, fmt.Sprintf("%d held buffers", n), ink) {
			t.Fatal("wrong map size", n)
		}
		// Hit every drawn allocation using its actual rendered centre.
		count := 0
		for _, s := range p.Shapes {
			if s.X < mapX || s.Y < mapY || s.Y >= 441 {
				continue
			}
			if !inPanel(s.rect) || s.Y+s.H >= 441 || p.hit(s.X+s.W/2, s.Y+s.H/2) != tileHover+count {
				t.Fatal("tile outside map or wrong hover", n, count, s)
			}
			count++
		}
		if count != n || p.hit(mapX+(n%mapColumns)*mapPitchX, mapY+(n/mapColumns)*p.mapPitchY()) != 0 {
			t.Fatal("wrong tile count or phantom hover", n, count)
		}
		for _, idx := range []int{n - 5, n - 1} {
			p = makePanel(d, tabOverview, 0, tileHover+idx)
			if !panelHasText(p, fmt.Sprintf("Buffer %d", a.First+idx), ink) ||
				(idx == n-5 && !panelHasText(p, "Extra error", ink)) {
				t.Fatal("missing hovered allocation", n, idx)
			}
		}
		d.ShowBands = true
		p = makePanel(d, tabOverview, 0, 0)
		if p.hasMap || p.hit(390, 345) != temperatureViewID || !panelHasText(p, "3 / 10   ·   30%", ink) {
			t.Fatal("missing temperature history or map switch", n)
		}
	}
}

func TestExpandedHoldRemainsUnverified(t *testing.T) {
	now := time.Now()
	for _, code := range []string{"unverified", "partial", "held"} {
		c, _ := fixture()
		c.dispatch("start", now)
		c.accept(update{"device-ready", ""}, now)
		c.dispatch("notify-ready", now)
		c.accept(update{"scan", "Round 2"}, now)
		a := expandedReading(worker.HeldBlocks + 1)
		sendReading(c, now, a)
		c.dispatch("tick", now)
		d := c.display(false, true)
		_, body, _, _ := d.hero()
		if c.readyRequested || d.CanNotify || !strings.Contains(body, "2064 MiB") || strings.Contains(body, "teal") {
			t.Fatal("misleading scan progress", c.status, body)
		}
		c.accept(update{code, "Stale success"}, now)
		d = c.display(false, true)
		st, body, number, unit := d.hero()
		if c.status.code != "unverified" || st.heading != "Expanded hold" || st.colour != "amber" ||
			number != "2064" || unit != "MiB held" || !strings.Contains(body, "16 MiB more") ||
			!strings.Contains(d.tipDetail(), "2064 MiB") || !strings.Contains(d.caption(), "stop GPU work") ||
			!strings.Contains(c.notice, "2064 MiB") || !d.CanLearn || !d.CanCheck || c.displayHoldValid() {
			t.Fatal("inconsistent expanded hold", code, st, body, c.notice)
		}
		p := makePanel(d, tabGuide, 0, 0)
		if !panelHasText(p, "Expanded hold", ink) || !panelHasText(p, "stays amber", 0xcbd7e7) {
			t.Fatal("guide lacks warning", code)
		}
		// A later clean recheck cannot promote an expanded hold.
		c.accept(update{"heat-pause", "Stop GPU work."}, now)
		a.Stage, a.HeatPaused, a.CoreC = "Heat pause", true, 80
		sendReading(c, now, a)
		a.Stage, a.CoreC = "Heat recheck", 70
		sendReading(c, now, a)
		d = c.display(false, true)
		_, body, _, _ = d.hero()
		if d.visualCode() != "heat-recheck" || strings.Contains(body, "teal") {
			t.Fatal("misleading heat recheck", body)
		}
		a.Stage, a.HeatPaused, a.Probes = "Hold", false, 1
		sendReading(c, now, a)
		c.accept(update{"held", "Rechecked"}, now)
		if d := c.display(false, true); d.visualCode() != "unverified" || d.Stats.HeldMiB != 2064 {
			t.Fatal("lost expanded hold warning after recheck", d)
		}
	}
}

func TestExpandedHoldCannotChangeInPlace(t *testing.T) {
	now := time.Now()
	for _, n := range []int{worker.HeldBlocks, worker.HeldBlocks + 1, worker.MaxOriginalBlocks} {
		c, _ := fixture()
		c.dispatch("start", now)
		c.accept(update{"scan", "Round 2"}, now)
		a := expandedReading(worker.HeldBlocks + 1)
		sendReading(c, now, a)
		c.accept(update{"unverified", "Stop GPU work."}, now)
		next := expandedReading(n)
		if next.HeldMiB == a.HeldMiB {
			next.First++
		}
		sendReading(c, now, next)
		if !c.task.stopping || c.status.code != "failed" || c.display(false, true).Stats.HeldMiB != 0 {
			t.Fatal("changed range accepted", n)
		}
	}
}
