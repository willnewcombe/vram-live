package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func (c *controller) menu(login bool) trayView {
	style := map[string][2]string{
		"failed":  {"red", "No valid hold"},
		"weak":    {"amber", "Rechecking changed evidence"},
		"partial": {"amber", "Second pattern unconfirmed"},
		"held":    {"teal", "Experimental hold"},
		"scan":    {"blue", "Scanning. Keep games closed"},
		"queued":  {"blue", "Waiting to rescan"},
		"wait":    {"blue", "Waiting for a quiet GPU"},
		"sleep":   {"gray", "Suspended"},
		"paused":  {"gray", "Paused"},
	}
	v := style[c.status.code]
	action := "Pause and release memory"
	if c.paused {
		action = "Resume and scan"
	}
	notice := c.notice
	c.notice = ""
	return trayView{Colour: v[0], Tip: "VRAM Live 3.1 | " + v[1] + " | " + c.status.detail, Notice: notice, Items: []trayItem{
		{Text: "VRAM Live 3.1 beta", Disabled: true},
		{Text: v[1], Disabled: true}, {Text: c.status.detail, Disabled: true}, {},
		{ID: 1, Text: action, Disabled: c.asleep},
		{ID: 2, Text: "Rescan when idle", Disabled: c.asleep || c.paused || c.status.code == "scan"},
		{ID: 6, Text: "Run 60-minute check on this hold", Disabled: c.task == nil || c.task.stopping || c.asleep || c.paused || (c.status.code != "held" && c.status.code != "partial")},
		{ID: 3, Text: "Open results folder"},
		{ID: 4, Text: "Start at Windows sign-in", Checked: login},
		{ID: 5, Text: "About and status help"}, {},
		{ID: 99, Text: "Exit and release memory"},
	}}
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
func application() {
	enabled := startupEnabled()
	if len(os.Args) == 2 && os.Args[1] == "--login" {
		if !enabled {
			return
		}
	} else if !confirmV3() {
		return
	}
	c := controller{startJob: launchWorker}
	err := runTray(func(kind string, id int) trayView {
		if kind == "command" {
			switch id {
			case 1:
				kind = "pause"
				if c.paused {
					kind = "resume"
				}
			case 2:
				kind = "rescan"
			case 3:
				if err := openResults(); err != nil {
					c.notice = err.Error()
				}
			case 4:
				if err := setStartupEnabled(!enabled); err != nil {
					c.notice = err.Error()
				} else {
					enabled = startupEnabled()
					if enabled {
						c.notice = "Enabled at sign-in for this user. Turn this off before moving the EXE."
					} else {
						c.notice = "Windows sign-in launch disabled."
					}
				}
			case 6:
				job := c.task
				if job != nil && !job.stopping && !c.paused && !c.asleep &&
					prefDialog("VRAM Live 3.1", "Run an optional hour of repeated checks on this hold? Save work and close games and OCCT first. Stay nearby. Sleep or pause cancels the check. It will not repeat automatically.", 0x04|0x30|0x100) == 6 &&
					job == c.task && !job.stopping && (c.status.code == "partial" || c.status.code == "held") {
					if _, e := job.pipe.Write([]byte("extended\n")); e != nil {
						c.failClosed("Could not contact the worker.")
					} else {
						c.status = update{"scan", "Preparing the extended check"}
					}
				}
			case 5:
				go showV3("VRAM Live 3.1 beta", "Blue    Waiting or scanning. Keep games closed.\r\nTeal    Both patterns recurred in the full pair. Still experimental.\r\nAmber    Incomplete evidence. Check details before OCCT. No gaming assurance.\r\nRed    No valid hold. Review the logs.\r\nGrey    Paused or suspended.\r\n\r\nWindows sleep is allowed. On wake the old session ends and a new one starts when the GPU is quiet. A hold cannot guarantee physical placement or data integrity.\r\n\r\nThe 60-minute check is optional and reuses this hold. Pause cancels it. Exit releases the hold. Disable sign-in before moving or deleting this program.")
			}
		}
		c.dispatch(kind, time.Now())
		if kind == "stop" && c.task != nil {
			select {
			case <-c.task.done:
			case <-time.After(1200 * time.Millisecond):
				if c.task.cmd != nil && c.task.cmd.Process != nil {
					_ = c.task.cmd.Process.Kill()
				}
			}
		}
		return c.menu(enabled)
	})
	if err != nil {
		showV3("VRAM Live 3.1 beta", fmt.Sprint(err))
	}
}
func main() {
	if len(os.Args) == 2 && os.Args[1] == "--worker" {
		workerMain()
		return
	}
	application()
}
