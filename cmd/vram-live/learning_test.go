//go:build simulation

package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/willnewcombe/vram-live/internal/worker"
)

func diagnosticMismatch() worker.Stats {
	return worker.Stats{Session: "20010101-120000.123", ScanOnly: true, Model: "RTX 4060", TotalMiB: 8192,
		TestedMiB: 5120, Faulty: 2, Round: 1, Sweep: worker.Passes, Stage: "Test complete"}
}

func learnedSnapshot() worker.Stats {
	return worker.Stats{Session: "20010101-120500.123", Learning: true, Model: "RTX 4060", TotalMiB: 8192,
		TestedMiB: 5120, Faulty: 2, Clusters: 2, Round: 2, Sweep: worker.Passes, Stage: "Hold",
		HeldMiB: 512, Tiles: strings.Repeat("........m.......", 2), Total: 3, Primary: 3,
		CoreC: 62, LastProbe: "12:34:56", Pairs: 1}
}

func learningFixture(now time.Time) (*controller, *int) {
	c, n := fixture()
	c.stats, c.status = diagnosticMismatch(), update{"faults", ""}
	c.startLearning = c.startJob
	c.startJob = func(time.Time) (*job, error) { panic("unexpected standard scan") }
	c.startAutomatic = c.startJob
	c.dispatch("learn", now)
	return c, n
}

func learnedStatus(c *controller, now time.Time) {
	c.task.news <- update{"scan", "Learning"}
	b, e := json.Marshal(learnedSnapshot())
	must(e)
	c.task.news <- update{"stats", string(b)}
	c.task.news <- update{"learned", "Holding"}
	c.dispatch("tick", now)
}

func TestLearningChoice(t *testing.T) {
	now := time.Now()
	c, n := fixture()
	c.stats = diagnosticMismatch()
	c.status = update{"faults", "Errors detected"}
	for _, tab := range []int{tabControls, tabOverview} {
		p := makePanel(c.display(false, true), tab, 0, 0)
		if !panelHasText(p, "Learn & hold", ink) {
			t.Fatal("missing learning choice", tab)
		}
	}
	for _, code := range []string{"clear", "paused", "scan", "failed", "wait"} {
		c.status = update{code, ""}
		c.dispatch("learn", now)
		if c.learning() || *n != 0 {
			t.Fatal("stale choice accepted", code)
		}
	}
	c.status = update{"faults", ""}
	c.stats.Sweep--
	c.dispatch("learn", now)
	if c.learning() {
		t.Fatal("incomplete diagnostic")
	}
	c.stats = diagnosticMismatch()
	c.startLearning = c.startJob
	c.dispatch("learn", now)
	if *n != 1 || !c.learning() || c.stats.ScanOnly || c.deviceReady || c.reportSession != "" {
		t.Fatal("failed to opt in", c.status)
	}
	c.dispatch("notify-ready", now)
	learnedStatus(c, now)
	if c.status.code != "learned" || c.readyRequested || !strings.Contains(c.notice, "Learned hold active") || c.deviceReady || c.canCheck() {
		t.Fatal(c.status, c.notice)
	}
	d := c.display(true, true)
	if d.SignIn || d.CanCheck || d.CanLearn || !d.CanReturn || d.stateStyle().colour != "teal" {
		t.Fatal(d)
	}
	canReturn := false
	for _, item := range c.menuItems(d, true) {
		switch item.ID {
		case 4, 6, learnID, disablePreviousID:
			t.Fatal("inappropriate action", item)
		case returnDefaultID:
			canReturn = !item.Disabled
		}
	}
	if !canReturn {
		t.Fatal("no path back to default mode")
	}
	c.dispatch("default", now)
	if !c.paused || c.learning() || !c.task.stopping || !c.stats.ScanOnly || c.stats.HeldMiB != 0 || *n != 1 {
		t.Fatal("did not pause on mode switch")
	}
	close(c.task.done)
	c.startLearning = nil
	c.dispatch("resume", now)
	if *n != 2 || c.learning() || c.paused || c.automatic || c.status.code != "wait" {
		t.Fatal("default mode did not restart")
	}
}

