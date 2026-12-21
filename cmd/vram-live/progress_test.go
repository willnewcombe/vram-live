//go:build simulation

package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/willnewcombe/vram-live/internal/worker"
)

func TestOverallProgressAllModes(t *testing.T) {
	for _, mode := range []string{"scan", "hold", "learn"} {
		t.Run(mode, func(t *testing.T) {
			a := worker.Stats{ScanOnly: mode == "scan", Learning: mode == "learn"}
			rounds := 2
			if a.ScanOnly {
				rounds = 1
			}
			prev := 0
			check := func() {
				v := scanProgress(a, scanTiming{})
				if v.percent < prev || v.percent >= 100 || v.eta == "" {
					t.Fatalf("from %d to %+v at %+v", prev, v, a)
				}
				prev = v.percent
			}
			for r := 0; r < rounds; r++ {
				a.Round, a.Sweep = r+1, 0
				check()
				for j, ms := range []int{18000, 18000, 10000, 10000} {
					a.Sweep = j + 1
					before := prev
					for i := 0; i <= 1000; i += 50 {
						a.PartPermille = i
						check()
					}
					if prev == before {
						t.Fatal("slow sweep did not advance")
					}
					a.PartPermille = 0
					a.HostMS[r][j] = ms
					check()
				}
				for i := 0; i < 64; i++ {
					a.Sweep = i + 5
					check()
					a.DeviceDone[r]++
					a.DeviceMS[r] += 85
					check()
				}
				if r == 0 && rounds == 2 {
					a.HeldMiB = 1024
					check()
				}
			}
			a.Stage = "Held alone"
			if a.ScanOnly {
				a.Stage = "Test complete"
			}
			check()
			if v := scanProgress(a, scanTiming{}); v.eta != "Final checks" || v.percent < 95 {
				t.Fatal(v)
			}
		})
	}
}

func TestScanEstimatesAfterWake(t *testing.T) {
	now := time.Now()
	c, _ := fixture()
	c.dispatch("start", now)
	c.status = update{"scan", "Starting"}
	c.stats = worker.Stats{Model: "RTX 3090 Ti", TotalMiB: 24576, Round: 1, Sweep: 1, PartPermille: 500}
	show := func() displayState { return c.display(false, false) }
	if d := show(); d.Progress.eta != "Estimating time" || d.Progress.percent < 1 {
		t.Fatal(d.Progress)
	}
	for _, tc := range []struct {
		part int
		text string
	}{{399, "Writing a test pattern"}, {400, "Reading back and checking"}} {
		c.stats.PartPermille = tc.part
		p := makePanel(show(), tabOverview, 0, 0)
		if !panelHasText(p, tc.text, ink) || panelHasText(p, "0 of 136", ink) {
			t.Fatal("expected current activity during a long sweep", tc.text)
		}
	}
	c.stats.HostMS[0][0] = 18000
	c.stats.Sweep = 2
	c.stats.PartPermille = 0
	if d := show(); d.Progress.eta != "About 1 min 50 s left" || !strings.Contains(d.caption(), d.Progress.eta) || !strings.Contains(d.tipDetail(), "Looking for errors") {
		t.Fatal(d.caption())
	}
	for i := 0; i < 2; i++ {
		c.stats.HostMS[i] = [4]int{18000, 18000, 10000, 10000}
		c.stats.DeviceDone[i], c.stats.DeviceMS[i] = 64, 6000
	}
	c.stats.Stage, c.stats.Round, c.stats.Sweep, c.stats.HeldMiB, c.stats.Pairs, c.stats.ElapsedSeconds = "Hold", 2, 68, 2048, 1, 131
	c.accept(update{"partial", "verified"}, now)
	if d := show(); d.Progress != (scanView{}) || d.visualCode() != "partial" {
		t.Fatal("stale progress on hold")
	}
	old := c.task
	c.dispatch("sleep", now)
	close(old.done)
	now = now.Add(5 * time.Minute)
	c.dispatch("wake", now)
	for _, n := range []int{0, 3, 11} {
		c.dispatch("tick", now.Add(time.Duration(n)*time.Second))
		d := show()
		p := makePanel(d, tabOverview, 0, 0)
		if !d.Progress.wake || d.Progress.untilResult != estimatedTime(12-n+6+131) || d.Progress.eta != "" || !panelHasText(p, "Waking up", ink) || !panelHasText(p, "Last scan took 02:11", muted) || !strings.Contains(d.caption(), fmt.Sprintf("in %d s", 12-n)) {
			t.Fatal(d.caption(), d.Progress)
		}
	}
	c.dispatch("tick", now.Add(wakeDelay))
	c.stats = worker.Stats{Model: "RTX 3090 Ti", TotalMiB: 24576, FreeMiB: 23000, IdleChecks: 2, Idle: worker.IdleReading{RequiredMiB: 22912}}
	if d := show(); d.Progress.eta != "" || !strings.Contains(d.tipDetail(), "if idle") || d.Stats.HeldMiB != 0 {
		t.Fatal(d)
	}
	c.stats.IdleChecks = 0
	c.stats.Idle.DesktopBusy = true
	if d := show(); !strings.Contains(d.tipDetail(), "full-screen") || d.Progress.eta != "" || d.Progress.untilResult != "" {
		t.Fatal(d)
	}
	c.stats.Idle = worker.IdleReading{}
	c.status = update{"scan", "Self-checking GPU"}
	d := show()
	if d.Progress.percent != 0 || d.Progress.eta != "About 2 min 10 s left" || !d.CanNotify || d.Notify {
		t.Fatal(d)
	}
	c.dispatch("notify-ready", now.Add(wakeDelay))
	d = show()
	p := makePanel(d, tabOverview, 0, 0)
	if !d.Notify || p.hit(402, 350) != 10 || !panelHasText(p, "Cancel notification", ink) {
		t.Fatal("missing alert control")
	}
	c.stats.TotalMiB--
	if show().Progress.eta != "Estimating time" {
		t.Fatal("different card reused timings")
	}
	c.stats.TotalMiB++
	c.stats.Learning = true
	if show().Progress.eta != "Estimating time" {
		t.Fatal("different mode reused timings")
	}
	c.stats.Learning = false
	c.hot = true
	if d := show(); d.showProgress() || d.Progress.eta != "" || d.visualCode() != "hot" {
		t.Fatal("hid heat warning")
	}
	c.dispatch("pause", now.Add(13*time.Second))
	if d := show(); d.Progress != (scanView{}) || d.Notify || d.CanNotify {
		t.Fatal("stale scan details after pause")
	}
}

