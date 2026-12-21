//go:build simulation

package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/willnewcombe/vram-live/internal/worker"
)

func TestDashboardState(t *testing.T) {
	now := time.Now()
	c, n := fixture()
	c.dispatch("start", now)
	if *n != 1 || c.paused || c.status.code != "wait" || c.notice != "" {
		t.Fatal("did not start automatically and silently")
	}
	stat := worker.Stats{Session: "20010101-120000.123", Stage: "Hold", Tiles: "x" + strings.Repeat(".", 127), HeldMiB: 2048, CoreC: 67, Primary: 44, Total: 44, Secondary: 10, Unexpected: 1, LastProbe: "12:00:00", Pending: true}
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
		if worker.ValidSessionName(s) {
			t.Errorf("accepted session name %q", s)
		}
	}
	for _, s := range []string{`{"HeldMiB":4096}`, `{"Session":"../other"}`, `{"Tiles":"hi"}`, `{"Sweep":99}`, `not a record`} {
		if _, ok := worker.ReadStats(s); ok {
			t.Errorf("accepted malformed snapshot %s", s)
		}
	}
}
func TestPanelGeometry(t *testing.T) {
	for _, status := range []string{"held", "partial", "unverified", "scan", "wait", "paused", "failed", "weak", "queued", "sleep", "cooling", "hot"} {
		d := displayState{Status: update{status, "Check"}, CanPause: true, CanRescan: true, CanCheck: true, Report: true}
		d.Stats = worker.Stats{Model: "RTX 3090 Ti", Round: 1, Sweep: 10, HeldMiB: 2048, Tiles: strings.Repeat("msx.", 32)}
		if status == "hot" {
			d.Status.code, d.Hot, d.Samples = "partial", true, len(d.History)
			for j := range d.History {
				d.History[j] = j + 40
			}
			d.Stats.CoreC = 79
			d.LastStop = "12:00:00 · Hold released at 85 °C core"
		}
		for _, tab := range []int{tabOverview, tabControls, tabGuide, tabUpdates} {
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
			if tab == tabControls && (!seen[99] || !seen[4]) {
				t.Fatal("missing controls")
			}
			if tab == tabOverview && (!seen[1] || !seen[2] || !seen[8]) {
				t.Fatal("missing shortcuts")
			}
		}
	}
	p := makePanel(displayState{}, tabOverview, tabOverview, 0)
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
	tiles := []byte(strings.Repeat(".", worker.HeldBlocks))
	tiles[438-344] = 'x'
	d := displayState{Status: update{"unverified", "Idle check queued"}, Stats: worker.Stats{First: 344, Tiles: string(tiles), HeldMiB: 2048, Pending: true}}
	p := makePanel(d, tabOverview, 0, 0)
	id := p.hit(39+14*30, 369+16*2)
	if id != tileHover+94 {
		t.Fatal("wrong cell", id)
	}
	p = makePanel(d, tabOverview, 0, id)
	for _, l := range p.Labels {
		if strings.Contains(l.Text, "Buffer 438") && strings.Contains(l.Text, "Extra error") {
			return
		}
	}
	t.Fatal("missing hover detail")
}

