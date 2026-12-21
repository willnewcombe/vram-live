//go:build simulation

package main

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/willnewcombe/vram-live/internal/updater"
)

const exampleApp = `C:\Apps\VRAM Live\VRAM-Live.exe`

var updateNow = time.Date(2026, 12, 20, 9, 10, 0, 0, time.UTC)

type updateExample struct {
	saved                       string
	checks, downloads, installs int
	r                           updater.Release
	data                        []byte
	err, installErr             error
}

func exampleUpdates(saved string) *updateExample {
	// Minimal synthetic x64 GUI header. No executable code or real files.
	b := make([]byte, 512)
	copy(b, "MZ")
	binary.LittleEndian.PutUint32(b[60:], 128)
	h := b[128:]
	copy(h, "PE")
	for pos, value := range map[int]uint16{4: 0x8664, 6: 1, 20: 240, 22: 2, 24: 0x20b, 92: 2} {
		binary.LittleEndian.PutUint16(h[pos:], value)
	}
	r := updater.Release{Tag: "v99.1.0-beta.2", ExeSHA256: fmt.Sprintf("%x", sha256.Sum256(b)), ZipSHA256: strings.Repeat("1", 64)}
	return &updateExample{saved: saved, r: r, data: b}
}

func (e *updateExample) backend() updateBackend {
	return updateBackend{
		gameBusy: func() bool { return false },
		read:     func() (string, error) { return e.saved, nil },
		save: func(expected, next string) error {
			if expected != e.saved {
				return errors.New("changed")
			}
			e.saved = next
			return nil
		},
		check:    func(ctx context.Context) (updater.Release, error) { e.checks++; return e.r, e.err },
		download: func(ctx context.Context, r updater.Release) ([]byte, error) { e.downloads++; return e.data, e.err },
		install: func(r updater.Release, data []byte) (func() error, error) {
			e.installs++
			if e.installErr != nil {
				return nil, e.installErr
			}
			return func() error { return nil }, nil
		},
	}
}

func collectUpdate(t *testing.T, u *appUpdates, now time.Time) {
	t.Helper()
	for i := 0; i < 2 && u.view.Busy; i++ {
		select {
		case response := <-u.inbox:
			u.complete(now, response)
		case <-time.After(3 * time.Second):
			t.Fatal("update check stalled")
		}
	}
	if u.view.Busy {
		t.Fatal("extra request")
	}
}

func TestUpdatesManualAndDaily(t *testing.T) {
	e := exampleUpdates("")
	var u appUpdates
	if u.open(e.backend(), exampleApp, true, updateNow) != nil {
		t.Fatal("unexpected restart")
	}
	u.tick(updateNow.Add(48 * time.Hour))
	if e.saved != "" || u.view.Busy || u.view.Auto {
		t.Fatal("first run must stay offline")
	}
	u.command(checkUpdatesID, updateNow)
	u.command(checkUpdatesID, updateNow)
	collectUpdate(t, &u, updateNow)
	if !u.view.Available || e.downloads != 0 || e.checks != 1 {
		t.Fatal(u.view)
	}
	u.command(installUpdatesID, updateNow)
	collectUpdate(t, &u, updateNow)
	if !u.view.Ready || e.installs != 0 || e.downloads != 1 || strings.Contains(e.saved, exampleApp) {
		t.Fatal("manual download", u.view)
	}
	u.command(installUpdatesID, updateNow)
	u.close(true)
	if u.view.Ready || e.installs != 0 || e.saved != "off" {
		t.Fatal("cancellation failed")
	}
	e.r = updater.Release{}
	u.command(toggleUpdatesID, updateNow)
	collectUpdate(t, &u, updateNow)
	if !u.view.Auto || u.view.Ready || e.saved != "on" || e.checks != 2 {
		t.Fatal("enable", u.view)
	}
	u.tick(updateNow.Add(24*time.Hour - time.Second))
	if u.view.Busy {
		t.Fatal("checked too early")
	}
	u.tick(updateNow.Add(24 * time.Hour))
	collectUpdate(t, &u, updateNow.Add(24*time.Hour))
	if e.checks != 3 || u.view.Available || u.view.Ready {
		t.Fatal("scheduled check", u.view)
	}
}

