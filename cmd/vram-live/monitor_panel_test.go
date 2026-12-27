//go:build simulation

package main

import (
	"strings"
	"testing"

	"github.com/willnewcombe/vram-live/internal/worker"
)

func TestMonitorChartAndAge(t *testing.T) {
	c, _ := activeHold(false)
	d := c.display(false, true)
	d.Stats.LastFreshUnix, d.Stats.LastFreshMiB, d.Stats.LastProbeUnix, d.Stats.FreshDeferred = 1000, 1024, 13212, true
	d.Stats.QuickBands[2] = worker.TemperatureBand{Checks: 20, Extra: 5}
	var p panel
	p.checkTimes(d.Stats, 13240)
	for _, v := range []string{"3h 24m ago", "28s ago", "Waiting for idle"} {
		found := false
		for _, l := range p.Labels {
			found = found || strings.Contains(l.Text, v)
		}
		if !found {
			t.Fatal("missing", v, p.Labels)
		}
	}
	if checkAge(1000, 1001) != "time unknown" || checkAge(86401, 1) != "1d 0h" {
		t.Fatal("clock gap")
	}
	p = makePanel(d, tabOverview, 0, 0)
	if !p.hasMap || p.hit(390, 345) != temperatureViewID {
		t.Fatal("missing graph control")
	}
	d.ShowBands = true
	p = makePanel(d, tabOverview, temperatureViewID, 0)
	if p.hasMap || p.hit(390, 345) != temperatureViewID || p.hit(44, 376) != 0 || !panelHasText(p, "5 / 20   ·   25%", ink) {
		t.Fatal("chart not interactive")
	}
	for _, l := range p.Labels {
		if !inPanel(l.rect) {
			t.Fatal(l)
		}
	}
	d.Status.code = "failed"
	if d.canShowBands() {
		t.Fatal("stale history after failure")
	}
	c, _ = activeHold(true)
	if c.display(false, true).canShowBands() {
		t.Fatal("learned mode has no quick checks")
	}
}