func TestPanelAdvice(t *testing.T) {
	for _, tc := range []struct {
		status, colour, title, advice string
		hot, canTry                   bool
	}{
		{"partial", "teal", "Partial match", "reserved but unconfirmed", false, true},
		{"held", "teal", "Both patterns matched", "last full check", false, true},
		{"partial", "amber", "Near temperature limit", "Stop GPU work", true, false},
		{"held", "amber", "Near temperature limit", "Stop GPU work", true, false},
		{"unverified", "amber", "New errors inside hold", "Stop GPU work", false, false},
		{"weak", "amber", "Main pattern changed", "Stop GPU work", false, false},
		{"failed", "red", "No valid hold", "Test failed", false, false},
		{"cooling", "red", "Hold released", "35 of 60 s", false, false},
		{"queued", "blue", "Scan pending", "Waiting to start", false, false},
	} {
		d := displayState{Status: update{tc.status, tc.advice}, Hot: tc.hot}
		switch tc.status {
		case "partial", "held", "unverified", "weak":
			d.Stats.HeldMiB = 2048
		}
		if tc.status == "unverified" {
			d.Stats.Pending = true
		}
		st, body, _, _ := d.hero()
		if st.colour != tc.colour || st.heading != tc.title || !strings.Contains(body, tc.advice) || d.stateStyle() != st {
			t.Errorf("%s unexpected message %v %q", tc.status, st, body)
		}
		if strings.Contains(body, "You can try gaming now") != tc.canTry {
			t.Errorf("%s incorrect gaming advice %q", tc.status, body)
		}
	}
	// Status and stats travel independently. Never show the earlier positive
	// recommendation when a new snapshot contradicts it.
	for _, snapshot := range []worker.Stats{{}, {HeldMiB: 2048, Pending: true}, {HeldMiB: 2048, Unexpected: 1}} {
		d := displayState{Status: update{"partial", "Main matched"}, Stats: snapshot}
		st, body, _, _ := d.hero()
		if st.colour == "teal" || strings.Contains(body, "try gaming") {
			t.Errorf("stale recommendation %s %q", st.caption, body)
		}
	}
}

func panelHasText(p panel, needle string, colour int) bool {
	for _, l := range p.Labels {
		if strings.Contains(l.Text, needle) && l.Colour == colour {
			return true
		}
	}
	return false
}

func TestThermalPanel(t *testing.T) {
	c, _ := fixture()
	c.dispatch("start", time.Now())
	c.status = update{"partial", "Main matched"}
	c.stats = worker.Stats{Model: "RTX 3090 Ti", CoreC: 78, MemoryC: 92, HeldMiB: 2048, Tiles: strings.Repeat(".", worker.HeldBlocks)}
	c.hot = true
	c.samples = len(c.history)
	for i := range c.history {
		c.history[i] = 60
	}
	c.history[0], c.history[44] = 79, 78
	d := c.display(false, true)
	p := makePanel(d, tabOverview, 0, 0)
	if !d.Hot || d.CanCheck || !panelHasText(p, "Peak 79°", amber) || !panelHasText(p, "78 °C", amber) || !panelHasText(p, "92 °C", amber) {
		t.Fatal("missing warning or check enabled during thermal warning")
	}
	bars := 0
	for _, b := range p.Shapes {
		if b.Y+b.H == 300 && b.W == 2 && (b.Colour == mint || b.Colour == amber) {
			bars++
		}
	}
	if bars != len(c.history) || readingColour(80, worker.CoreWarningC, worker.CoreLimitC, mint) != coral || readingColour(96, worker.MemoryWarningC, worker.MemoryLimitC, mint) != coral {
		t.Fatal("incorrect thermal chart or threshold colours")
	}
	c.lastStop = "12:00:00 · Hold released at 85 °C core"
	c.status = update{"cooling", "Cool and quiet for 35 of 60 s."}
	c.hot = false
	c.cooling = true
	c.stats.CoreC, c.stats.MemoryC = 57, 66
	d = c.display(false, true)
	p = makePanel(d, tabOverview, 0, 0)
	if d.CanCheck || d.CanRescan || !d.CanPause || d.Stats.HeldMiB != 0 || d.Stats.CoreC != 57 || p.hasMap || p.hit(200, 539) != 0 || p.hit(35, 539) != 1 {
		t.Fatal("stale hold, hidden reading or invalid control during cooldown", d)
	}
	if !panelHasText(p, c.lastStop, coral) || !panelHasText(p, "Hold released", ink) {
		t.Fatal("missing release information during cooldown")
	}
	c.status = update{"scan", "Fresh scan"}
	c.cooling = false
	d = c.display(false, true)
	if !panelHasText(makePanel(d, tabControls, 0, 0), c.lastStop, coral) {
		t.Fatal("the last thermal stop disappeared from Controls")
	}
}

