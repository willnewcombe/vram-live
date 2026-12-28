//go:build windows && amd64

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
	"unsafe"

	"github.com/willnewcombe/vram-live/internal/desktop"
	"github.com/willnewcombe/vram-live/internal/startup"
	"github.com/willnewcombe/vram-live/internal/updater"
	"github.com/willnewcombe/vram-live/internal/worker"
)

const appTitle = "VRAM Live 3.12"

func reportPath(name string) string {
	if !worker.ValidSessionName(name) {
		return ""
	}
	path := filepath.Join(worker.ResultsBase(), name, "Report.html")
	if f, err := os.Stat(path); err == nil && f.Mode().IsRegular() {
		return path
	}
	return ""
}
func (c *controller) menu(signIn *startup.Controller, changes updateView, wake wakePreference) trayView {
	notice := c.notice
	c.notice = ""
	d := c.display(signIn.Enabled(), reportPath(c.reportSession) != "")
	d.Updates = changes
	d.ShowOnWake, d.WakeUnavailable = wake.enabled(), wake.unavailable
	return trayView{
		Wake:    c.lastWake,
		Colour:  d.stateStyle().colour,
		Tip:     appTitle + " | " + d.caption() + " | " + d.tipDetail(),
		Notice:  notice,
		Display: d,
		Items:   c.menuItems(d, signIn.Registered()),
	}
}

func openResults() error {
	dir := worker.ResultsBase()
	if e := os.MkdirAll(dir, 0755); e != nil {
		return e
	}
	proc := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"), dir)
	if e := proc.Start(); e != nil {
		return e
	}
	go proc.Wait()
	return nil
}
func openReport(session string) error {
	path := reportPath(session)
	if path == "" {
		return fmt.Errorf("No completed report available yet")
	}
	return openLocalPage(path)
}

func openLocalPage(path string) error {
	verb, target := trayString("open"), trayString(path)
	r, _, _ := trayDLL("shell32").NewProc("ShellExecuteW").Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, 1)
	if int(r) <= 32 {
		return fmt.Errorf("Could not open %s. Open it from the results folder.", filepath.Base(path))
	}
	return nil
}

func application() {
	login := len(os.Args) == 2 && os.Args[1] == "--login"
	if len(os.Args) > 1 && !login {
		return
	}
	signIn, run := startup.Load(login)
	if !run {
		return
	}
	started := false
	var changes appUpdates
	var wake wakePreference
	var rollback func() error
	path, _ := os.Executable()
	prepare := func() bool {
		wake = loadWake(startup.ReadWake())
		api := updateBackend{gameBusy: desktop.GameBusy, read: startup.ReadUpdates, save: startup.SaveUpdates, check: updater.Check, download: updater.Download, install: updater.Install}
		rollback = changes.open(api, path, updater.CanInstall(), time.Now())
		return rollback == nil && !changes.unsafePath
	}
	c := controller{login: login, startJob: launchWorker}
	c.durationHistory = openTimingHistory()
	err := runTray(func(kind string, id int) trayView {
		started = true
		if changes.view.Restarting && kind != "tick" && !(kind == "command" && id == restartUpdatesID) {
			changes.cancelRestart()
		}
		if kind == "shutdown-pending" {
			return c.menu(&signIn, changes.view, wake)
		}
		if kind == "command" {
			switch id {
			case toggleWakeID:
				if !wake.toggle(startup.SaveWake) {
					c.notice = "Could not save the wake setting. The dashboard will stay closed after wake for this session."
				}
			case toggleUpdatesID, checkUpdatesID, installUpdatesID:
				changes.command(id, time.Now())
			case restartUpdatesID:
				changes.requestRestart(&c, time.Now())
			case updateReleasesID:
				// The only browser action is a deliberate click in Updates.
				if !openUpdateLink("https://github.com/willnewcombe/vram-live/releases", false) {
					changes.view.Detail = "Open github.com/willnewcombe/vram-live/releases for release notes."
				}
			case 1:
				if c.display(signIn.Enabled(), false).CanPause {
					kind = "pause"
					if c.paused {
						kind = "resume"
					}
				}
			case 2:
				if c.display(signIn.Enabled(), false).CanRescan {
					kind = "rescan"
				}
			case learnID:
				kind = "learn"
			case journalID:
				path, err := worker.OpenJournalPath()
				if err == nil {
					err = openLocalPage(path)
				}
				if err != nil {
					c.notice = err.Error()
				}
			case returnDefaultID:
				kind = "default"
			case 3:
				if err := openResults(); err != nil {
					c.notice = err.Error()
				}
			case 8:
				if err := openReport(c.reportSession); err != nil {
					c.notice = err.Error()
				}
			case 4:
				if c.holdProfile() {
					if err := signIn.Toggle(c.deviceReady); err != nil {
						c.notice = err.Error()
					}
				}
			case disablePreviousID:
				if c.stats.ScanOnly && signIn.Registered() {
					if err := signIn.DisableRegistered(); err != nil {
						c.notice = err.Error()
					} else {
						c.notice = "Previous VRAM Live sign-in turned off."
					}
				}
			case 6:
				job := c.task
				if c.holdProfile() && c.canCheck() && prefDialog(appTitle, "Run an optional hour of repeated checks on this hold? Save work and close games and OCCT first. Stay nearby. Sleep or pause cancels the check. It will not repeat automatically.", 0x04|0x30|0x100) == 6 &&
					job == c.task && c.holdProfile() && c.canCheck() {
					if _, e := job.pipe.Write([]byte("extended\n")); e != nil {
						c.failClosed("Could not contact the worker.")
					} else {
						c.status = update{"scan", "Preparing the extended check"}
						c.stats.Round, c.stats.Sweep = 0, 0
					}
				}
			case 10:
				if c.holdProfile() || c.learning() {
					kind = "notify-ready"
				}
			case 9:
				kind = "preview"
			}
		}
		now := time.Now()
		c.dispatch(kind, now)
		if kind == "tick" && !c.asleep {
			changes.tick(now)
			if changes.view.Restarting {
				rollback = changes.advanceRestart(&c, now)
				if rollback != nil || changes.unsafePath {
					// An explicit restart opens the dashboard even if the
					// previous instance originally started at sign-in.
					login = false
					return trayView{Colour: "quit"}
				}
			}
		}
		if kind == "stop" && c.task != nil {
			select {
			case <-c.task.done:
			case <-time.After(2200 * time.Millisecond):
				if c.task.cmd != nil && c.task.cmd.Process != nil {
					_ = c.task.cmd.Process.Kill()
				}
			}
		}
		if kind == "stop" {
			changes.close(id == 99 && (c.task == nil || c.task.ended()))
		}
		if kind != "stop" && c.holdProfile() {
			if err := signIn.AfterCheck(c.deviceReady, c.status.code); err != nil && c.notice == "" {
				c.notice = err.Error()
			}
		}
		c.startupHint = signIn.Hint()
		return c.menu(&signIn, changes.display(&c), wake)
	}, login, prepare)
	// Worker cleanup and the single-instance mutex must both precede
	// launching the newly installed image. Use the same verified handoff
	// for an explicit restart and recovery from an interrupted shutdown.
	if rollback != nil {
		err = changes.reopen(path, login, rollback, startReplacement)
	} else if changes.unsafePath {
		err = updater.ErrRestore
	}
	if err != nil && (!started || rollback != nil || changes.unsafePath) && !login && !desktop.GameBusy() {
		showV3(appTitle, fmt.Sprint(err))
	}
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--worker" {
		worker.Run()
		return
	}
	application()
}
