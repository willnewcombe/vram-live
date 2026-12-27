//go:build simulation

package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/willnewcombe/vram-live/internal/worker"
)

func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "--worker" {
		worker.Run()
		return
	}
	os.Exit(m.Run())
}
func fixture() (*controller, *int) {
	n := 0
	c := &controller{startJob: func(now time.Time, origin worker.Origin) (*job, error) {
		n++
		return &job{news: make(chan update, 10), done: make(chan struct{}), heartbeat: now}, nil
	}}
	return c, &n
}
func TestResumeFresh(t *testing.T) {
	c, n := fixture()
	now := time.Now()
	c.dispatch("start", now)
	old := c.task
	old.news <- update{"held", "1"}
	c.dispatch("tick", now.Add(time.Second))
	if c.status.code != "held" {
		t.Fatal("no hold")
	}
	c.dispatch("sleep", now.Add(2*time.Second))
	if !old.stopping || c.status.code != "sleep" {
		t.Fatal("stale evidence at suspend")
	}
	old.news <- update{"held", "late"}
	now = now.Add(5 * time.Minute)
	c.dispatch("wake", now)
	c.dispatch("wake", now.Add(time.Second))
	c.dispatch("tick", now.Add(12*time.Second))
	if *n != 1 || c.status.code != "queued" {
		t.Fatal("overlap or stale notification", c.status, *n)
	}
	close(old.done)
	c.dispatch("tick", now.Add(13*time.Second))
	if *n != 2 || c.task == old || c.status.code != "wait" {
		t.Fatal("no fresh worker")
	}
	c.dispatch("pause", now.Add(14*time.Second))
	close(c.task.done)
	c.dispatch("sleep", now.Add(15*time.Second))
	c.dispatch("wake", now.Add(60*time.Second))
	c.dispatch("tick", now.Add(2*time.Minute))
	if !c.paused || *n != 2 || c.task != nil {
		t.Fatal("pause lost")
	}
	c.dispatch("resume", now.Add(121*time.Second))
	if *n != 3 {
		t.Fatal("resume failed")
	}
	c.dispatch("stop", now.Add(122*time.Second))
	if !c.stopped || !c.task.stopping {
		t.Fatal("exit failed")
	}
}
func TestRecoveryOnce(t *testing.T) {
	c, n := fixture()
	now := time.Now()
	c.dispatch("start", now)
	for i := 0; i < 2; i++ {
		j := c.task
		j.news <- update{"lost", "probe mismatch"}
		close(j.done)
		c.dispatch("tick", now.Add(time.Second))
		if i == 0 && c.status.code != "queued" {
			t.Fatal(c.status)
		}
		now = now.Add(time.Minute)
		c.dispatch("tick", now)
	}
	if *n != 2 || c.status.code != "failed" || c.task != nil {
		t.Fatal(c.status, *n)
	}
}
func TestFailureNeverShowsHold(t *testing.T) {
	for _, cause := range []string{"crash", "failed", "gap", "heartbeat"} {
		c, n := fixture()
		now := time.Now()
		c.dispatch("start", now)
		c.task.news <- update{"held", "prior"}
		switch cause {
		case "gap":
			now = now.Add(12 * time.Second)
		case "crash":
			close(c.task.done)
		case "failed":
			c.task.news <- update{"failed", "overheat"}
		case "heartbeat":
			c.dispatch("tick", now)
			for i := 1; i <= 20; i++ {
				c.dispatch("tick", now.Add(time.Duration(i)*time.Second))
			}
			now = now.Add(21 * time.Second)
		}
		c.dispatch("tick", now)
		if *n != 1 || (c.status.code != "failed" && c.status.code != "queued") {
			t.Fatal(cause, c.status)
		}
	}
}
func TestHardFailureNeedsAnotherWake(t *testing.T) {
	for _, cause := range []string{"sleep + automatic", "missed automatic", "stamp only", "user only after sleep"} {
		t.Run(cause, func(t *testing.T) {
			c, n := fixture()
			now := time.Now()
			at := func(name string, second int) { c.dispatch(name, now.Add(time.Duration(second)*time.Second)) }
			at("start", 0)
			c.retried = true
			c.task.news <- update{"failed", "fresh memory failed"}
			close(c.task.done)
			at("tick", 1)
			at("tick", 31) // timer delay by itself cannot clear the failure
			at("wake-user", 32)
			if *n != 1 || c.status.code != "failed" || c.status.detail != "fresh memory failed" || !c.retried {
				t.Fatal(c.status, *n)
			}
			if cause != "stamp only" {
				at("sleep", 33)
			}
			switch cause {
			case "sleep + automatic":
				at("wake-auto", 60)
			case "missed automatic":
				at("tick", 60)
			case "stamp only":
				at("wake-stamp", 60)
			case "user only after sleep":
				at("wake-user", 60)
			}
			if c.status.code != "queued" || c.retried || c.asleep {
				t.Fatal(c.status, c.retried)
			}
			at("wake-auto", 61)
			at("tick", 71)
			if *n != 1 {
				t.Fatal("early start")
			}
			at("tick", 72)
			if *n != 2 || c.status.code != "wait" {
				t.Fatal(c.status, *n)
			}
			fresh := c.task
			c.retried = true
			at("wake-user", 90) // delayed user interaction
			at("wake", 91)
			if c.task != fresh || fresh.stopping || !c.retried || *n != 2 {
				t.Fatal("duplicate wake restarted worker")
			}
			fresh.news <- update{"failed", "worker error"}
			close(fresh.done)
			at("tick", 92)
			at("wake-user", 200)
			at("tick", 300)
			if c.status.code != "failed" || *n != 2 {
				t.Fatal("late user message reset failed status", c.status, *n)
			}
		})
	}
}
func TestWakeStampChangesOnce(t *testing.T) {
	var w wakeClock
	if w.sample(0, false) || w.sample(500, true) || w.sample(500, true) || w.sample(550, false) || w.sample(0, true) || w.sample(500, true) {
		t.Fatal("false wake")
	}
	if !w.sample(600, true) || w.sample(600, true) || !w.sample(640, true) {
		t.Fatal("wake stamp missed or repeated")
	}
}
func TestPowerFallbackKeepsPause(t *testing.T) {
	c, n := fixture()
	now := time.Now()
	c.dispatch("start", now)
	c.dispatch("pause", now)
	close(c.task.done)
	c.dispatch("sleep", now)
	for i := 1; i <= 20; i++ {
		c.dispatch("tick", now.Add(time.Duration(i)*time.Second))
	}
	c.dispatch("wake-stamp", now.Add(time.Minute))
	c.dispatch("tick", now.Add(2*time.Minute))
	if *n != 1 || c.asleep || !c.paused || c.task != nil || c.status.code != "paused" {
		t.Fatal("pause lost", c.status, *n)
	}
}
func TestSeparateRapidWakeCycles(t *testing.T) {
	c, n := fixture()
	now := time.Now()
	c.dispatch("start", now)
	close(c.task.done)
	c.dispatch("sleep", now)
	c.dispatch("wake-auto", now.Add(time.Second))
	c.dispatch("sleep", now.Add(4*time.Second))
	c.dispatch("wake-auto", now.Add(7*time.Second))
	c.dispatch("tick", now.Add(13*time.Second))
	if *n != 1 || c.asleep {
		t.Fatal("second suspend ignored")
	}
	c.dispatch("tick", now.Add(19*time.Second))
	if *n != 2 || c.task == nil {
		t.Fatal("new scan missing")
	}
}
func TestProcess(t *testing.T) {
	if os.Getenv("VRAM_INTEGRATION") != "1" {
		t.Skip("set VRAM_INTEGRATION=1 for process tests")
	}
	root := t.TempDir()
	t.Setenv("LOCALAPPDATA", root)
	t.Setenv("SIM", "loaded")
	c := &controller{startJob: launchWorker}
	c.dispatch("start", time.Now())
	defer func() { c.dispatch("stop", time.Now()) }()
	waitFor := func(code string, limit time.Duration) {
		t.Helper()
		deadline := time.Now().Add(limit)
		for time.Now().Before(deadline) {
			c.dispatch("tick", time.Now())
			if c.status.code == "failed" {
				t.Fatal(c.status)
			}
			if c.status.code == code {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal(code, c.status)
	}
	c.dispatch("notify-ready", time.Now())
	waitFor("partial", 45*time.Second)
	if !c.deviceReady || c.readyRequested || !strings.Contains(c.notice, "Partial match") {
		t.Fatal("missing preflight or requested readiness notification", c.deviceReady, c.readyRequested, c.notice)
	}
	previous := c.timings[0]
	if previous.seconds < 1 || previous.model != "RTX 3090 Ti" || c.reportSession == "" {
		t.Fatal("missing completed 3090 Ti scan timing or report", previous)
	}
	// Confirm that a sleeping card releases the first process before a fresh one.
	old := c.task
	c.dispatch("sleep", time.Now())
	select {
	case <-old.done:
	case <-time.After(12 * time.Second):
		t.Fatal("orphaned worker")
	}
	now := time.Now()
	c.dispatch("wake", now)
	c.dispatch("wake", now)
	waking := c.display(false, c.reportSession != "")
	if !waking.Progress.wake || waking.Progress.untilResult != estimatedTime(12+6+previous.seconds) ||
		waking.Report || waking.Stats.HeldMiB != 0 || waking.Stats.Tiles != "" || waking.Notify {
		t.Fatal("wake must reuse timing only", waking)
	}
	waitFor("wait", 20*time.Second)
	// Observe actual worker readings across the pipe before the rescan.
	waitFor("scan", 20*time.Second)
	if d := c.display(false, false); d.Progress.eta == "" || d.Progress.eta == "Estimating time" || d.Progress.untilResult != "" {
		t.Fatal("missing previous timing during wake rescan", d.Progress)
	}
	waitFor("partial", 55*time.Second)
	if c.task == old {
		t.Fatal("reused previous context")
	}
	current := c.task
	c.dispatch("stop", time.Now())
	select {
	case <-current.done:
	case <-time.After(12 * time.Second):
		t.Fatal("failed to exit")
	}
	files, e := filepath.Glob(filepath.Join(worker.ResultsBase(), "*.zip"))
	must(e)
	if len(files) != 2 {
		t.Fatal(files)
	}
	for _, f := range files {
		a, e := zip.OpenReader(f)
		must(e)
		if len(a.File) != 9 {
			t.Fatal(f)
		}
		a.Close()
	}
}

func must(e error) {
	if e != nil {
		panic(e)
	}
}
