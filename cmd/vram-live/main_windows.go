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
	"github.com/willnewcombe/vram-live/internal/worker"
)

const appTitle = "VRAM Live 3.7 beta"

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
func (c *controller) menu(signIn *startup.Controller) trayView {
	notice := c.notice
	c.notice = ""
	d := c.display(signIn.Enabled(), reportPath(c.reportSession) != "")
	st := d.stateStyle()
	return trayView{
		Colour:  st.colour,
		Tip:     appTitle + " | " + st.caption + " | " + c.status.detail,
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
	verb, target := trayString("open"), trayString(path)
	r, _, _ := trayDLL("shell32").NewProc("ShellExecuteW").Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, 1)
	if int(r) <= 32 {
		return fmt.Errorf("Could not open Report.html. Open it from the results folder.")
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
	c := controller{automatic: login, startJob: launchWorker, startLearning: launchLearning, startAutomatic: launchAutomatic, startCooling: launchCooling}
	err := runTray(func(kind string, id int) trayView {
		started = true
		if kind == "command" {
			switch id {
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
		c.dispatch(kind, time.Now())
		if kind == "stop" && c.task != nil {
			select {
			case <-c.task.done:
			case <-time.After(2200 * time.Millisecond):
				if c.task.cmd != nil && c.task.cmd.Process != nil {
					_ = c.task.cmd.Process.Kill()
				}
			}
		}
		if kind != "stop" && c.holdProfile() {
			if err := signIn.AfterCheck(c.deviceReady, c.status.code); err != nil && c.notice == "" {
				c.notice = err.Error()
			}
		}
		c.startupHint = signIn.Hint()
		return c.menu(&signIn)
	}, login)
	if err != nil && !started && !login && !desktop.GameBusy() {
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
