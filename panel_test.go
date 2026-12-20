//go:build simulation

package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestDashboardState(t *testing.T) {
	now := time.Now()
	c, n := fixture()
	c.dispatch("start", now)
	if *n != 1 || c.paused || c.status.code != "wait" || c.notice != "" {
		t.Fatal("did not start automatically and silently")
	}
	stat := liveStats{Session: "20010101-120000.123", Stage: "Hold", Tiles: "x" + strings.Repeat(".", 127), HeldMiB: 2048, CoreC: 67, Primary: 44, Total: 44, Secondary: 10, Unexpected: 1, LastProbe: "12:00:00", Pending: true}
	encoded, err := json.Marshal(stat)
	if err != nil {
		t.Fatal(err)
	}
	feed := func(k, v string) { c.accept(update{k, v}, now) }
	feed("scan", "Starting")
	feed("stats", string(encoded))
	feed("partial", "Second pattern uncertain")
	if c.notice != "" || c.stats != stat {
		t.Fatal("startup notice or telemetry dropped", c.notice, c.stats)
	}
	feed("unverified", "New error")
	d := c.display(false, true)
	if d.Stats != stat || !d.Report || !d.CanCheck || c.notice == "" || c.task.stopping {
		t.Fatal("lost warning or reservation", d)
	}
	c.notice = ""
	feed("held", "Stale success")
	feed("stats", string(encoded))
	if c.notice != "" || c.status.code != "unverified" {
		t.Fatal("warning reset or repeated")
	}
	feed("failed", "Fresh allocation failed")
	d = c.display(false, true)
	if d.Stats.HeldMiB != 0 || d.CanCheck || !d.CanRescan || d.Status.code != "failed" || !d.Report {
		t.Fatal("stale hold after failure")
	}
	if c.reportSession != stat.Session {
		t.Fatal("lost report link")
	}
	c.dispatch("sleep", now)
	close(c.task.done)
	c.dispatch("wake-auto", now.Add(time.Second))
	c.dispatch("tick", now.Add(14*time.Second))
	if c.flagged || c.samples > 0 || c.stats.HeldMiB != 0 || c.status.code != "wait" {
		t.Fatal("stale readings after wake")
	}
}

func TestTelemetryProtocol(t *testing.T) {
	for _, s := range []string{"../../File", "", "20010101-120000.12/", "20010101-120000.123/..", "C:\\example.html"} {
		if sessionName(s) {
			t.Errorf("accepted session name %q", s)
		}
	}
	for _, s := range []string{`{"HeldMiB":4096}`, `{"Session":"../other"}`, `{"Tiles":"hi"}`, `{"Sweep":99}`, `not a record`} {
		if _, ok := readStats(s); ok {
			t.Errorf("accepted malformed snapshot %s", s)
		}
	}
}
func TestPanelGeometry(t *testing.T) {
	for _, status := range []string{"held", "partial", "unverified", "scan", "wait", "paused", "failed", "weak", "queued", "sleep"} {
		d := displayState{Status: update{status, "Check"}, CanPause: true, CanRescan: true, CanCheck: true, Report: true}
		d.Stats = liveStats{Round: 1, Sweep: 10, HeldMiB: 2048, Tiles: strings.Repeat("msx.", 32)}
		for _, tab := range []bool{false, true} {
			p := makePanel(d, tab, 0, 0)
			seen := map[int]bool{}
			id := 0
			for _, a := range p.Actions {
				id = p.next(id, false)
				if seen[id] || id != a.ID || p.hit(a.X+a.W/2, a.Y+a.H/2) != id {
					t.Fatal(status, "unreachable control", id)
				}
				seen[id] = true
				if !inPanel(a.rect) {
					t.Fatal("control out of bounds", a)
				}
			}
			if p.next(0, true) != id {
				t.Fatal("cannot reverse")
			}
			for _, l := range p.Labels {
				if !inPanel(l.rect) {
					t.Fatal("label out of bounds", l)
				}
			}
			for _, b := range p.Shapes {
				if !inPanel(b.rect) {
					t.Fatal("shape out of bounds", b)
				}
			}
			if tab && (!seen[99] || !seen[4]) {
				t.Fatal("missing controls")
			}
			if !tab && (!seen[1] || !seen[2] || !seen[8]) {
				t.Fatal("missing shortcuts")
			}
		}
	}
	p := makePanel(displayState{}, false, tabOverview, 0)
	for _, w := range []int{312, 524, 655, 786, 1048} {
		h := w * panelHeight / panelWidth
		img := p.background(w, h)
		if len(img) != w*h || img[0] != canvas || img[len(img)-1] != canvas {
			t.Fatal("bad surface", w)
		}
	}
}
func inPanel(r rect) bool {
	return r.X >= 0 && r.Y >= 0 && r.W > 0 && r.H > 0 && r.X+r.W <= panelWidth && r.Y+r.H <= panelHeight
}

func TestBufferHover(t *testing.T) {
	tiles := []byte(strings.Repeat(".", heldBlocks))
	tiles[438-344] = 'x'
	d := displayState{Status: update{"unverified", "Idle check queued"}, Stats: liveStats{First: 344, Tiles: string(tiles), HeldMiB: 2048, Pending: true}}
	p := makePanel(d, false, 0, 0)
	id := p.hit(39+14*30, 369+16*2)
	if id != tileHover+94 {
		t.Fatal("wrong cell", id)
	}
	p = makePanel(d, false, 0, id)
	for _, l := range p.Labels {
		if strings.Contains(l.Text, "Buffer 438") && strings.Contains(l.Text, "Extra error") {
			return
		}
	}
	t.Fatal("missing hover detail")
}
