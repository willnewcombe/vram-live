//go:build windows && amd64

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
	"unsafe"
)

const title35 = "VRAM Live 3.5 beta"
const dashboardID = 7

func reportPath(name string) string {
	if !sessionName(name) {
		return ""
	}
	path := filepath.Join(resultsBase(), name, "Report.html")
	if f, err := os.Stat(path); err == nil && f.Mode().IsRegular() {
		return path
	}
	return ""
}
func (c *controller) menu(login bool) trayView {
	action := "Pause and release memory"
	if c.paused {
		action = "Resume and scan"
	}
	notice := c.notice
	c.notice = ""
	d := c.display(login, reportPath(c.reportSession) != "")
	st := d.stateStyle()
	view := trayView{Colour: st.colour, Tip: title35 + " | " + st.caption + " | " + c.status.detail, Notice: notice, Display: d, Items: []trayItem{
		{ID: dashboardID, Text: "Open dashboard"},
		{Text: st.caption, Disabled: true}, {Text: c.status.detail, Disabled: true}, {},
		{ID: 1, Text: action, Disabled: !d.CanPause},
		{ID: 2, Text: "Rescan when idle", Disabled: !d.CanRescan},
		{ID: 6, Text: "Run 60-minute check on this hold", Disabled: !d.CanCheck}, {},
		{ID: 8, Text: "Open latest report", Disabled: !d.Report},
		{ID: 3, Text: "Open results folder"},
		{ID: 4, Text: "Start at Windows sign-in", Checked: login},
		{ID: 10, Text: "Notify when ready", Checked: c.readyRequested, Disabled: !c.canRequestReady()},
		{ID: 9, Text: "Test silent notification in 10 seconds", Disabled: !c.previewAt.IsZero()},
		{ID: 5, Text: "Status guide"}, {},
		{ID: 99, Text: "Exit and release memory"},
	}}
	if c.lastStop != "" {
		view.Items = append(view.Items, trayItem{})
		copy(view.Items[4:], view.Items[3:])
		view.Items[3] = trayItem{Text: c.lastStop, Disabled: true}
	}
	return view
}

func openResults() error {
	dir := resultsBase()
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
	path, pathErr := startupLocation()
	startup, run := loadLogin(windowsLoginStore{}, path, pathErr, login)
	if !run {
		return
	}
	started := false
	c := controller{startJob: launchWorker, startCooling: launchCooling}
	err := runTray(func(kind string, id int) trayView {
		started = true
		if kind == "command" {
			switch id {
			case 1:
				if !c.asleep {
					kind = "pause"
					if c.paused {
						kind = "resume"
					}
				}
			case 2:
				if c.display(startup.on, false).CanRescan {
					kind = "rescan"
				}
			case 3:
				if err := openResults(); err != nil {
					c.notice = err.Error()
				}
			case 8:
				if err := openReport(c.reportSession); err != nil {
					c.notice = err.Error()
				}
			case 4:
				if err := startup.toggle(c.deviceReady); err != nil {
					c.notice = err.Error()
				}
			case 6:
				job := c.task
				if c.canCheck() && prefDialog(title35, "Run an optional hour of repeated checks on this hold? Save work and close games and OCCT first. Stay nearby. Sleep or pause cancels the check. It will not repeat automatically.", 0x04|0x30|0x100) == 6 &&
					job == c.task && c.canCheck() {
					if _, e := job.pipe.Write([]byte("extended\n")); e != nil {
						c.failClosed("Could not contact the worker.")
					} else {
						c.status = update{"scan", "Preparing the extended check"}
						c.stats.Round, c.stats.Sweep = 0, 0
					}
				}
			case 10:
				kind = "notify-ready"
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
		if kind != "stop" {
			if err := startup.afterCheck(c.deviceReady, c.status.code); err != nil && c.notice == "" {
				c.notice = err.Error()
			}
		}
		c.startupHint = startup.hint
		return c.menu(startup.on)
	}, login)
	if err != nil && !started && !login && !gameBusy() {
		showV3(title35, fmt.Sprint(err))
	}
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--worker" {
		workerMain()
		return
	}
	application()
}
