//go:build simulation

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
	for _, a := range []liveStats{{CoreC: 78}, {CoreC: 65, MemoryC: 92}} {
		c := controller{}
		c.updateHeat(liveStats{CoreC: 77, MemoryC: 91})
		if c.hot || c.notice != "" {
			t.Fatal("early warning")
		}
		c.updateHeat(a)
		if !c.hot || !strings.Contains(c.notice, "Stop GPU work") {
			t.Fatal(c.notice)
		}
		c.notice = ""
		c.updateHeat(liveStats{CoreC: 76, MemoryC: 89})
		if !c.hot {
			t.Fatal("warning flickered")
		}
		c.updateHeat(liveStats{CoreC: 75, MemoryC: 88})
		if c.hot {
			t.Fatal("warning stuck")
		}
		c.updateHeat(a)
		if !c.hot || c.notice != "" {
			t.Fatal("duplicate notification")
		}
	}
}

func TestCoolingGate(t *testing.T) {
	start := time.Unix(123456, 0)
	for _, cause := range []string{"core", "memory", "fullscreen", "gpu", "gap", "clock"} {
		var g coolGate
		for sec := 0; sec <= 120; sec += 2 {
			now := start.Add(time.Duration(sec) * time.Second)
			core, memory, idle, busy := 65, 80, true, false
			if sec == 58 {
				switch cause {
				case "core":
					core++
				case "memory":
					memory++
				case "fullscreen":
					busy = true
				case "gpu":
					idle = false
				case "gap":
					continue
				case "clock":
					now = now.Add(-10 * time.Second)
				}
			}
			if sec == 56 && cause == "gap" {
				continue
			}
			ready, detail := g.sample(now, core, memory, idle, busy, true)
			if ready != (sec == 120) {
				t.Fatalf("%s: %d %s", cause, sec, detail)
			}
		}
	}
	var gate coolGate
	for i := 0; i <= 70; i++ {
		ready, _ := gate.sample(start.Add(time.Duration(i)*time.Second), 60, 0, true, false, i == 70)
		if ready != (i == 70) {
			t.Fatal("input gate", i)
		}
	}
}

func thermalFixture() (*controller, *int, time.Time) {
	c, n := fixture()
	c.startCooling = func(now time.Time, required bool) (*job, error) { return c.startJob(now) }
	now := time.Now()
	c.dispatch("start", now)
	c.accept(update{"partial", "Main matched"}, now)
	c.stats = liveStats{HeldMiB: 2048, CoreC: 79}
	c.reportSession = "20010101-123456.789"
	return c, n, now
}
func TestReleaseAndRecoverOnce(t *testing.T) {
	c, starts, now := thermalFixture()
	old := c.task
	c.accept(update{"unverified", "new errors"}, now)
	c.accept(update{"thermal", "80 0"}, now)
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
	c.accept(update{"thermal", "80 88"}, now)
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
func TestThermalEligibilityAndSensorLoss(t *testing.T) {
	for _, phase := range []string{"live", "extra", "fresh", "scan", "caution"} {
		g := &monitorBoard{board: openGPU(), memoryC: 96}
		s := &test{gpu: g, live: phase != "scan", testingFresh: phase == "fresh", caution: phase == "caution"}
		if phase == "extra" {
			s.extraStart = time.Now()
		}
		func() {
			defer func() {
				trip, ok := recover().(thermalTrip)
				if !ok || trip.eligible != (phase == "live") || !s.caution {
					t.Fatal(phase, trip)
				}
			}()
			s.temperatures()
		}()
		g.close()
	}
	g := &monitorBoard{board: openGPU()}
	defer g.close()
	s := &test{gpu: g, memAvailable: true}
	expectStop(t, "sensor lost", func() { s.readSensors() })
	g.memoryC = -1
	expectStop(t, "invalid", func() { s.readSensors() })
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
func TestProcessThermalRecovery(t *testing.T) {
	if os.Getenv("VRAM_INTEGRATION") != "1" {
		t.Skip("set VRAM_INTEGRATION=1")
	}
	root := t.TempDir()
	marker := filepath.Join(root, "simulated-trip")
	t.Setenv("LOCALAPPDATA", root)
	t.Setenv("SIM", "loaded")
	t.Setenv("VRAM_SIMULATED_TRIP", marker)
	c := controller{startJob: launchWorker, startCooling: launchCooling}
	c.dispatch("start", time.Now())
	defer func() { c.dispatch("stop", time.Now()) }()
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
	first := c.reportSession
	original := c.task
	must(os.WriteFile(marker, nil, 0600))
	await("cooling", 12*time.Second)
	if c.display(false, true).Stats.HeldMiB != 0 || !strings.Contains(c.lastStop, "80 °C core") {
		t.Fatal(c.lastStop)
	}
	stoppedReport, e := os.ReadFile(filepath.Join(resultsBase(), first, "Report.html"))
	must(e)
	if !strings.Contains(string(stoppedReport), "Temperature limit reached") {
		t.Fatal("missing thermal report")
	}
	must(os.Remove(marker))
	start := time.Now()
	await("scan", 85*time.Second)
	if time.Since(start) < coolInterval || c.task == original || !original.ended() {
		t.Fatal("overlap or skipped cooldown")
	}
	await("partial", 45*time.Second)
	if c.reportSession == first || c.lastStop == "" || c.stats.HeldMiB != 2048 {
		t.Fatal("hold was not rediscovered")
	}
	must(os.WriteFile(marker, nil, 0600))
	await("failed", 12*time.Second)
	if !strings.Contains(c.status.detail, "80 °C core") || c.cooling || !c.due.IsZero() {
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
