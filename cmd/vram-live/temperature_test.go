//go:build simulation

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/willnewcombe/vram-live/internal/worker"
)

func TestNotificationActivation(t *testing.T) {
	for _, v4 := range []bool{true, false} {
		for code := 0; code <= 0xffff; code++ {
			allowed := v4 && (code == 0x400 || code == 0x401) || !v4 && code == 0x202
			if openFromTray(v4, uint16(code)) != allowed {
				t.Fatalf("activation for v4=%v event=%#x", v4, code)
			}
		}
	}
}

func TestHeatWarnings(t *testing.T) {
	for _, a := range []worker.Stats{{CoreC: 78}, {CoreC: 65, MemoryC: 92}} {
		c := controller{}
		c.updateHeat(worker.Stats{CoreC: 77, MemoryC: 91})
		if c.hot || c.notice != "" {
			t.Fatal("early warning")
		}
		c.updateHeat(a)
		if !c.hot || !strings.Contains(c.notice, "Stop GPU work") {
			t.Fatal(c.notice)
		}
		c.notice = ""
		c.updateHeat(worker.Stats{CoreC: 76, MemoryC: 89})
		if !c.hot {
			t.Fatal("warning flickered")
		}
		c.updateHeat(worker.Stats{CoreC: 75, MemoryC: 88})
		if c.hot {
			t.Fatal("warning stuck")
		}
		c.updateHeat(a)
		if !c.hot || c.notice != "" {
			t.Fatal("duplicate notification")
		}
	}
}

func thermalFixture() (*controller, *int, time.Time) {
	c, n := fixture()
	c.startCooling = func(now time.Time, required bool) (*job, error) { return c.startJob(now) }
	now := time.Now()
	c.dispatch("start", now)
	c.accept(update{"partial", "Main matched"}, now)
	c.stats = worker.Stats{HeldMiB: 2048, CoreC: 79}
	c.reportSession = "20010101-123456.789"
	return c, n, now
}

func sendReading(c *controller, now time.Time, a worker.Stats) {
	b, e := json.Marshal(a)
	must(e)
	c.accept(update{"stats", string(b)}, now)
}

func activeHold(learn bool) (*controller, time.Time) {
	if learn {
		now := time.Now()
		c, _ := learningFixture(now)
		learnedStatus(c, now)
		return c, now
	}
	c, _, now := thermalFixture()
	c.deviceReady = true
	c.stats = worker.Stats{Model: "RTX 3090 Ti", TotalMiB: 24576, Session: c.reportSession, CoreC: 64,
		HeldMiB: 2048, Stage: "Hold", Round: 2, Sweep: worker.Passes, Pairs: 1, Probes: 4,
		Tiles: strings.Repeat("ms..", 32), LastProbe: "12:34:56"}
	return c, now
}

func TestHeatPause(t *testing.T) {
	for _, mode := range []string{"partial", "learned"} {
		t.Run(mode, func(t *testing.T) {
			c, now := activeHold(mode == "learned")
			job, a := c.task, c.stats
			c.readyRequested = true
			c.accept(update{"heat-pause", "Stop GPU work."}, now)
			if c.readyRequested || !strings.Contains(c.notice, "Stop GPU work") ||
				c.display(false, true).visualCode() != "heat-pause" {
				t.Fatal("pause did not immediately replace success", c.status)
			}
			c.notice = ""
			a.HeatPaused, a.Stage, a.CoreC, a.MemoryC = true, "Heat pause", 80, 91
			sendReading(c, now, a)
			d := c.display(false, true)
			p := makePanel(d, tabOverview, 0, 0)
			if d.stateStyle().colour != "amber" || !panelHasText(p, "Heat pause", ink) ||
				!panelHasText(p, "80 °C", amber) || d.Stats.HeldMiB != a.HeldMiB ||
				!p.hasMap || p.tileCount != len(a.Tiles) || p.hit(35, 542) != 1 || p.hit(200, 542) != 2 {
				t.Fatal("lost pause display, allocation or controls", d)
			}
			for _, stage := range []string{"Heat recheck", "Heat pause", "Heat recheck"} {
				a.Stage, a.CoreC = stage, 75
				sendReading(c, now, a)
				d = c.display(false, true)
				advice, _ := d.guideAdvice()
				if d.stateStyle().heading != stage || d.stateStyle().colour != "amber" ||
					!strings.Contains(advice, "Stop GPU work") || d.CanLearn || d.CanCheck || c.canRequestReady() {
					t.Fatal("premature success", d)
				}
			}
			a.HeatPaused, a.Stage, a.LastProbe = false, "Hold", "12:36:45"
			a.Probes++
			sendReading(c, now, a)
			if c.display(false, true).stateStyle().colour != "amber" {
				t.Fatal("stats alone should not restore success", c.status)
			}
			c.accept(update{mode, "Rechecked"}, now)
			if c.status.code != mode || c.display(false, true).stateStyle().colour != "teal" ||
				c.task != job || job.stopping || c.cooling || c.thermalUsed || c.notice != "" {
				t.Fatal("silent recovery failed", c.status, c.notice)
			}
		})
	}
}

