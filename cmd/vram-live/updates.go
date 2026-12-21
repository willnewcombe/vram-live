package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/willnewcombe/vram-live/internal/updater"
)

// The tray owns all mutable state. A request can only deliver a result to
// the mailbox it was given. Cancelling drops that mailbox, including any
// late replies from a previous request or from before a preference change.
type updateBackend struct {
	gameBusy func() bool
	read     func() (string, error)
	save     func(expected, next string) error
	check    func(context.Context) (updater.Release, error)
	download func(context.Context, updater.Release) ([]byte, error)
	install  func(updater.Release, []byte) (func() error, error)
}

type updateResult struct {
	release updater.Release
	data    []byte
	err     error
}

type appUpdates struct {
	unsafePath   bool
	api          updateBackend
	view         updateView
	prefs, scope string
	next         time.Time
	inbox        <-chan updateResult
	cancel       context.CancelFunc
	release      updater.Release
	data         []byte
}

const (
	updateInterval = 24 * time.Hour
	updateFolder   = "For updates, open VRAM-Live.exe in a writable local folder without admin rights."
	updateStorage  = "Update settings unavailable or changed. Reopen the app or use the ZIP."
	updateFailed   = "Could not install the update. Try Check now or use the latest ZIP."
)

// Only the choice and a receipt for an interrupted update go to HKCU.
// Bind a pending update to this version and folder without storing the
// local path. No setting provides a URL, command or trusted executable.
func updateScope(path string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(updater.CurrentTag+"\x00"+strings.ToLower(path))))
}
func validReceipt(parts []string) bool {
	if len(parts) != 4 || !strings.HasPrefix(parts[2], "v") || len(parts[2]) > 40 {
		return false
	}
	for _, v := range []string{parts[1], parts[3]} {
		if len(v) != 64 {
			return false
		}
		if _, err := hex.DecodeString(v); err != nil {
			return false
		}
	}
	return true
}
func autoChoice(on bool) string {
	if on {
		return "on"
	}
	return "off"
}
func (u *appUpdates) receipt(r updater.Release) string {
	return strings.Join([]string{autoChoice(u.view.Auto), u.scope, r.Tag, r.ExeSHA256}, "|")
}
func (u *appUpdates) save(next string) bool {
	if u.api.save(u.prefs, next) == nil {
		u.prefs = next
		return true
	}
	u.stopRequest()
	u.data = nil
	u.view = updateView{Auto: u.view.Auto, Blocked: true, Failed: true, Detail: updateStorage}
	return false
}
func (u *appUpdates) failure(reason string) {
	u.view = updateView{Auto: u.view.Auto, Blocked: u.view.Blocked, Failed: true, Detail: reason}
	u.release = updater.Release{}
	u.data = nil
}

// Called by the sole tray owner, before it starts any GPU worker. A
// successful recovery returns a rollback function for the Windows launcher.
func (u *appUpdates) open(api updateBackend, path string, permitted bool, now time.Time) func() error {
	*u = appUpdates{api: api, scope: updateScope(path)}
	saved, err := api.read()
	fields := strings.Split(saved, "|")
	if err != nil || (saved != "" && fields[0] != "on" && fields[0] != "off") ||
		(len(fields) > 1 && !validReceipt(fields)) {
		u.view = updateView{Blocked: true, Failed: true, Detail: updateStorage}
		return nil
	}
	u.prefs = saved
	u.view.Auto = fields[0] == "on"
	u.view.Detail = "Choose Check now to look for a newer beta on GitHub."
	if !permitted || path == "" {
		u.view.Blocked = true
		u.view.Detail = updateFolder
		return nil
	}
	if len(fields) > 1 && fields[1] == u.scope {
		// Only one recovery attempt. Take no code or verification criteria
		// from disk. A new release must never silently replace a manual choice.
		if !u.save(autoChoice(u.view.Auto)) {
			return nil
		}
		u.next = now.Add(updateInterval)
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		r, e := api.check(ctx)
		if e == nil && r.Tag == fields[2] && r.ExeSHA256 == fields[3] {
			data, e := api.download(ctx, r)
			if e == nil && ctx.Err() == nil && updater.VerifyExecutable(r, data) && u.unchanged() {
				// A shell handoff can show a Windows security prompt. When
				// a game is already in the foreground, stage for exit instead.
				if api.gameBusy() {
					u.view.Version = r.Tag
					u.release = r
					u.complete(now, updateResult{release: r, data: data})
					return nil
				}
				rollback, e := api.install(r, data)
				u.unsafePath = e == updater.ErrRestore
				if e == nil && rollback != nil {
					u.release = r
					return rollback
				}
			}
		}
		u.failure(updateFailed)
		return nil
	}
	if u.view.Auto {
		u.begin(now, updater.Release{})
	}
	return nil
}

