//go:build simulation

package main

import (
	"errors"
	"testing"
	"time"
)

func TestWakeChoice(t *testing.T) {
	var saved string
	save := func(expected, next string) error {
		if expected != saved {
			t.Fatal("changed a different preference")
		}
		saved = next
		return nil
	}
	p := loadWake(saved, nil)
	if !p.enabled() || !p.toggle(save) || p.enabled() || saved != "off" {
		t.Fatal("expected default on with persistent opt-out")
	}
	p = loadWake(saved, nil)
	if p.enabled() || !p.toggle(save) || !p.enabled() || saved != "on" {
		t.Fatal("could not restore after restart")
	}
	broken := errors.New("unavailable")
	if p.toggle(func(_, _ string) error { return broken }) {
		t.Fatal("reported a failed save as successful")
	}
	for _, choice := range []wakePreference{p, loadWake("on", broken), loadWake("invalid", nil)} {
		if choice.enabled() || !choice.unavailable || choice.toggle(save) {
			t.Fatal("must stay closed when choice cannot be verified")
		}
	}
}

func TestWakeDashboardOnce(t *testing.T) {
	for _, mode := range []string{"broadcast", "stamp", "timer fallback", "learned"} {
		t.Run(mode, func(t *testing.T) {
			c, now := activeHold(mode == "learned")
			var w wakeDashboard
			clear := func() bool { return true }
			busy := func() bool { return false }
			step := func(event string, after time.Duration) {
				c.dispatch(event, now.Add(after))
				d := c.display(false, false)
				d.ShowOnWake = true
				w.observe(c.lastWake, d)
			}
			step("tick", time.Second)
			if w.pending {
				t.Fatal("opened without a wake")
			}
			job := c.task
			if mode != "stamp" {
				step("sleep", 2*time.Second)
				close(job.done)
			}
			switch mode {
			case "timer fallback":
				step("tick", time.Minute)
			case "stamp":
				step("wake-stamp", time.Minute)
				close(job.done)
			default:
				step("wake-auto", time.Minute)
			}
			if c.status.code != "queued" || !w.pending || w.poll(busy) || w.poll(clear) || w.poll(busy) {
				t.Fatal("unexpected wake status or showed over a game", c.status)
			}
			step("tick", time.Minute+13*time.Second)
			if c.status.code != "wait" || w.poll(clear) || !w.poll(clear) {
				t.Fatal("deferred overview did not open when clear", c.status)
			}
			step("wake-user", 2*time.Minute)
			if w.pending || w.poll(clear) {
				t.Fatal("repeated dashboard on delayed resume")
			}
		})
	}
}

func TestDeferredWakeCancelled(t *testing.T) {
	for _, reason := range []string{"off", "unavailable", "scan only", "dismissed", "restarting", "held", "learned", "failed", "paused", "sleep"} {
		t.Run(reason, func(t *testing.T) {
			var w wakeDashboard
			now := time.Now()
			d := displayState{ShowOnWake: true, Status: update{"queued", ""}}
			w.observe(time.Time{}, d)
			if w.pending {
				t.Fatal("a startup or manual queue opened the dashboard")
			}
			w.observe(now, d)
			switch reason {
			case "off":
				d.ShowOnWake = false
			case "unavailable":
				d.WakeUnavailable = true
			case "scan only":
				d.Stats.ScanOnly = true
			case "dismissed":
				w.cancel()
			case "restarting":
				d.Updates.Restarting = true
			default:
				d.Status.code = reason
			}
			w.observe(now, d)
			next := displayState{ShowOnWake: true, Status: update{"queued", ""}}
			w.observe(now, next)
			w.poll(func() bool {
				t.Fatal("inspected foreground after cancellation")
				return true
			})
			w.observe(now.Add(time.Minute), next)
			if !w.pending {
				t.Fatal("missed the next real wake")
			}
		})
	}
}
