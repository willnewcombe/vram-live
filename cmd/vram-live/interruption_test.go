//go:build simulation

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/willnewcombe/vram-live/internal/desktop"
	"github.com/willnewcombe/vram-live/internal/worker"
)

func scanningFixture(start worker.Origin, now time.Time) (*controller, *int) {
	c, n := fixture()
	c.login = start == worker.SignIn
	if start == worker.Wake {
		c.dispatch("wake-auto", now.Add(-wakeDelay))
		c.dispatch("tick", now)
	} else if start == worker.Manual {
		c.dispatch("rescan", now)
	} else {
		c.dispatch("start", now)
	}
	c.accept(update{"device-ready", ""}, now)
	c.accept(update{"scan", "Round 2"}, now)
	sendReading(c, now, worker.Stats{
		Session: "20010101-120000.123", Model: "RTX 3090 Ti", TotalMiB: 24576,
		Round: 2, Sweep: 3, ElapsedSeconds: 93, HeldMiB: 2048, Tiles: strings.Repeat(".", 128), CoreC: 55,
	})
	return c, n
}

func TestOneDesktopRetry(t *testing.T) {
	for _, start := range []worker.Origin{worker.AppLaunch, worker.SignIn, worker.Wake} {
		t.Run(string(start), func(t *testing.T) {
			now := time.Now()
			c, n := scanningFixture(start, now)
			if c.origin != start {
				t.Fatal("wrong trigger", c.origin)
			}
			c.dispatch("notify-ready", now)
			old := c.task
			old.news <- update{"desktop-interruption", string(desktop.Switch)}
			old.news <- update{"partial", "stale hold"}
			c.dispatch("tick", now)
			d := c.display(false, true)
			if !old.stopping || *n != 1 || d.Status.code != "queued" || d.Notify ||
				d.Stats.HeldMiB != 0 || d.Stats.Tiles != "" || d.Progress.percent != 0 || c.retried || c.thermalUsed {
				t.Fatal("old evidence, overlapping worker or unrelated retry budget changed", d)
			}
			close(old.done)
			c.dispatch("tick", now.Add(time.Second))
			if c.task == nil || c.task == old || *n != 2 || c.origin != worker.DesktopRetry ||
				c.status.code != "wait" || c.reportSession != "" || c.stats != (worker.Stats{}) {
				t.Fatal("retry did not start cleanly", c.status, c.stats)
			}
			c.accept(update{"device-ready", ""}, now)
			sendReading(c, now, worker.Stats{Model: "RTX 3090 Ti", TotalMiB: 24576, FreeMiB: 24500, CoreC: 55,
				Idle: worker.IdleReading{RequiredMiB: 22912, DesktopBusy: true, Reason: desktop.FullScreen}})
			d = c.display(false, false)
			hero, body, _, _ := d.hero()
			if !strings.Contains(hero.eyebrow, "RETRY") || !strings.Contains(body, "Full-screen") ||
				!strings.Contains(d.Progress.interruption, "Round 2 stopped at 01:33") || d.Progress.untilResult != "" ||
				!strings.Contains(d.tipDetail(), "One retry") || !panelHasText(makePanel(d, tabOverview, 0, 0), "One fresh scan when idle.", muted) {
				t.Fatal("missing retry status or premature countdown", d.Progress, hero, body)
			}
			c.accept(update{"desktop-interruption", string(desktop.Switch)}, now)
			if !c.task.stopping || !c.due.IsZero() || c.status.code != "failed" || *n != 2 {
				t.Fatal("second automatic attempt", c.status)
			}
		})
	}
}

func TestCancelDesktopRetry(t *testing.T) {
	for _, event := range []string{"pause", "stop"} {
		for _, launched := range []bool{false, true} {
			now := time.Now()
			c, n := scanningFixture(worker.SignIn, now)
			c.accept(update{"desktop-interruption", string(desktop.Presentation)}, now)
			if launched {
				close(c.task.done)
				c.dispatch("tick", now)
			}
			starts := *n
			job := c.task
			c.dispatch(event, now)
			close(job.done)
			c.dispatch("tick", now.Add(time.Minute))
			if !job.stopping || !c.due.IsZero() || c.interruption != "" || *n != starts {
				t.Fatal("failed to cancel", event, launched, c.status)
			}
		}
	}
}