func TestOptionalAndWakeControls(t *testing.T) {
	for _, n := range []int{0, 15, 1800, 3599, 3600, 4000} {
		v := extendedProgress(n)
		if v.percent != min(99, n*100/3600) || (v.eta == "Finishing round") != (n >= 3600) {
			t.Fatal(v)
		}
	}
	for _, learn := range []bool{false, true} {
		d := displayState{Stats: worker.Stats{Learning: learn, Model: "RTX 3090 Ti"}, ShowOnWake: true}
		y := 350
		if learn {
			y = 260
		}
		p := makePanel(d, tabControls, 0, 0)
		if p.hit(430, y) != toggleWakeID || !panelHasText(p, "Show dashboard after wake", ink) {
			t.Fatal("missing wake switch")
		}
		d.WakeUnavailable = true
		p = makePanel(d, tabControls, 0, 0)
		if p.hit(430, y) != 0 {
			t.Fatal("unavailable wake setting enabled")
		}
	}
}

func TestWaitReasonsOnOverviewAndTray(t *testing.T) {
	for _, mode := range []string{"3090 Ti", "scan only", "learn"} {
		a := worker.Stats{Model: "RTX 3090 Ti", TotalMiB: 24576, CoreC: 55, MemoryC: 67}
		a.Idle.RequiredMiB = 22912
		if mode != "3090 Ti" {
			a.Model, a.TotalMiB = "RTX 4060", 8192
			a.ScanOnly, a.Learning = mode == "scan only", mode == "learn"
			a.Idle.RequiredMiB = 6144
		}
		for _, tc := range []struct {
			name, heading, tip     string
			available, load, count int
			busy                   bool
		}{
			{"load", "GPU is busy", "40%", 640, 40, 0, false},
			{"limit", "GPU is busy", "below 25%", 0, 25, 0, false},
			{"VRAM", "More VRAM needed", "1 MiB more", -1, 24, 0, false},
			{"both", "GPU and VRAM busy", "35%", -320, 35, 0, false},
			{"desktop", "Waiting for the desktop", "full-screen", -320, 35, 0, true},
			{"quiet", "GPU settling", "if idle", 0, 24, 2, false},
		} {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				c, _ := fixture()
				c.dispatch("start", time.Now())
				c.stats = a
				c.stats.Idle.LoadPercent, c.stats.Idle.DesktopBusy = tc.load, tc.busy
				c.stats.FreeMiB, c.stats.IdleChecks = a.Idle.RequiredMiB+tc.available, tc.count
				if a.Learning {
					c.learnCard = a
				}
				c.timings[timingSlot(a)] = scanTiming{model: a.Model, size: a.TotalMiB, seconds: 110}
				// A stale status from the preceding tick cannot override a newer sample.
				c.status = update{"wait", "Waiting for the desktop. Close games and full-screen apps."}
				d := c.display(false, false)
				st, body, number, _ := d.hero()
				p := makePanel(d, tabOverview, 0, 0)
				if st.heading != tc.heading || !panelHasText(p, tc.heading, ink) || !strings.Contains(d.caption(), tc.heading) || !strings.Contains(d.tipDetail(), tc.tip) {
					t.Fatal(st, body, d.caption(), d.tipDetail())
				}
				if (d.Progress.untilResult != "") != (tc.count > 0) || (tc.count > 0 && (number != "2/4" || !panelHasText(p, "About 4 s", muted))) {
					t.Fatal("incorrect pre-scan estimate", d.Progress, number)
				}
				if tc.name == "load" && (number != "40%" || !strings.Contains(body, "enough free VRAM") || strings.Contains(d.tipDetail(), "Free ")) {
					t.Fatal("unnecessary memory advice", number, body, d.tipDetail())
				}
				if tc.name == "both" && !strings.Contains(body, "320 MiB") {
					t.Fatal(body)
				}
				if a.ScanOnly && (d.CanNotify || panelHasText(p, "play", ink)) {
					t.Fatal("suggested a hold in diagnostic mode")
				}
				c.hot = true
				d = c.display(false, false)
				if d.Progress.untilResult != "" || d.showProgress() || d.visualCode() != "hot" {
					t.Fatal("temperature warning hidden by idle advice")
				}
			})
		}
	}
}

