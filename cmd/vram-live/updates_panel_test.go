//go:build simulation

package main

import (
	"strings"
	"testing"

	"github.com/willnewcombe/vram-live/internal/updater"
	"github.com/willnewcombe/vram-live/internal/worker"
)

func TestUpdatesPanelActions(t *testing.T) {
	const newer = "v3.10.0-beta.1"
	for _, tc := range []struct {
		name                string
		view                updateView
		canToggle, canCheck bool
		action, traySuffix  string
	}{
		{"manual", updateView{}, true, true, "", ""},
		{"automatic", updateView{Auto: true}, true, true, "", ""},
		{"checking manually", updateView{Busy: true}, false, false, "", ""},
		{"checking automatically", updateView{Auto: true, Busy: true}, true, false, "", ""},
		{"available", updateView{Available: true, Version: newer}, true, true, "Download for next launch", "New version available"},
		{"downloading", updateView{Busy: true, Available: true, Version: newer}, false, false, "", ""},
		{"manual cancel", updateView{Ready: true, Available: true, Version: newer}, true, false, "Cancel update", "Ready for next launch"},
		{"automatic cancel", updateView{Auto: true, Ready: true, Version: newer}, true, false, "", "Ready for next launch"},
		{"blocked", updateView{Blocked: true, Available: true, Version: newer}, false, true, "", "New version available"},
		{"blocked but queued", updateView{Blocked: true, Ready: true, Version: newer}, false, false, "Cancel update", "Ready for next launch"},
		{"failed", updateView{Failed: true, Version: newer}, true, true, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := tc.view
			u.Detail = "Sample status for the current update."
			p := makePanel(displayState{Updates: u}, tabUpdates, toggleUpdatesID, checkUpdatesID)
			want := map[int]bool{
				tabOverview: true, tabControls: true, tabGuide: true, tabUpdates: true,
				guideBack: true, updateReleasesID: true, toggleUpdatesID: tc.canToggle,
				checkUpdatesID: tc.canCheck, installUpdatesID: tc.action != "",
			}
			for _, a := range p.Actions {
				if !want[a.ID] || p.hit(a.X+a.W/2, a.Y+a.H/2) != a.ID {
					t.Fatalf("unexpected, repeated or unreachable action %+v", a)
				}
				delete(want, a.ID)
				if a.ID == installUpdatesID && !panelHasText(p, tc.action, ink) {
					t.Fatal("wrong update action", p.Labels)
				}
			}
			for id, required := range want {
				if required {
					t.Fatalf("missing action %d", id)
				}
			}
			hint := "24 hours"
			if u.Blocked {
				hint = "cannot install"
			}
			if !panelHasText(p, updater.CurrentTag, muted) || !panelHasText(p, u.Detail, 0xcbd7e7) ||
				!panelHasText(p, "Release notes", ink) || !panelHasText(p, "unsigned", muted) ||
				!panelHasText(p, hint, muted) || !panelHasText(p, "GitHub", muted) {
				t.Fatal("missing update details")
			}
			if u.Ready && u.Auto && !panelHasText(p, "Turn off Automatic updates", ink) {
				t.Fatal("no instructions for cancelling automatic download")
			}
			if u.badge() != (tc.traySuffix != "") || !strings.HasSuffix(u.trayLabel(), tc.traySuffix) {
				t.Fatal("stale update notification", u.trayLabel())
			}
		})
	}
}

func TestUpdatesLeaveGPUStatusIntact(t *testing.T) {
	for _, stats := range []worker.Stats{
		{}, {Model: "RTX 3090 Ti", HeldMiB: 2048},
		{ScanOnly: true, Model: "RTX 4070 Ti SUPER"}, learnedSnapshot(),
	} {
		c := controller{stats: stats, status: update{"scan", "Testing"}}
		d := c.display(false, false)
		d.Hot = true
		before := d.stateStyle()
		d.Updates = updateView{Ready: true, Version: "v3.10.0-beta.1"}
		p := makePanel(d, tabUpdates, tabUpdates, 0)
		if d.stateStyle() != before || !panelHasText(p, "Stop GPU work", amber) || !panelHasText(p, "Ready for next launch", ink) {
			t.Fatal("lost a thermal warning or changed the GPU verdict")
		}
		var count int
		for _, item := range c.menuItems(d, false) {
			if item.ID == tabUpdates {
				count++
				if item.Disabled || item.Text != d.Updates.trayLabel() {
					t.Fatal("missing ready indicator")
				}
			}
		}
		if count != 1 {
			t.Fatal("expected a single tray shortcut")
		}
	}
}

// A pending update can be ready before the card is cool enough for a recheck.
// The heat warning must survive even after the temperature itself falls.
func TestUpdatesWhileHeatPaused(t *testing.T) {
	for _, learn := range []bool{false, true} {
		c, now := activeHold(learn)
		job, a := c.task, c.stats
		c.accept(update{"heat-pause", "Stop GPU work."}, now)
		a.HeatPaused, a.Stage, a.CoreC = true, "Heat pause", 80
		sendReading(c, now, a)
		backend := exampleUpdates("on")
		var updates appUpdates
		updates.open(backend.backend(), exampleApp, true, now)
		collectUpdate(t, &updates, now)
		for _, stage := range []string{"Heat pause", "Heat recheck"} {
			a.Stage, a.CoreC, a.MemoryC = stage, 73, 80
			sendReading(c, now, a)
			d := c.display(false, true)
			d.Updates = updates.view
			p := makePanel(d, tabUpdates, 0, 0)
			if c.task != job || job.stopping || d.Stats.HeldMiB != a.HeldMiB || backend.installs != 0 ||
				d.stateStyle().heading != stage || d.stateStyle().colour != "amber" ||
				!panelHasText(p, "Stop GPU work", amber) || !panelHasText(p, "Ready for next launch", ink) {
				t.Fatal("update disturbed a suspended hold or concealed its warning", d)
			}
		}
	}
}