func (u *appUpdates) unchanged() bool {
	saved, err := u.api.read()
	return err == nil && saved == u.prefs
}
func (u *appUpdates) stopRequest() {
	if u.cancel != nil {
		u.cancel()
	}
	u.cancel = nil
	u.inbox = nil
	u.view.Busy = false
}
func (u *appUpdates) begin(now time.Time, r updater.Release) {
	if u.view.Busy || u.view.Ready {
		return
	}
	u.next = now.Add(updateInterval)
	u.view = updateView{Auto: u.view.Auto, Blocked: u.view.Blocked, Busy: true, Version: r.Tag, Detail: "Looking for the latest VRAM Live beta on GitHub."}
	if r.Tag != "" {
		u.view.Detail = "Downloading the Windows ZIP and checking both SHA-256 hashes."
	}
	box := make(chan updateResult, 1)
	ctx, cancel := context.WithCancel(context.Background())
	u.inbox, u.cancel = box, cancel
	api := u.api
	go func() {
		result := updateResult{release: r}
		if r.Tag == "" {
			result.release, result.err = api.check(ctx)
		} else {
			result.data, result.err = api.download(ctx, r)
		}
		box <- result
	}()
}

func (u *appUpdates) complete(now time.Time, result updateResult) {
	downloading := u.view.Version != ""
	u.stopRequest()
	if result.err != nil {
		// All production errors crossing this boundary are fixed messages
		// from the feed. Never display a raw URL, filesystem or proxy error.
		u.failure("Could not verify the GitHub release. Check your connection and try again.")
		return
	}
	r := result.release
	if downloading {
		if r != u.release || !updater.VerifyExecutable(r, result.data) {
			u.failure("Verification failed. The existing app is unchanged.")
			return
		}
		if !u.save(u.receipt(r)) {
			return
		}
		u.data = result.data
		u.view.Ready = true
		u.view.Detail = "Download verified. Exit from the tray after playing to install it."
		return
	}
	u.release = r
	if r.Tag == "" {
		u.view.Detail = "No newer beta found. Checked " + now.Format("2 Jan at 15:04") + "."
		if u.view.Blocked {
			u.view.Detail = "No new beta. Use a writable local folder and standard permissions to update."
		}
		return
	}
	if u.view.Auto && !u.view.Blocked {
		u.begin(now, r)
		return
	}
	u.view.Available = true
	u.view.Version = r.Tag
	u.view.Detail = "Read the release notes or download this update for your next launch."
	if u.view.Blocked {
		u.view.Detail = updateFolder
	}
}

func (u *appUpdates) tick(now time.Time) {
	select {
	case result := <-u.inbox:
		u.complete(now, result)
	default:
	}
	if u.view.Auto && !u.view.Blocked && !u.view.Ready && !u.view.Busy && !now.Before(u.next) {
		u.begin(now, updater.Release{})
	}
}
func (u *appUpdates) command(id int, now time.Time) {
	v := u.view
	switch id {
	case toggleUpdatesID:
		if !v.Auto && (v.Busy || v.Blocked) {
			return
		}
		u.stopRequest()
		choice := autoChoice(!v.Auto)
		if v.Ready && !v.Auto {
			choice = "on" + strings.TrimPrefix(u.prefs, "off")
		}
		if !u.save(choice) {
			return
		}
		u.view.Auto = !v.Auto
		if v.Auto {
			u.data = nil
			u.release = updater.Release{}
			u.view = updateView{Blocked: v.Blocked, Detail: "Automatic updates are off. No update is queued."}
		} else if !v.Ready {
			u.begin(now, updater.Release{})
		}
	case checkUpdatesID:
		if !v.Ready && !v.Busy {
			u.begin(now, updater.Release{})
		}
	case installUpdatesID:
		if v.Auto || v.Busy {
			return
		}
		if v.Ready {
			if !u.save("off") {
				return
			}
			u.data = nil
			u.release = updater.Release{}
			u.view = updateView{Detail: "Update cancelled. Your current version is unchanged."}
		} else if v.Available && !v.Blocked && !v.Failed && v.Version != "" && v.Version == u.release.Tag {
			u.begin(now, u.release)
		}
	}
}

// Never swap the executable during a hold, on dashboard close, suspend,
// a worker restart or an OS shutdown deadline. A receipt lets us recover
// on the next launch. Only a deliberate tray exit can apply in this session.
func (u *appUpdates) close(cleanExit bool) {
	u.stopRequest()
	defer func() { u.data = nil; u.view.Ready = false }()
	if !cleanExit || !u.view.Ready || u.prefs != u.receipt(u.release) ||
		!updater.VerifyExecutable(u.release, u.data) || !u.unchanged() {
		return
	}
	if _, err := u.api.install(u.release, u.data); err == nil {
		u.save(autoChoice(u.view.Auto))
	}
}