func TestScanProgressTotals(t *testing.T) {
	for _, tc := range []struct {
		input worker.Stats
		done  int
	}{
		{worker.Stats{}, 0},
		{worker.Stats{Round: 1, Sweep: 1}, 0},
		{worker.Stats{Round: 1, Sweep: 68}, 67},
		{worker.Stats{Round: 1, Sweep: 68, HeldMiB: 2048}, 68},
		{worker.Stats{Round: 2}, 68},
		{worker.Stats{Round: 2, Sweep: 1}, 68},
		{worker.Stats{Round: 2, Sweep: 68}, 135},
		{worker.Stats{Round: 2, Sweep: 68, Stage: "Held alone"}, 136},
	} {
		if got := tc.input.CompletedSweeps(); got != tc.done {
			t.Fatalf("progress %d, want %d for %+v", got, tc.done, tc.input)
		}
	}
	d := displayState{Status: update{"scan", "Round 2"}, Stats: worker.Stats{Round: 2, Sweep: 35, ElapsedSeconds: 184}}
	d.Progress = scanProgress(d.Stats, scanTiming{})
	p := makePanel(d, tabOverview, 0, 0)
	if !panelHasText(p, "Comparing patterns on the GPU", ink) || !panelHasText(p, "03:04 elapsed", muted) || !panelHasText(p, "94%", ink) {
		t.Fatal("overall percentage, activity or elapsed time missing", d.Progress)
	}
	var widths []int
	for _, shape := range p.Shapes {
		if shape.Y == 274 && shape.Colour == blue {
			widths = append(widths, shape.W)
		}
	}
	if len(widths) != 1 || widths[0] != 446*d.Progress.percent/100 {
		t.Fatal("expected one continuous progress bar", widths)
	}
	d.Stats.Sweep = 68
	d.Stats.Stage = "Held alone"
	d.Stats.Pairs = 1
	p = makePanel(d, tabOverview, 0, 0)
	if !panelHasText(p, "Final checks", ink) || panelHasText(p, "OPTIONAL CHECK", blue) {
		t.Fatal("verification incorrectly marked finished or optional")
	}
	for _, status := range []update{{"scan", "Preparing the extended check"}, {"scan", "Extended check"}, {"wait", ""}, {"paused", ""}, {"cooling", ""}, {"weak", ""}, {"failed", ""}, {"held", ""}} {
		d.Status = status
		p = makePanel(d, tabOverview, 0, 0)
		if panelHasText(p, "03:04 elapsed", muted) || panelHasText(p, "Final checks", ink) {
			t.Fatal("stale progress on", status)
		}
	}
	d.Status = update{"scan", "Checking memory"}
	d.Stats.Round = 3
	if d.normalScan() {
		t.Fatal("optional scan in normal totals")
	}
}

func TestPanelStartupHint(t *testing.T) {
	c, _ := fixture()
	p0 := makePanel(c.display(true, false), tabControls, 0, 0)
	if p0.hit(450, 295) != 0 || panelHasText(p0, "Windows sign-in", ink) {
		t.Fatal("startup offered before device identification")
	}
	c.stats.Model = "RTX 3090 Ti"
	if !panelHasText(makePanel(c.display(false, false), tabControls, 0, 0), "Your choice carries over", muted) {
		t.Fatal("missing default startup guidance")
	}
	c.startupHint = "Sign-in now uses this version."
	d := c.display(true, false)
	p := makePanel(d, tabControls, 0, 0)
	if !panelHasText(p, c.startupHint, muted) || !d.SignIn || p.hit(450, 295) != 4 {
		t.Fatal("incorrect migration hint or toggle")
	}
}