func TestLearningFromLegacy(t *testing.T) {
	for _, code := range []string{"partial", "held", "shifted", "selection", "weak", "failed"} {
		t.Run(code, func(t *testing.T) {
			c, n := fixture()
			now := time.Now()
			c.startLearning = c.startJob
			c.dispatch("start", now)
			old := c.task
			c.stats = worker.Stats{Model: "RTX 3090 Ti", TotalMiB: 24576, Pairs: 1, HeldMiB: 2048}
			c.accept(update{"device-ready", ""}, now)
			c.accept(update{"scan", "Testing"}, now)
			switch code {
			case "selection":
				c.accept(update{"learn-option", ""}, now)
				c.accept(update{"failed", "No valid hold"}, now)
			case "shifted":
				c.stats.Shifted = true
				c.accept(update{"unverified", "Shifted hold"}, now)
			default:
				c.accept(update{code, ""}, now)
			}
			c.dispatch("learn", now)
			if code == "weak" || code == "failed" {
				if c.learning() {
					t.Fatal("lost evidence should not enable learning")
				}
				return
			}
			if !c.learning() || !old.stopping || *n != 1 || c.deviceReady || c.holdProfile() {
				t.Fatal("unsafe switch", c.status)
			}
			old.news <- update{"held", "late"}
			close(old.done)
			c.dispatch("tick", now)
			if c.task == old || *n != 2 || c.status.code != "wait" || c.stats.HeldMiB != 0 {
				t.Fatal("old hold survived switch")
			}
			c.dispatch("default", now)
			if !c.paused || c.stats.ScanOnly || c.learning() || !c.holdProfile() || c.deviceReady {
				t.Fatal("incorrect legacy mode")
			}
		})
	}
}

func TestQueuedFailurePreventsLearning(t *testing.T) {
	now := time.Now()
	c, n := fixture()
	c.startLearning = c.startJob
	c.dispatch("start", now)
	c.deviceReady = true
	c.stats = worker.Stats{Model: "RTX 3090 Ti", TotalMiB: 24576, Pairs: 1, HeldMiB: 2048}
	c.status = update{"held", ""}
	c.task.news <- update{"failed", "Fresh sample failed"}
	c.dispatch("learn", now)
	if c.learning() || c.status.code != "failed" || !c.due.IsZero() || *n != 1 {
		t.Fatal("ignored a pending failure", c.status)
	}
}

func TestLearningBoundaries(t *testing.T) {
	for _, code := range []string{"held", "partial", "lost", "weak", "unverified", "clear", "faults", "thermal", "heat-stop", "device-ready", "learned", "stats"} {
		c, n := learningFixture(time.Now())
		c.accept(update{code, "80 0"}, time.Now())
		if c.status.code != "failed" || !c.task.stopping || c.deviceReady || c.cooling || *n != 1 {
			t.Fatal(code, c.status)
		}
	}
	c, _ := fixture()
	c.dispatch("start", time.Now())
	value, _ := json.Marshal(learnedSnapshot())
	c.accept(update{"stats", string(value)}, time.Now())
	if c.status.code != "failed" {
		t.Fatal("unsolicited mode change")
	}
	for _, change := range []func(*worker.Stats){
		func(a *worker.Stats) { a.Session = "20010101-120005.100" },
		func(a *worker.Stats) { a.Model = "RTX 3070" },
		func(a *worker.Stats) { a.Primary-- },
		func(a *worker.Stats) { a.Tiles = strings.Repeat("....m...........", 2) },
		func(a *worker.Stats) { a.HeldMiB = 0 },
		func(a *worker.Stats) { a.Stage = "Test complete" },
	} {
		now := time.Now()
		c, _ := learningFixture(now)
		learnedStatus(c, now)
		a := learnedSnapshot()
		change(&a)
		b, _ := json.Marshal(a)
		c.accept(update{"stats", string(b)}, now)
		if c.status.code != "failed" || !c.task.stopping || c.display(false, false).stateStyle().colour != "red" {
			t.Fatalf("accepted stale update %+v", a)
		}
	}
}