func TestHeatPausePreservesEarlierWarnings(t *testing.T) {
	c, now := activeHold(false)
	a := c.stats
	c.accept(update{"unverified", "Extra errors"}, now)
	c.accept(update{"heat-pause", "Stop GPU work."}, now)
	a.Stage, a.HeatPaused, a.CoreC = "Heat pause", true, 80
	sendReading(c, now, a)
	a.Stage, a.HeatPaused, a.CoreC = "Hold", false, 72
	a.Probes++
	sendReading(c, now, a)
	c.accept(update{"partial", "Rechecked"}, now)
	d := c.display(false, true)
	if d.visualCode() != "unverified" || d.stateStyle().colour != "amber" || d.Stats.HeldMiB != 2048 {
		t.Fatal("cooling erased an earlier warning", c.status)
	}
}

func TestHeatPauseGuards(t *testing.T) {
	for _, event := range []string{"stale", "missing probe", "changed selection", "heat-stop", "thermal", "pause", "rescan", "stop"} {
		t.Run(event, func(t *testing.T) {
			c, now := activeHold(event == "changed selection" || event == "heat-stop")
			job, a := c.task, c.stats
			c.accept(update{"heat-pause", ""}, now)
			a.Stage, a.HeatPaused, a.CoreC = "Heat pause", true, 82
			sendReading(c, now, a)
			switch event {
			case "stale":
				c.accept(update{"partial", "stale"}, now)
			case "missing probe":
				a.Stage, a.HeatPaused, a.CoreC = "Hold", false, 70
				sendReading(c, now, a)
			case "changed selection":
				a.Tiles = a.Tiles[1:] + "."
				sendReading(c, now, a)
			case "heat-stop", "thermal":
				c.accept(update{event, "85 0"}, now)
			default:
				c.dispatch(event, now)
			}
			if !job.stopping || c.display(false, true).Stats.HeldMiB != 0 || c.cooling != (event == "thermal") {
				t.Fatal("stale memory or unexpected recovery", c.status)
			}
		})
	}
}

