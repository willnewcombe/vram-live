package main

import (
	"errors"
	"time"

	"github.com/willnewcombe/vram-live/internal/updater"
)

const (
	readyDetail = "Download verified. Close games first. Restarting ends your current test or hold."
	restartBusy = "Download verified. You can wait until later. Restarting ends the current test or hold."
)

// A click is a one-shot request, never a saved preference. Check the actual
// foreground again on click and immediately before installing. A disabled
// button from an older dashboard frame cannot authorise a restart.
func (u *appUpdates) display(c *controller) updateView {
	v := u.view
	if v.canRestart() && (c.asleep || c.stopped || u.api.gameBusy()) {
		v.RestartBlocked = true
		v.Detail = restartBusy
	}
	return v
}

func (u *appUpdates) verified() bool {
	return u.view.Ready && !u.view.Busy && !u.view.Blocked && !u.view.Failed &&
		u.view.Version == u.release.Tag && u.prefs == u.receipt(u.release) &&
		updater.VerifyExecutable(u.release, u.data) && u.unchanged()
}

func (u *appUpdates) requestRestart(c *controller, now time.Time) {
	if !u.display(c).canRestart() {
		return
	}
	// Do not release a working hold for a cancelled or damaged download.
	if !u.verified() {
		u.failure("Update changed. Check again. Your current session is unchanged.")
		return
	}
	u.restartAt = now
	u.view.Restarting = true
	u.view.Detail = "Stopping the GPU worker and releasing memory before installing the verified update."
	c.dispatch("pause", now)
}

func (u *appUpdates) cancelRestart() {
	if u.view.Restarting {
		u.view.Restarting = false
		u.view.Detail = "Restart cancelled. Close games and try again, or resume testing from Overview."
	}
}

// The tray timer keeps running during worker teardown. Never swap while a
// worker is alive, after a suspension or long gap, or on a later idle tick
// following a blocked attempt. A new attempt always requires a new click.
func (u *appUpdates) advanceRestart(c *controller, now time.Time) func() error {
	if !u.view.Restarting {
		return nil
	}
	// A sleep can advance wall time without advancing the monotonic clock.
	wall, elapsed := now.Round(0).Sub(u.restartAt.Round(0)), now.Sub(u.restartAt)
	if !c.paused || c.asleep || c.stopped || wall < 0 || elapsed < 0 ||
		wall >= 10*time.Second || elapsed >= 10*time.Second || u.api.gameBusy() {
		u.cancelRestart()
		return nil
	}
	if c.task != nil {
		return nil
	}
	u.view.Restarting = false
	undo, err := u.apply()
	if err != nil && !u.unsafePath && u.view.Ready {
		u.view.Detail = "Install failed. VRAM Live is paused. Try again or resume from Overview."
	}
	return undo
}

// The tray still owns the single-instance mutex here. A successful swap
// returns its immediate rollback, which the caller keeps until shell launch.
func (u *appUpdates) apply() (func() error, error) {
	if !u.verified() {
		u.failure("Update changed. Check again before installing.")
		return nil, errors.New("unverified update")
	}
	undo, err := u.api.install(u.release, u.data)
	if err != nil {
		u.unsafePath = err == updater.ErrRestore
		return nil, err
	}
	if undo == nil {
		u.unsafePath = true
		return nil, updater.ErrRestore
	}
	u.data = nil
	u.view.Ready = false
	u.save(autoChoice(u.view.Auto))
	return undo, nil
}

// Call only after the old tray has been destroyed and its mutex released.
// No new worker can be launched from the old process after a successful swap.
func (u *appUpdates) reopen(path string, login bool, undo func() error, start func(string, updater.Release, bool) bool) error {
	if start(path, u.release, login) {
		return nil
	}
	if err := undo(); err != nil {
		return err
	}
	return errors.New("Windows could not open the update. Your previous app was restored. Open it again when ready.")
}