func TestLearningWake(t *testing.T) {
	for _, state := range []string{"active", "active-no-broadcast", "heat-pause", "scanning", "pause", "failed", "temperature", "gap"} {
		t.Run(state, func(t *testing.T) {
			now := time.Now()
			c, n := learningFixture(now)
			old := c.task
			if state != "scanning" {
				learnedStatus(c, now)
			}
			switch state {
			case "gap":
				c.dispatch("tick", now.Add(30*time.Second))
			case "pause":
				c.dispatch("pause", now)
			case "heat-pause":
				old.news <- update{"heat-pause", "Stop GPU work."}
			case "temperature":
				old.news <- update{"heat-stop", "85 0"}
			case "failed":
				old.news <- update{"failed", "Fresh fault"}
			}
			if state != "active-no-broadcast" {
				c.dispatch("sleep", now)
				close(old.done)
			}
			now = now.Add(time.Minute)
			c.dispatch("wake-stamp", now)
			if state == "active-no-broadcast" {
				close(old.done)
			}
			c.dispatch("tick", now.Add(13*time.Second))
			if state == "active" || state == "active-no-broadcast" || state == "heat-pause" {
				if *n != 2 || c.task == nil || c.task == old || !c.learning() || c.stats.HeldMiB != 0 || c.status.code != "wait" {
					t.Fatal("fresh learning missing", *n, c.status)
				}
			} else if *n != 1 || c.task != nil || !c.due.IsZero() || (!c.paused && c.status.code != "failed") {
				t.Fatal("unwanted restart", *n, c.status)
			}
		})
	}
}

func TestLearningPanel(t *testing.T) {
	a := learnedSnapshot()
	d := displayState{Status: update{"learned", ""}, Stats: a, CanPause: true, CanRescan: true, CanReturn: true, Report: true}
	st, body, number, unit := d.hero()
	if st.colour != "teal" || st.heading != "Learned hold active" || !strings.Contains(body, "cautiously") || number != "512" || unit != "MiB held" {
		t.Fatal(st, body, number, unit)
	}
	for _, tab := range []int{tabOverview, tabControls, tabGuide} {
		p := makePanel(d, tab, 0, tileHover+8)
		for _, l := range p.Labels {
			if !inPanel(l.rect) || strings.Contains(l.Text, "2 GiB") || strings.Contains(l.Text, "Second") || strings.Contains(l.Text, "60-minute") {
				t.Fatal("incorrect learned label", tab, l)
			}
		}
		for _, item := range p.Actions {
			if item.ID == 4 || item.ID == 6 || p.hit(item.X+item.W/2, item.Y+item.H/2) != item.ID {
				t.Fatal("unreachable or incorrect action", item)
			}
		}
		if tab == tabOverview && (p.hit(39, 369) != tileHover || p.hit(39, 385) != 0 || !panelHasText(p, "Selection 9", muted)) {
			t.Fatal("tile map does not match the selected subset")
		}
		if tab == tabControls && p.hit(60, 475) != returnDefaultID {
			t.Fatal("missing default return")
		}
	}
	d.Stats.CoreC = worker.CoreWarningC
	if d.stateStyle().colour != "amber" {
		t.Fatal("temperature warning hidden")
	}
	d.Stats = a
	d.Stats.Primary--
	if d.stateStyle().colour != "red" {
		t.Fatal("unverified evidence marked active")
	}
	d.Stats = a
	d.Status.code = "partial"
	if d.stateStyle().colour == "teal" {
		t.Fatal("legacy success visible in learning")
	}
}

// Exercise both handshakes on the same simulated card via the tray controller.
func TestTrayLearningProcess(t *testing.T) {
	if os.Getenv("VRAM_INTEGRATION") != "1" {
		t.Skip("set VRAM_INTEGRATION=1 for process tests")
	}
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("SIM", "learn-small")
	c := &controller{startJob: launchWorker, startLearning: launchLearning}
	c.dispatch("start", time.Now())
	defer func() { c.dispatch("stop", time.Now()) }()
	wait := func(expected string) {
		t.Helper()
		deadline := time.Now().Add(45 * time.Second)
		for time.Now().Before(deadline) {
			c.dispatch("tick", time.Now())
			if c.deviceReady || c.cooling || c.status.code == "failed" {
				t.Fatal(c.status, c.stats)
			}
			if c.status.code == expected {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("missing tray result", expected, c.status)
	}
	wait("faults")
	if !c.canLearn() || c.stats.HeldMiB != 0 {
		t.Fatal("invalid diagnostic", c.stats)
	}
	first := c.stats.Session
	c.dispatch("learn", time.Now())
	wait("learned")
	if !c.stats.LearnedResult() || c.stats.Session == first || c.stats.Clusters != 2 || c.stats.HeldMiB != 496 || c.canCheck() {
		t.Fatal("missing verified selection", c.stats)
	}
	old := c.task
	c.dispatch("default", time.Now())
	select {
	case <-old.done:
	case <-time.After(12 * time.Second):
		t.Fatal("worker retained after leaving learning mode")
	}
	if !c.paused || !c.stats.ScanOnly || c.stats.HeldMiB != 0 {
		t.Fatal("default should be paused")
	}
}