func TestReleaseAndRecoverOnce(t *testing.T) {
	c, starts, now := thermalFixture()
	old := c.task
	c.accept(update{"unverified", "new errors"}, now)
	c.accept(update{"thermal", "85 0"}, now)
	if !old.stopping || !c.cooling || !strings.Contains(c.notice, "Hold released") || c.display(false, true).Stats.HeldMiB != 0 {
		t.Fatal(c.status, c.notice)
	}
	c.dispatch("tick", now.Add(3*time.Second))
	if *starts != 1 {
		t.Fatal("overlapping workers")
	}
	close(old.done)
	now = now.Add(4 * time.Second)
	c.dispatch("tick", now)
	if *starts != 2 || !c.cooling || c.status.code != "cooling" || c.reportSession == "" || c.requireMemory {
		t.Fatal(c.status)
	}
	c.accept(update{"partial", "stale"}, now)
	c.accept(update{"stats", `{"HeldMiB":2048,"Session":"20020202-223344.000"}`}, now)
	if c.status.code != "cooling" || c.stats.HeldMiB != 0 || c.reportSession != "20010101-123456.789" {
		t.Fatal("stale evidence")
	}
	c.accept(update{"cooled", "Ready"}, now)
	if c.cooling || c.status.code != "scan" || c.flagged || c.lastStop == "" {
		t.Fatal(c.status)
	}
	c.accept(update{"stats", `{"HeldMiB":2048,"Session":"20020202-223344.000"}`}, now)
	c.accept(update{"held", "match"}, now)
	if c.display(false, true).visualCode() != "held" || c.reportSession != "20020202-223344.000" {
		t.Fatal(c.status)
	}
	c.accept(update{"thermal", "67 96"}, now)
	if c.status.code != "failed" || !c.due.IsZero() || !c.task.stopping || !strings.Contains(c.lastStop, "96 °C memory") {
		t.Fatal(c.status)
	}
}
func TestPauseAndWakeWhileCooling(t *testing.T) {
	c, starts, now := thermalFixture()
	c.accept(update{"thermal", "85 88"}, now)
	close(c.task.done)
	c.dispatch("pause", now)
	c.dispatch("sleep", now)
	now = now.Add(time.Hour)
	c.dispatch("wake", now)
	c.dispatch("tick", now.Add(time.Minute))
	if !c.paused || c.status.code != "paused" || *starts != 1 {
		t.Fatal(c.status)
	}
	c.dispatch("resume", now.Add(2*time.Minute))
	if !c.cooling || !c.thermalUsed || !c.requireMemory || *starts != 2 {
		t.Fatal("bypassed cooldown")
	}
	c.dispatch("sleep", now.Add(3*time.Minute))
	close(c.task.done)
	now = now.Add(4 * time.Minute)
	c.dispatch("wake", now)
	c.dispatch("tick", now.Add(13*time.Second))
	if c.status.code != "cooling" || !c.thermalUsed || *starts != 3 {
		t.Fatal(c.status)
	}
}
func TestRejectRecovery(t *testing.T) {
	for _, u := range []update{{"failed", "GPU core reached 80 C"}, {"thermal", "80 70 bad"}, {"thermal", "79 95"}, {"thermal", "80 0"}, {"thermal", "0 99"}, {"thermal", "81 151"}, {"heat-stop", "80 75"}} {
		c, _, now := thermalFixture()
		c.stats.MemoryC = 75
		c.accept(u, now)
		if c.status.code != "failed" || c.cooling || !c.due.IsZero() {
			t.Fatal(u, c.status)
		}
		if u.code == "heat-stop" && c.lastStop == "" {
			t.Fatal("missing manual stop")
		}
	}
}
func TestCoolingProcessCanStop(t *testing.T) {
	if os.Getenv("VRAM_INTEGRATION") != "1" {
		t.Skip("set VRAM_INTEGRATION=1")
	}
	root := t.TempDir()
	t.Setenv("LOCALAPPDATA", root)
	t.Setenv("SIM", "hot")
	j, e := launchCooling(time.Now(), true)
	if e != nil {
		t.Fatal(e)
	}
	defer j.stop()
	timeout := time.After(8 * time.Second)
	for {
		select {
		case u := <-j.news:
			switch u.code {
			case "stats", "ping":
				continue
			case "cooling":
				j.stop()
				select {
				case <-j.done:
				case <-timeout:
					t.Fatal("no shutdown")
				}
				files, e := os.ReadDir(root)
				if e != nil || len(files) != 0 {
					t.Fatal("started a test during cooldown")
				}
				return
			default:
				t.Fatal(u)
			}
		case <-timeout:
			t.Fatal("missing cooldown status")
		}
	}
}

