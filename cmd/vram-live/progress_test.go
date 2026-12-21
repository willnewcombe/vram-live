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
	if d := show(); d.Progress.eta != "About 1 min 50 s left" || !strings.Contains(d.caption(), d.Progress.eta) || !strings.Contains(d.tipDetail(), "Finding faulty memory") {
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
		if !d.Progress.wake || d.Progress.eta != "" || !panelHasText(p, "Waking up", ink) || !panelHasText(p, "Last scan took 02:11", muted) || !strings.Contains(d.caption(), fmt.Sprintf("in %d s", 12-n)) {
			t.Fatal(d.caption(), d.Progress)
		}
	}
	c.dispatch("tick", now.Add(wakeDelay))
	c.stats = worker.Stats{Model: "RTX 3090 Ti", TotalMiB: 24576, IdleChecks: 2}
	if d := show(); d.Progress.eta != "" || !strings.Contains(d.tipDetail(), "2 of 4") || d.Stats.HeldMiB != 0 {
		t.Fatal(d)
	}
	c.stats.IdleChecks = 0
	c.status = update{"wait", "Waiting for the desktop. Close games and full-screen apps."}
	if d := show(); !strings.Contains(d.waitMessage(), "full-screen") || d.Progress.eta != "" {
		t.Fatal(d)
	}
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
