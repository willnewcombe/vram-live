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

func autoMessage(code string, a worker.Stats) update {
	b, err := json.Marshal(a)
	must(err)
	return update{code, string(b)}
}

func TestAutomaticHandshake(t *testing.T) {
	now := time.Now()
	profile := worker.Stats{Model: "RTX 4060", TotalMiB: 8192, Learning: true}
	for _, origin := range []worker.Origin{worker.AppLaunch, worker.Manual, worker.Wake, worker.Diagnostic, worker.SignIn, worker.DesktopRetry, worker.HoldRecovery, worker.LearnWake, worker.Cooling} {
		for _, v := range []worker.Stats{profile, learnedSnapshot(), {Model: "RTX 3090 Ti", TotalMiB: 24576, Learning: true}, {Model: "RTX 4060", TotalMiB: 8192, ScanOnly: true}} {
			c, _ := fixture()
			c.dispatch("start", now)
			c.origin = origin
			c.accept(autoMessage("auto-learn", v), now)
			allowed := (origin == worker.AppLaunch || origin == worker.Manual) && v == profile
			if allowed != c.learning() || c.task.stopping == allowed {
				t.Fatal(origin, v, c.status)
			}
			if allowed {
				if c.stats != v || c.deviceReady || c.holdProfile() {
					t.Fatal("mismatched profile")
				}
				c.accept(autoMessage("auto-learn", v), now)
				if !c.task.stopping || c.status.code != "failed" {
					t.Fatal("duplicate accepted")
				}
			}
		}
	}
}

func TestAutomaticCleanBoundary(t *testing.T) {
	now := time.Now()
	profile := worker.Stats{Model: "RTX 4060", TotalMiB: 8192, Learning: true}
	for _, tc := range []string{"clean", "held", "fault", "short", "changed", "stale", "truncated", "incomplete-host", "wrong-stage"} {
		c, _ := fixture()
		c.dispatch("start", now)
		c.accept(autoMessage("auto-learn", profile), now)
		c.accept(update{"scan", "self check"}, now)
		d := diagnosticMismatch()
		d.Faulty = 0
		d.HostMS[0] = [4]int{100, 100, 100, 100}
		d.DeviceDone[0], d.DeviceMS[0] = 64, 640
		a := profile
		a.Session = d.Session
		a.Round = 1
		switch tc {
		case "held":
			a = learnedSnapshot()
			d.Session = a.Session
		case "short":
			d.Sweep--
		case "fault":
			d.Faulty = 1
		case "changed":
			d.Model = "RTX 4070"
		case "stale":
			d.Session = "20300215-112450.121"
		case "truncated":
			d.DeviceDone[0]--
		case "incomplete-host":
			d.HostMS[0][2] = 0
		case "wrong-stage":
			d.Stage = "Hold"
		}
		c.accept(autoMessage("stats", a), now)
		c.accept(autoMessage("sample-clean", d), now)
		if !c.task.stopping || !c.due.IsZero() || c.holdProfile() || c.deviceReady {
			t.Fatal(tc, c.status)
		}
		if tc != "clean" {
			if c.status.code != "failed" {
				t.Fatal(tc, c.status)
			}
			continue
		}
		display := c.display(false, true)
		st, body, _, _ := display.hero()
		if c.status.code != "clear" || c.learning() || c.canLearn() || !display.CanRescan || st.colour != "blue" ||
			strings.Contains(st.caption, "Scan only") || !strings.Contains(body, "No memory held") {
			t.Fatal(tc, c.status, st, body)
		}
		close(c.task.done)
		c.dispatch("rescan", now)
		if c.origin != worker.Manual || c.diagnosticOnly {
			t.Fatal("clean sample disabled automatic learning")
		}
	}
}

func TestDefaultLearningProcess(t *testing.T) {
	if os.Getenv("VRAM_INTEGRATION") != "1" {
		t.Skip("set VRAM_INTEGRATION=1 for process tests")
	}
	for _, tc := range []struct {
		sim, want string
		held      int
	}{
		{"learn-single", "learned", 272}, {"learn-small", "learned", 496}, {"scanonly", "clear", 0},
		{"learn-weak", "failed", 0}, {"learn-fresh", "failed", 0},
	} {
		t.Run(tc.sim, func(t *testing.T) {
			t.Setenv("SIM", tc.sim)
			t.Setenv("LOCALAPPDATA", t.TempDir())
			c := &controller{startJob: launchWorker}
			c.dispatch("start", time.Now())
			j := c.task
			defer func() {
				c.dispatch("stop", time.Now())
				select {
				case <-j.done:
				case <-time.After(12 * time.Second):
					t.Error("worker failed to exit")
				}
			}()
			deadline := time.Now().Add(45 * time.Second)
			for time.Now().Before(deadline) {
				c.dispatch("tick", time.Now())
				if c.task != nil && c.task != j || c.deviceReady || c.cooling || c.holdProfile() {
					t.Fatal("wrong path", c.status)
				}
				if c.status.code == "learned" || c.status.code == "clear" || c.status.code == "failed" || c.status.code == "faults" {
					break
				}
				time.Sleep(40 * time.Millisecond)
			}
			d := c.display(false, true)
			if c.status.code != tc.want || d.Stats.HeldMiB != tc.held || d.CanCheck || d.SignIn || (d.stateStyle().colour == "teal") != (tc.held > 0) {
				t.Fatal(c.status, d.Stats)
			}
			if tc.held > 0 && (!c.stats.LearnedResult() || !c.learning()) {
				t.Fatal("missing verified hold")
			}
			if tc.held == 0 && (!j.stopping || !c.due.IsZero()) {
				t.Fatal("worker still active")
			}
			dirs, err := filepath.Glob(filepath.Join(worker.ResultsBase(), "*", "Report.html"))
			if err != nil || len(dirs) != 1 {
				t.Fatal("expected a single discovery session", dirs, err)
			}
			data, err := os.ReadFile(dirs[0])
			if err != nil || !strings.Contains(string(data), "Learn &amp; hold") {
				t.Fatal("missing learning report", err)
			}
			if tc.want == "clear" && (!c.stats.DiagnosticResult(false) || !strings.Contains(string(data), "No memory held")) {
				t.Fatal("clean sample without a clear explanation")
			}
		})
	}
}

func TestCleanDiscoveryAfterWake(t *testing.T) {
	now := time.Now()
	for _, diagnostic := range []bool{false, true} {
		c, starts := fixture()
		c.stats = diagnosticMismatch()
		c.stats.Faulty = 0
		c.diagnosticOnly = diagnostic
		c.status = update{"clear", ""}
		c.dispatch("sleep", now)
		c.dispatch("wake-auto", now.Add(time.Minute))
		c.dispatch("tick", now.Add(2*time.Minute))
		d := c.display(false, true)
		if *starts != 0 || !c.paused || d.AutoDiscovery == diagnostic || strings.Contains(d.caption(), "Scan only") != diagnostic {
			t.Fatal("wake changed the selected mode or ran without a hold", c.status, d.caption())
		}
		c.dispatch("resume", now.Add(3*time.Minute))
		if *starts != 1 || (c.origin == worker.Diagnostic) != diagnostic || (c.origin == worker.Manual) == diagnostic {
			t.Fatal(c.origin)
		}
	}
}