func TestUpdatesOnlyApplyOnCleanExit(t *testing.T) {
	for _, mode := range []string{"normal", "cancel", "stale", "corrupt", "shutdown", "blocked", "network", "read-only", "failed swap"} {
		t.Run(mode, func(t *testing.T) {
			e := exampleUpdates("on")
			if mode == "network" {
				e.err = errors.New("private details")
			}
			var u appUpdates
			u.open(e.backend(), exampleApp, mode != "blocked", updateNow)
			if mode == "read-only" {
				e.saved = "off"
			}
			collectUpdate(t, &u, updateNow)
			if mode == "blocked" || mode == "network" || mode == "read-only" {
				if u.view.Ready || strings.Contains(u.view.Detail, "private") || (!u.view.Failed && !u.view.Blocked) {
					t.Fatal("failed open", u.view)
				}
			} else if !u.view.Ready || e.installs != 0 || e.downloads != 1 {
				t.Fatal("staging", u.view)
			}
			u.tick(updateNow.Add(26 * time.Hour))
			if e.installs != 0 {
				t.Fatal("installed mid-session")
			}
			switch mode {
			case "stale":
				e.saved = "off"
			case "corrupt":
				u.data[411] ^= 1
			case "cancel":
				u.command(toggleUpdatesID, updateNow)
			case "failed swap":
				e.installErr = errors.New("file in use")
			}
			u.close(mode != "shutdown")
			if mode == "normal" {
				if e.installs != 1 || e.saved != "on" {
					t.Fatal("normal exit did not apply")
				}
			} else if mode == "failed swap" {
				if e.installs != 1 || !strings.HasPrefix(e.saved, "on|") {
					t.Fatal("could not recover after swap failure")
				}
			} else if e.installs != 0 {
				t.Fatal("unexpected install")
			}
			if mode == "cancel" && e.saved != "off" {
				t.Fatal("automatic cancellation not saved")
			}
		})
	}
}

func TestUpdatesInterruptedShutdown(t *testing.T) {
	for _, mode := range []string{"verified", "offline", "changed", "moved", "forged", "custom path", "unrecoverable", "newer release"} {
		t.Run(mode, func(t *testing.T) {
			e := exampleUpdates("off")
			var first, next appUpdates
			first.open(e.backend(), exampleApp, true, updateNow)
			first.command(checkUpdatesID, updateNow)
			collectUpdate(t, &first, updateNow)
			first.command(installUpdatesID, updateNow)
			collectUpdate(t, &first, updateNow)
			first.close(false)
			if !strings.HasPrefix(e.saved, "off|") || e.installs != 0 {
				t.Fatal("missing receipt")
			}
			path := exampleApp
			switch mode {
			case "offline":
				e.err = errors.New("offline")
			case "changed":
				e.data[420] ^= 1
			case "moved":
				path = `C:\Other\VRAM-Live.exe`
			case "custom path":
				e.saved = "off|https://invalid.example/test.exe"
			case "forged":
				e.saved = strings.Replace(e.saved, e.r.ExeSHA256, strings.Repeat("0", 64), 1)
			case "unrecoverable":
				e.installErr = updater.ErrRestore
			case "newer release":
				e.r.Tag = "v99.1.0-beta.3"
			}
			rollback := next.open(e.backend(), path, true, updateNow)
			if mode == "verified" {
				if rollback == nil || e.installs != 1 || e.downloads != 2 || next.release != e.r || e.saved != "off" {
					t.Fatal("missing recovery", next.view)
				}
			} else if mode == "unrecoverable" {
				if rollback != nil || !next.unsafePath {
					t.Fatal("should block launch when restore fails")
				}
			} else if rollback != nil || e.installs != 0 {
				t.Fatal("stale receipt installed")
			}
			if (mode == "moved" || mode == "custom path") && e.checks != 1 {
				t.Fatal("wrong app performed network check")
			}
			if mode == "offline" && e.saved != "off" {
				t.Fatal("recovery loop")
			}
		})
	}
}

func TestUpdatesIgnoreLateResponse(t *testing.T) {
	e := exampleUpdates("on")
	backend := e.backend()
	backend.check = func(ctx context.Context) (updater.Release, error) { <-ctx.Done(); return e.r, nil }
	var u appUpdates
	u.open(backend, exampleApp, true, updateNow)
	old := u.inbox
	u.command(toggleUpdatesID, updateNow)
	select {
	case <-old:
	case <-time.After(time.Second):
		t.Fatal("pending request was not cancelled")
	}
	u.tick(updateNow.Add(96 * time.Hour))
	if u.view.Auto || u.view.Ready || u.view.Busy || u.view.Available || u.inbox != nil || e.saved != "off" || e.downloads != 0 {
		t.Fatal("late response applied", u.view)
	}
}

func TestUpdatesNoLaunchDuringGame(t *testing.T) {
	e := exampleUpdates("on")
	var a, b appUpdates
	a.open(e.backend(), exampleApp, true, updateNow)
	collectUpdate(t, &a, updateNow)
	a.close(false)
	backend := e.backend()
	backend.gameBusy = func() bool { return true }
	if b.open(backend, exampleApp, true, updateNow) != nil || !b.view.Ready || e.installs != 0 {
		t.Fatal("launched or dropped pending update during a game")
	}
	b.close(true)
	if e.installs != 1 {
		t.Fatal("did not apply on explicit exit")
	}
}
