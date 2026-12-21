//go:build simulation

package main

import (
	"strings"
	"testing"

	"github.com/willnewcombe/vram-live/internal/worker"
)

func TestTrayGPUProfile(t *testing.T) {
	for _, tc := range []struct {
		name, model, code                                  string
		scanOnly, registered, holdOptions, disablePrevious bool
	}{
		{"identifying", "", "wait", false, false, false, false},
		{"unknown with prior entry", "", "failed", false, true, false, false},
		{"hold", "RTX 3090 Ti", "wait", false, true, true, false},
		{"hold manual", "RTX 3090 Ti", "held", false, false, true, false},
		{"scan", "RTX 4070 Ti SUPER", "scan", true, false, false, false},
		{"scan with prior entry", "RTX 4060", "wait", true, true, false, true},
		{"paused", "RTX 3080", "paused", true, false, false, false},
		{"complete", "RTX 4090", "clear", true, true, false, true},
		{"errors", "RTX 3090", "faults", true, false, false, false},
		{"stale", "RTX 3090 Ti", "held", true, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := controller{stats: worker.Stats{ScanOnly: tc.scanOnly, Model: tc.model}, status: update{tc.code, "Status"}}
			d := c.display(true, true)
			list := c.menuItems(d, tc.registered)
			items := map[int]trayItem{}
			for _, item := range list {
				if item.ID == 0 {
					continue
				}
				if _, dup := items[item.ID]; dup {
					t.Fatalf("duplicate action %d", item.ID)
				}
				items[item.ID] = item
				if tc.scanOnly && (strings.Contains(item.Text, "release memory") || strings.Contains(item.Text, "hold")) {
					t.Fatalf("unexpected option %q", item.Text)
				}
			}
			for _, id := range []int{dashboardID, 1, 2, 3, 5, 8, 9, 99, tabUpdates} {
				if _, present := items[id]; !present {
					t.Fatalf("missing tray action %d", id)
				}
			}
			for _, id := range []int{4, 6, 10} {
				if _, present := items[id]; present != tc.holdOptions {
					t.Fatalf("wrong profile for option %d", id)
				}
			}
			if _, present := items[disablePreviousID]; present != tc.disablePrevious {
				t.Fatal("incorrect previous startup action")
			}
			if d.finishedScan() && (!items[1].Disabled || items[2].Disabled || items[8].Disabled) {
				t.Fatal("unexpected completion controls")
			}
		})
	}
}