func TestNoDesktopRetryOnFailure(t *testing.T) {
	for _, cause := range []string{"manual", "invalid reason", "missing sensor", "near heat", "hold", "lost", "cooldown", "fresh", "selection", "extended", "shifted", "scan only", "learning"} {
		t.Run(cause, func(t *testing.T) {
			now := time.Now()
			start := worker.AppLaunch
			if cause == "manual" {
				start = worker.Manual
			}
			c, n := scanningFixture(start, now)
			ev := update{"desktop-interruption", string(desktop.FullScreen)}
			switch cause {
			case "invalid reason":
				ev.detail = "untrusted"
			case "missing sensor":
				c.stats.CoreC = 0
			case "near heat":
				c.hot = true
			case "hold":
				c.status.code = "partial"
			case "lost":
				c.origin = worker.HoldRecovery
			case "cooldown":
				c.origin = worker.Cooling
			case "fresh":
				ev = update{"failed", "Error outside hold"}
			case "selection":
				c.learnOption = true
			case "extended":
				c.stats.ExtendedSeconds = 30
			case "shifted":
				c.stats.Shifted = true
			case "scan only":
				c.stats.ScanOnly = true
			case "learning":
				c.learnCard.Learning = true
			}
			c.accept(ev, now)
			if !c.task.stopping || !c.due.IsZero() || c.status.code != "failed" || *n != 1 || strings.Contains(c.notice, "untrusted") {
				t.Fatal("unexpected retry or untrusted status", c.status)
			}
		})
	}
}

// Real subprocess and worker protocol, simulated desktop and board. Interrupt
// the first scan, hold the foreground busy, then interrupt the new scan too.
func TestDesktopRetryProcess(t *testing.T) {
	if os.Getenv("VRAM_INTEGRATION") != "1" {
		t.Skip("set VRAM_INTEGRATION=1")
	}
	root := t.TempDir()
	marker := filepath.Join(root, "desktop")
	t.Setenv("LOCALAPPDATA", root)
	t.Setenv("VRAM_SIMULATED_DESKTOP", marker)
	t.Setenv("SIM", "loaded")
	c := controller{startJob: launchWorker}
	c.dispatch("start", time.Now())
	defer func() { c.dispatch("stop", time.Now()) }()
	wait := func(check func() bool) {
		t.Helper()
		end := time.Now().Add(30 * time.Second)
		for time.Now().Before(end) {
			c.dispatch("tick", time.Now())
			if check() {
				return
			}
			if c.status.code == "failed" && c.task == nil {
				break
			}
			time.Sleep(30 * time.Millisecond)
		}
		t.Fatal("timed out", c.status, c.stats)
	}
	scanning := func() bool { return c.status.code == "scan" && c.stats.Round == 1 }
	wait(scanning)
	first := c.reportSession
	must(os.WriteFile(marker, nil, 0600))
	wait(func() bool {
		return c.origin == worker.DesktopRetry && c.status.code == "wait" && c.stats.Idle.Reason == desktop.FullScreen
	})
	if c.reportSession != "" || c.stats.HeldMiB != 0 || c.stats.IdleChecks != 0 {
		t.Fatal("stale evidence", c.stats)
	}
	must(os.Remove(marker))
	wait(scanning)
	second := c.reportSession
	must(os.WriteFile(marker, nil, 0600))
	wait(func() bool { return c.task == nil && c.status.code == "failed" })
	if first == second || !c.due.IsZero() || !strings.Contains(c.status.detail, "Retry stopped") {
		t.Fatal("session reused or retry loop")
	}
	for id, origin := range map[string]string{first: "App launch", second: "Desktop retry"} {
		body, err := os.ReadFile(filepath.Join(worker.ResultsBase(), id, "Report.html"))
		if err != nil || !strings.Contains(string(body), "Trigger · "+origin) || !strings.Contains(string(body), "Full-screen activity") || !strings.Contains(string(body), "No active hold") {
			t.Fatal("missing interruption report", origin, err)
		}
	}
}

func TestDesktopRetryDoesNotChainRecoveries(t *testing.T) {
	for _, cause := range []string{"clock", "lost", "hold", "wake"} {
		t.Run(cause, func(t *testing.T) {
			now := time.Now()
			c, n := scanningFixture(worker.Wake, now)
			c.accept(update{"desktop-interruption", string(desktop.Unavailable)}, now)
			close(c.task.done)
			c.dispatch("tick", now)
			if *n != 2 || c.origin != worker.DesktopRetry {
				t.Fatal("expected a fresh retry")
			}
			switch cause {
			case "clock":
				c.dispatch("tick", now.Add(13*time.Second))
			case "lost":
				c.accept(update{"lost", "monitoring interrupted"}, now)
			case "hold":
				c.accept(update{"partial", "Main matched"}, now)
				c.accept(update{"lost", "monitoring interrupted"}, now)
				if c.origin != worker.HoldRecovery || c.status.code != "queued" || !c.retried {
					t.Fatal("healthy hold lost its own monitoring retry", c.status)
				}
				return
			case "wake":
				c.dispatch("wake-user", now.Add(time.Second))
				c.dispatch("wake", now.Add(2*time.Second))
				if c.task.stopping || c.origin != worker.DesktopRetry || *n != 2 {
					t.Fatal("duplicate wake replaced retry")
				}
				c.dispatch("sleep", now.Add(3*time.Second))
				close(c.task.done)
				c.dispatch("wake", now.Add(time.Minute))
				if c.origin != worker.Wake || c.status.code != "queued" || c.interruption != "" {
					t.Fatal("new wake retained old retry")
				}
				return
			}
			if c.status.code != "failed" || !c.due.IsZero() || *n != 2 {
				t.Fatal("chained automatic retries", c.status)
			}
		})
	}
}