// Exercise both sides of the worker pipe and the real cooldown timer. This
// uses only the Linux test double. The marker exists under t.TempDir().
func startThermalProcess(t *testing.T, variable string) (*controller, string, func(string, time.Duration)) {
	t.Helper()
	if os.Getenv("VRAM_INTEGRATION") != "1" {
		t.Skip("set VRAM_INTEGRATION=1")
	}
	root := t.TempDir()
	marker := filepath.Join(root, "simulated-trip")
	t.Setenv("LOCALAPPDATA", root)
	t.Setenv("SIM", "loaded")
	t.Setenv(variable, marker)
	c := controller{startJob: launchWorker, startCooling: launchCooling}
	c.dispatch("start", time.Now())
	t.Cleanup(func() {
		c.dispatch("stop", time.Now())
		if c.task != nil {
			select {
			case <-c.task.done:
			case <-time.After(12 * time.Second):
				t.Error("worker did not stop")
			}
		}
	})
	await := func(code string, limit time.Duration) {
		t.Helper()
		end := time.Now().Add(limit)
		for time.Now().Before(end) {
			c.dispatch("tick", time.Now())
			if c.status.code == code {
				return
			}
			if c.status.code == "failed" {
				t.Fatal(c.status)
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal(code, c.status)
	}
	await("partial", 45*time.Second)
	return &c, marker, await
}

func TestProcessHeatPause(t *testing.T) {
	c, marker, await := startThermalProcess(t, "VRAM_SIMULATED_PAUSE")
	original, initial := c.task, c.stats
	must(os.WriteFile(marker, nil, 0600))
	await("heat-pause", 12*time.Second)
	d := c.display(false, true)
	if d.Stats.HeldMiB != 2048 || d.Stats.Tiles != initial.Tiles || d.stateStyle().colour != "amber" ||
		c.task != original || original.stopping || c.cooling || c.thermalUsed || d.CanCheck {
		t.Fatal("lost hold during heat pause", c.status)
	}
	start := time.Now()
	must(os.Remove(marker))
	await("partial", 50*time.Second)
	if time.Since(start) < worker.HoldCoolInterval || c.task != original || original.stopping ||
		c.reportSession != initial.Session || c.stats.HeldMiB != initial.HeldMiB || c.stats.Tiles != initial.Tiles ||
		c.stats.HeatPaused || c.stats.Probes <= initial.Probes || !c.canCheck() {
		t.Fatal("expected a fresh probe on the same held buffers", c.status, c.stats)
	}
}

func TestProcessThermalRecovery(t *testing.T) {
	c, marker, await := startThermalProcess(t, "VRAM_SIMULATED_TRIP")
	first := c.reportSession
	original := c.task
	must(os.WriteFile(marker, nil, 0600))
	await("cooling", 12*time.Second)
	if c.display(false, true).Stats.HeldMiB != 0 || !strings.Contains(c.lastStop, "85 °C core") {
		t.Fatal(c.lastStop)
	}
	stoppedReport, e := os.ReadFile(filepath.Join(worker.ResultsBase(), first, "Report.html"))
	must(e)
	if !strings.Contains(string(stoppedReport), "Temperature limit reached") {
		t.Fatal("missing thermal report")
	}
	must(os.Remove(marker))
	start := time.Now()
	await("scan", 85*time.Second)
	if time.Since(start) < worker.CoolInterval || c.task == original || !original.ended() {
		t.Fatal("overlap or skipped cooldown")
	}
	await("partial", 45*time.Second)
	if c.reportSession == first || c.lastStop == "" || c.stats.HeldMiB != 2048 {
		t.Fatal("hold was not rediscovered")
	}
	must(os.WriteFile(marker, nil, 0600))
	await("failed", 12*time.Second)
	if !strings.Contains(c.status.detail, "85 °C core") || c.cooling || !c.due.IsZero() {
		t.Fatal(c.status)
	}
}

func TestManualNotificationPreview(t *testing.T) {
	for _, kind := range []string{"tick", "sleep", "alert", "late"} {
		c, _ := fixture()
		start := time.Now()
		c.dispatch("preview", start)
		c.dispatch("tick", start.Add(9*time.Second))
		if c.notice != "" {
			t.Fatal("preview before delay")
		}
		due := start.Add(10 * time.Second)
		want := ""
		switch kind {
		case "sleep":
			c.dispatch("sleep", due)
		case "alert":
			want = "Thermal alert"
			c.notice = want
		case "late":
			due = due.Add(10 * time.Second)
		case "tick":
			want = previewText
		}
		c.dispatch("tick", due)
		if c.notice != want || !c.previewAt.IsZero() || c.task != nil || !c.due.IsZero() {
			t.Fatal(kind, c.notice)
		}
		c.notice = ""
		c.dispatch("tick", due.Add(time.Second))
		if c.notice != "" {
			t.Fatal("preview repeated")
		}
	}
}