func TestWakeWaitWithoutHistory(t *testing.T) {
	for _, learned := range []bool{false, true} {
		c, now := activeHold(learned)
		c.reportSession = "20010101-120000.123"
		c.dispatch("sleep", now)
		close(c.task.done)
		now = now.Add(time.Minute)
		c.dispatch("wake-auto", now)
		d := c.display(false, c.reportSession != "")
		p := makePanel(d, tabOverview, 0, 0)
		if !d.Progress.wake || d.Report || d.Progress.untilResult != "" || panelHasText(p, "N/A", dim) || !panelHasText(p, "about 6 seconds", muted) {
			t.Fatal("wake displayed a stale report, empty sensor or speculative timing", d)
		}
		c.dispatch("pause", now.Add(time.Second))
		if d := c.display(false, false); d.showProgress() || d.Progress != (scanView{}) {
			t.Fatal("pause left a timer on screen")
		}
	}
}

func TestPreScanEstimateScope(t *testing.T) {
	c, _ := fixture()
	c.dispatch("start", time.Now())
	c.stats = worker.Stats{Model: "RTX 3090 Ti", TotalMiB: 24576, Idle: worker.IdleReading{RequiredMiB: 22912}, FreeMiB: 23200}
	c.timings[0] = scanTiming{model: c.stats.Model, size: c.stats.TotalMiB, seconds: 30}
	for n, wait := range []int{6, 6, 4, 2} {
		if quietSeconds(n) != wait {
			t.Fatal(n, quietSeconds(n))
		}
		c.stats.IdleChecks = n
		d := c.display(false, false)
		if n == 0 && d.Progress.untilResult != "" || n > 0 && d.Progress.untilResult != estimatedTime(30+wait) {
			t.Fatal(n, d.Progress)
		}
	}
	c.stats.TotalMiB--
	if c.display(false, false).Progress.untilResult != "" {
		t.Fatal("mismatched VRAM reused a prior estimate")
	}
	c.stats.TotalMiB++
	c.stats.Learning = true
	if c.display(false, false).Progress.untilResult != "" {
		t.Fatal("different mode reused a prior estimate")
	}
}
