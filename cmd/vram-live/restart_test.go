//go:build simulation

package main

import (
	"errors"
	"testing"
	"time"

	"github.com/willnewcombe/vram-live/internal/updater"
)

func readyUpdate(t *testing.T, auto bool) (*appUpdates, *updateExample) {
	t.Helper()
	e := exampleUpdates(autoChoice(auto))
	var u appUpdates
	u.open(e.backend(), exampleApp, true, updateNow)
	if !auto {
		u.command(checkUpdatesID, updateNow)
		collectUpdate(t, &u, updateNow)
		u.command(installUpdatesID, updateNow)
	}
	collectUpdate(t, &u, updateNow)
	if !u.view.canRestart() || e.installs != 0 {
		t.Fatal("expected verified download without install", u.view)
	}
	return &u, e
}

func TestRestartWaitsForWorker(t *testing.T) {
	for _, auto := range []bool{false, true} {
		u, e := readyUpdate(t, auto)
		j := &job{done: make(chan struct{})}
		c := controller{task: j, status: update{code: "held"}}
		u.requestRestart(&c, updateNow)
		if !c.paused || !j.stopping || !u.view.Restarting || u.view.canRestart() {
			t.Fatal("restart did not request a single worker stop")
		}
		// A double click cannot extend the deadline or toggle a setting.
		later := updateNow.Add(time.Second)
		u.requestRestart(&c, later)
		u.command(toggleUpdatesID, later)
		if u.advanceRestart(&c, later) != nil || e.installs != 0 || !u.restartAt.Equal(updateNow) || u.view.Auto != auto {
			t.Fatal("installed early or changed preference")
		}
		close(j.done)
		c.dispatch("tick", later)
		undo := u.advanceRestart(&c, later)
		if undo == nil || e.installs != 1 || e.saved != autoChoice(auto) || u.view.Ready || u.view.Restarting || len(u.data) != 0 {
			t.Fatal("install", u.view, e.installs, e.saved)
		}
		c.dispatch("stop", later)
		u.close(false)
		calls := 0
		err := u.reopen(exampleApp, false, undo, func(path string, r updater.Release, login bool) bool {
			calls++
			return path == exampleApp && r == e.r && !login && c.stopped
		})
		if err != nil || calls != 1 || e.installs != 1 || u.advanceRestart(&c, later) != nil {
			t.Fatal("wrong handoff or duplicate install", err, calls)
		}
	}
}

func TestRestartBeforeRelease(t *testing.T) {
	for _, reason := range []string{"not ready", "stale", "corrupt", "cancel", "blocked", "game", "asleep", "closed"} {
		t.Run(reason, func(t *testing.T) {
			u, e := readyUpdate(t, false)
			c := controller{task: &job{done: make(chan struct{})}, status: update{code: "held"}}
			switch reason {
			case "not ready":
				u.view.Ready = false
			case "stale":
				e.saved = "on"
			case "corrupt":
				u.data[411] ^= 1
			case "cancel":
				u.command(installUpdatesID, updateNow)
			case "blocked":
				u.view.Blocked = true
			case "game":
				u.api.gameBusy = func() bool { return true }
				if u.display(&c).canRestart() {
					t.Fatal("button enabled during game")
				}
			case "asleep":
				c.asleep = true
			case "closed":
				c.stopped = true
			}
			u.requestRestart(&c, updateNow)
			if u.view.Restarting || c.paused || c.task.stopping || c.status.code != "held" || e.installs != 0 {
				t.Fatal("unexpected hold release or install")
			}
		})
	}
}

func TestInterruptedRestart(t *testing.T) {
	for _, reason := range []string{"busy", "sleep", "timeout", "clock reversal", "resume", "preference", "tamper", "install", "restore", "shutdown"} {
		t.Run(reason, func(t *testing.T) {
			u, e := readyUpdate(t, true)
			var c controller
			u.requestRestart(&c, updateNow)
			now := updateNow.Add(time.Second)
			want := 0
			switch reason {
			case "busy":
				u.api.gameBusy = func() bool { return true }
			case "sleep":
				c.asleep = true
			case "timeout":
				now = updateNow.Add(10 * time.Second)
			case "clock reversal":
				now = updateNow.Add(-time.Second)
			case "resume":
				c.paused = false
			case "preference":
				e.saved = "off"
			case "tamper":
				u.data[511] ^= 1
			case "install":
				want, e.installErr = 1, errors.New("busy")
			case "restore":
				want, e.installErr = 1, updater.ErrRestore
			case "shutdown":
				u.close(false)
			}
			if u.advanceRestart(&c, now) != nil || u.view.Restarting || e.installs != want || u.unsafePath != (reason == "restore") {
				t.Fatal("unexpected install or handoff", e.installs, u.view)
			}
			u.api.gameBusy = func() bool { return false }
			c.paused, c.asleep = true, false
			if u.advanceRestart(&c, now.Add(time.Second)) != nil || e.installs != want {
				t.Fatal("silent deferred restart")
			}
			if reason == "busy" || reason == "install" {
				e.installErr = nil
				u.requestRestart(&c, now)
				if u.advanceRestart(&c, now.Add(time.Second)) == nil || e.installs != want+1 {
					t.Fatal("could not retry after explicit click")
				}
			}
		})
	}
}

func TestRestartShellRefusal(t *testing.T) {
	for _, failure := range []error{nil, updater.ErrRestore} {
		u, _ := readyUpdate(t, false)
		calls := 0
		err := u.reopen(exampleApp, false, func() error {
			calls++
			return failure
		}, func(string, updater.Release, bool) bool { return false })
		if err == nil || calls != 1 || (failure != nil && err != failure) {
			t.Fatal("launch refusal or rollback failure ignored", err, calls)
		}
	}
}