func TestStatusGuide(t *testing.T) {
	for _, tc := range []struct {
		code, colour, action, explanation string
	}{
		{"partial", "TEAL", "try gaming cautiously", "unconfirmed"},
		{"held", "TEAL", "try gaming cautiously", "Both error patterns"},
		{"unverified", "AMBER", "Stop GPU work", "cannot clear"},
		{"weak", "AMBER", "Stop GPU work", "checks again"},
		{"failed", "RED", "Stop GPU work", "latest report"},
		{"cooling", "RED", "Stop GPU work", "idle for a fresh scan"},
		{"scan", "BLUE", "Keep games closed", "60-minute"},
		{"queued", "BLUE", "Close games", "idle"},
		{"wait", "BLUE", "Close games", "idle"},
		{"paused", "GREY", "No memory is held", "Resume scan"},
		{"sleep", "GREY", "after wake", "idle"},
	} {
		d := displayState{Status: update{tc.code, ""}, Report: true}
		switch tc.code {
		case "held", "partial", "unverified", "weak":
			d.Stats.HeldMiB = worker.HeldBlocks * 16
		}
		p := makePanel(d, tabGuide, tabGuide, 0)
		accent, _ := statePalette(d.stateStyle().colour)
		if !panelHasText(p, "RIGHT NOW    /    "+tc.colour, accent) ||
			!panelHasText(p, tc.action, ink) || !panelHasText(p, tc.explanation, 0xcbd7e7) ||
			!panelHasText(p, "faulty memory", 0xcbd7e7) {
			t.Errorf("missing status or guidance for %s", tc.code)
		}
		// Reading help should never start another test, end a hold or exit.
		if p.hit(110, 560) != guideBack || p.hit(403, 560) != 8 || len(p.Actions) != 6 {
			t.Fatal("unexpected guide controls", p.Actions)
		}
	}
	d := displayState{Status: update{"failed", ""}}
	p := makePanel(d, tabGuide, 0, 0)
	if p.hit(403, 560) != 0 || panelHasText(p, "latest report", 0xcbd7e7) {
		t.Fatal("offered a report when none exists")
	}
}

func TestStatusGuideMixedUpdates(t *testing.T) {
	d := displayState{Status: update{"partial", ""}}
	for _, tc := range []struct {
		stats worker.Stats
		hot   bool
		hint  string
	}{
		{worker.Stats{}, false, "Close games"},
		{worker.Stats{HeldMiB: 2048, Pending: true}, false, "another check"},
		{worker.Stats{HeldMiB: 2048, Unexpected: 1}, false, "extra errors"},
		{worker.Stats{HeldMiB: 2048, Shifted: true}, false, "hold shifted"},
		{worker.Stats{HeldMiB: 2048}, true, "cool"},
		{worker.Stats{HeldMiB: 2048, Shifted: true}, true, "cool"},
	} {
		d.Stats, d.Hot = tc.stats, tc.hot
		p := makePanel(d, tabGuide, 0, 0)
		if panelHasText(p, "try gaming", ink) || panelHasText(p, "RIGHT NOW", mint) || !panelHasText(p, tc.hint, ink) {
			t.Fatalf("stale advice while waiting for %q", tc.hint)
		}
	}
	d = displayState{Status: update{"unverified", ""}, Stats: worker.Stats{HeldMiB: 2048, Shifted: true, Pending: true}}
	p := makePanel(d, tabGuide, 0, 0)
	if !panelHasText(p, "Shifted hold", ink) || !panelHasText(p, "stays amber", 0xcbd7e7) {
		t.Fatal("no warning about shifted hold")
	}
}

func TestDashboardTabs(t *testing.T) {
	for _, tab := range []int{tabOverview, tabControls, tabGuide, tabUpdates} {
		p := makePanel(displayState{}, tab, 0, 0)
		if p.hit(70, 25) != tabOverview || p.hit(160, 25) != tabControls || p.hit(270, 25) != tabGuide || p.hit(331, 25) != tabUpdates {
			t.Fatal("unreachable tab", tab)
		}
		if targetTab(tab) != tab || adjacentTab(adjacentTab(tab, true), false) != tab {
			t.Fatal("tab navigation failed", tab)
		}
	}
	if adjacentTab(tabControls, false) != tabGuide || adjacentTab(tabGuide, false) != tabUpdates || adjacentTab(tabUpdates, false) != tabOverview || targetTab(guideBack) != tabOverview || targetTab(5) != tabGuide {
		t.Fatal("guide shortcut failed")
	}
}

func TestShiftedHoldStaysAmber(t *testing.T) {
	for _, code := range []string{"held", "partial", "unverified"} {
		d := displayState{Status: update{code, ""}, Stats: worker.Stats{Shifted: true, HeldMiB: 2048}}
		st, _, _, _ := d.hero()
		if d.visualCode() != "unverified" || st.heading != "Shifted hold" || st.colour != "amber" {
			t.Fatal(code, st)
		}
	}
}
