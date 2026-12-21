//go:build simulation

package main

import (
	"strings"
	"testing"

	"github.com/willnewcombe/vram-live/internal/worker"
)

func TestDiagnosticPanel(t *testing.T) {
	for _, tc := range []struct{ code, colour, heading string }{
		{"wait", "blue", "Waiting for an idle GPU"},
		{"queued", "blue", "Waiting for an idle GPU"},
		{"scan", "blue", "Scanning memory"},
		{"clear", "blue", "No errors observed"},
		{"faults", "red", "Errors detected"},
		{"failed", "red", "Scan stopped"},
		{"paused", "gray", "Scan paused"},
		{"sleep", "gray", "Waiting for wake"},
		{"partial", "red", "Scan stopped"},
		{"held", "red", "Scan stopped"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			d := displayState{Status: update{tc.code, ""}, Report: true, CanRescan: true, CanPause: true,
				Stats: worker.Stats{Model: "RTX 4070 Ti SUPER", ScanOnly: true, TotalMiB: 16384, TestedMiB: 12288, ElapsedSeconds: 125, Round: 1, Sweep: 35}}
			if tc.code == "faults" {
				d.Stats.Faulty = 3
			}
			st, _, _, _ := d.hero()
			if st != d.stateStyle() || st.heading != tc.heading || st.colour != tc.colour {
				t.Fatal(tc.code, st)
			}
			for _, tab := range []int{tabGuide, tabControls, tabOverview} {
				p := makePanel(d, tab, 0, 0)
				if !panelHasText(p, d.Stats.Model, muted) || p.hasMap {
					t.Fatal("wrong GPU or map", tab)
				}
				for _, l := range p.Labels {
					if !inPanel(l.rect) {
						t.Fatal(l)
					}
					for _, forbidden := range []string{"3090", "hold", "60-minute", "try gaming", "teal", "136 sweeps", "start at windows", "both rounds", "held buffers"} {
						if strings.Contains(strings.ToLower(l.Text), forbidden) {
							t.Fatal(tab, l.Text)
						}
					}
				}
				for _, s := range p.Shapes {
					if !inPanel(s.rect) || s.Colour == mint {
						t.Fatal(tab, s)
					}
				}
				for _, a := range p.Actions {
					if a.ID == 4 || a.ID == 6 || p.hit(a.X+a.W/2, a.Y+a.H/2) != a.ID || !inPanel(a.rect) {
						t.Fatal(tab, a)
					}
				}
			}
			p := makePanel(d, tabOverview, 0, 0)
			if tc.code == "scan" && (!panelHasText(p, "34 of 68 sweeps complete", ink) || !panelHasText(p, "02:05 elapsed", muted)) {
				t.Fatal("wrong progress")
			}
			if d.finishedScan() && (!panelHasText(p, "12288 of 16384 MiB", muted) || !panelHasText(p, "768 tested buffers", blue) || p.hit(225, 550) != 2 || p.hit(108, 550) != 5) {
				t.Fatal("missing result or rescan control")
			}
			if tc.code == "faults" && !panelHasText(p, "3", coral) {
				t.Fatal("missing affected buffer count")
			}
		})
	}
}

func TestDiagnosticPanelLifecycle(t *testing.T) {
	if panelHasText(makePanel(displayState{}, tabOverview, 0, 0), "3090", muted) {
		t.Fatal("hard-coded GPU")
	}
	c := controller{status: update{"clear", ""}, stats: worker.Stats{Model: "RTX 4060", ScanOnly: true, TotalMiB: 8192, TestedMiB: 6144, Faulty: 2, CoreC: 44, FreeMiB: 900, ElapsedSeconds: 85}}
	d := c.display(true, true)
	if d.visualCode() != "faults" || d.CanCheck || d.SignIn || d.CanPause || !d.CanRescan || d.Stats.Model != c.stats.Model || d.Stats.ElapsedSeconds != 85 || d.Stats.TestedMiB != 6144 || d.Stats.CoreC != 0 || d.Stats.FreeMiB != 0 {
		t.Fatal("terminal result stale or missing", d)
	}
	c.paused = true
	c.status = update{"paused", ""}
	d = c.display(true, false)
	p := makePanel(d, tabOverview, 0, 0)
	if !d.scanOnly() || !d.CanPause || d.CanRescan || d.Stats.Faulty != 0 || d.Stats.TestedMiB != 0 || d.Stats.Model != c.stats.Model || p.hit(80, 543) != 1 {
		t.Fatal("incorrect paused state", d)
	}
	d.Status = update{"scan", ""}
	d.Hot = true
	if d.stateStyle().colour != "amber" || !panelHasText(makePanel(d, tabGuide, 0, 0), "Stop GPU work", ink) {
		t.Fatal("missing diagnostic heat warning")
	}
}
