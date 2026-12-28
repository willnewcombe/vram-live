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

func TestDiagnosticBoundaries(t *testing.T) {
	for _, code := range []string{"held", "weak", "partial", "unverified", "clear", "faults", "device-ready", "lost"} {
		c, _ := fixture()
		now := time.Now()
		c.dispatch("start", now)
		c.stats = worker.Stats{Model: "RTX 4060", ScanOnly: true, TotalMiB: 8192}
		c.accept(update{code, "test"}, now)
		if c.status.code != "failed" || !c.task.stopping || !c.due.IsZero() || c.deviceReady {
			t.Fatal(code, c.status)
		}
	}
	c, n := fixture()
	now := time.Now()
	c.dispatch("start", now)
	c.dispatch("notify-ready", now)
	b, _ := json.Marshal(worker.Stats{Model: "RTX 4060", ScanOnly: true, TotalMiB: 8192})
	c.accept(update{"stats", string(b)}, now)
	if !c.stats.ScanOnly || c.readyRequested || c.canRequestReady() {
		t.Fatal("hold-only notification enabled")
	}
	c.dispatch("sleep", now)
	close(c.task.done)
	c.dispatch("wake-auto", now.Add(time.Minute))
	c.dispatch("tick", now.Add(2*time.Minute))
	if *n != 1 || !c.paused || !c.due.IsZero() {
		t.Fatal("diagnostic restarted on wake")
	}
	c.dispatch("resume", now.Add(3*time.Minute))
	if *n != 2 || c.origin != worker.Manual {
		t.Fatal("manual test failed to restart")
	}
}

func TestDiagnosticProcess(t *testing.T) {
	if os.Getenv("VRAM_INTEGRATION") != "1" {
		t.Skip("set VRAM_INTEGRATION=1 for process tests")
	}
	for _, tc := range []struct {
		sim, expected string
		login         bool
	}{
		{"scanonly", "clear", false}, {"scanbad", "faults", false}, {"scanonly", "failed", true},
	} {
		t.Run(tc.expected, func(t *testing.T) {
			t.Setenv("SIM", tc.sim)
			t.Setenv("LOCALAPPDATA", t.TempDir())
			c := &controller{startJob: launchWorker, login: tc.login}
			if tc.login {
				c.dispatch("start", time.Now())
			} else {
				c.diagnosticOnly = true
				c.dispatch("rescan", time.Now())
			}
			defer func() { c.dispatch("stop", time.Now()) }()
			deadline := time.Now().Add(30 * time.Second)
			for c.task != nil && time.Now().Before(deadline) {
				c.dispatch("tick", time.Now())
				if c.deviceReady || c.stats.HeldMiB != 0 || c.stats.Round > 1 || c.cooling {
					t.Fatal("unexpected hold behaviour", c.status, c.stats)
				}
				time.Sleep(40 * time.Millisecond)
			}
			if c.task != nil || c.status.code != tc.expected || !c.stats.ScanOnly || !c.due.IsZero() {
				t.Fatal(c.status, c.stats)
			}
			if tc.login {
				if c.reportSession != "" || !strings.Contains(c.status.detail, "start Learn & hold") {
					t.Fatal(c.status, c.reportSession)
				}
				return
			}
			if !c.stats.DiagnosticResult(tc.expected == "faults") {
				t.Fatal(c.stats)
			}
			if tc.expected == "faults" && c.stats.Faulty != 3 {
				t.Fatal(c.stats)
			}
			data, e := os.ReadFile(filepath.Join(worker.ResultsBase(), c.reportSession, "Report.html"))
			if e != nil || !strings.Contains(string(data), "Scan only") || !strings.Contains(string(data), c.stats.Model) ||
				strings.Contains(string(data), "Stopped early") || strings.Contains(string(data), "VRAM errors detected") != (tc.expected == "faults") {
				t.Fatal("unexpected diagnostic report", e, c.stats)
			}
		})
	}
}
