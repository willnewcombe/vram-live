//go:build simulation

package worker

import (
	"encoding/json"
	"testing"
	"time"
)

func TestFreshCatchUpOnce(t *testing.T) {
	for _, learning := range []bool{false, true} {
		s, g, _, fresh := watchFixture(t)
		s.telemetry.Learning, s.telemetry.TotalMiB = learning, 24576
		now := time.Now()
		last := now.Add(-time.Hour).Unix()
		s.telemetry.LastFreshUnix, s.telemetry.LastFreshMiB = last, 256
		w := watchSchedule{nextFresh: now.Add(-3 * freshPeriod)}
		for tick := 0; tick < 20; tick++ {
			w.idle(now, false)
			if s.pollFresh(&w, fresh, now) != (tick == 0) {
				t.Fatal("expected one deferral while busy", tick)
			}
		}
		if !s.telemetry.FreshDeferred || s.telemetry.LastFreshUnix != last || s.telemetry.LastFreshMiB != 256 {
			t.Fatal("deferral changed evidence", s.telemetry)
		}
		// A previously quiet reading cannot override new load at allocation.
		w.quietSince = now.Add(-freshIdle)
		g.loadPct = IdleLoadLimit
		if s.pollFresh(&w, fresh, now) || !w.quietSince.IsZero() {
			t.Fatal("ignored increased load")
		}
		g.loadPct = 0
		w.idle(now, true)
		if s.pollFresh(&w, fresh, now.Add(freshIdle-time.Millisecond)) || g.allocated != HeldBlocks {
			t.Fatal("early catch-up")
		}
		if !s.pollFresh(&w, fresh, now.Add(freshIdle)) || s.telemetry.FreshDeferred ||
			s.telemetry.LastFreshUnix <= last || s.telemetry.LastFreshMiB != 256 ||
			s.telemetry.LastProbeUnix != 0 || g.allocated != HeldBlocks+16 || s.snapshot(time.Now()).Stage != "Hold" {
			t.Fatal("missing catch-up or held evidence changed", s.telemetry)
		}
		if s.pollFresh(&w, fresh, w.nextFresh.Add(-time.Millisecond)) ||
			w.nextFresh.Before(now.Add(freshPeriod)) || len(s.owners) != HeldBlocks {
			t.Fatal("burst after catch-up")
		}
		if rows := logs(t, fresh); len(rows) != 2 || rows[0][1] != "deferred-busy" || rows[1][1] != "sampled" {
			t.Fatal("wrong follow-up history", rows)
		}
	}
}

func TestFreshCatchUpPriority(t *testing.T) {
	s, g, details, fresh := watchFixture(t)
	queueRecheck(s)
	now := time.Now()
	w := watchSchedule{nextFresh: now.Add(-time.Hour), quietSince: now.Add(-freshIdle)}
	if !s.pollFresh(&w, fresh, now) || !s.telemetry.FreshDeferred || g.allocated != HeldBlocks {
		t.Fatal("small sample displaced the pending large check")
	}
	w.quietSince = now.Add(-recheckIdle)
	if !s.revalidate(&w, details, fresh, now) || s.telemetry.FreshDeferred ||
		s.telemetry.LastFreshMiB != 1024 || s.telemetry.LastFreshUnix == 0 || s.telemetry.LastProbeUnix == 0 {
		t.Fatal("larger sample did not clear the backlog", s.telemetry)
	}
	if s.pollFresh(&w, fresh, now.Add(time.Minute)) || len(logs(t, fresh)) != 1 || g.allocated != HeldBlocks+64 {
		t.Fatal("duplicate sample")
	}
}

func TestSkippedRecheckDoesNotClearFreshDeadline(t *testing.T) {
	s, g, details, fresh := watchFixture(t)
	queueRecheck(s)
	now := time.Now()
	w := watchSchedule{nextFresh: now.Add(-time.Hour), quietSince: now.Add(-recheckIdle)}
	s.telemetry.FreshDeferred = true
	g.noSpace = true
	if !s.revalidate(&w, details, fresh, now) || !s.telemetry.FreshDeferred || s.telemetry.LastFreshUnix != 0 {
		t.Fatal("skipped recheck counted as a successful test")
	}
	g.noSpace = false
	w.idle(now, true)
	if !s.pollFresh(&w, fresh, now.Add(freshIdle)) || s.telemetry.FreshDeferred || !s.telemetry.Pending ||
		s.telemetry.LastFreshMiB != 256 || w.attempts != 1 {
		t.Fatal("small sample starved during large retry delay or consumed its budget")
	}
}

func TestFreshCatchUpCannotHideFailure(t *testing.T) {
	s, g, _, fresh := watchFixture(t)
	now := time.Now()
	w := watchSchedule{nextFresh: now.Add(-freshPeriod), quietSince: now.Add(-freshIdle)}
	s.telemetry.FreshDeferred = true
	last := now.Add(-time.Hour).Unix()
	s.telemetry.LastFreshUnix, s.telemetry.LastFreshMiB = last, 1024
	g.noSpace = true
	if !s.pollFresh(&w, fresh, now) || s.pollFresh(&w, fresh, now.Add(time.Second)) ||
		!s.telemetry.FreshDeferred || s.telemetry.LastFreshUnix != last {
		t.Fatal("skipped sample erased prior success or retried immediately")
	}
	g.noSpace, g.corruptFresh = false, true
	expectStop(t, "Fresh memory failed", func() { s.pollFresh(&w, fresh, w.nextFresh) })
	if !s.caution || s.telemetry.LastFreshUnix != last || s.telemetry.LastFreshMiB != 1024 || len(s.owners) != HeldBlocks {
		t.Fatal("fresh failure replaced prior success or leaked allocations")
	}
}

func TestMonitorTimesOnWire(t *testing.T) {
	a := Stats{Pairs: 1, HeldMiB: 2048, LastProbeUnix: 1700000123, LastFreshUnix: 1700000000,
		LastFreshMiB: 256, FreshDeferred: true}
	roundTrip := func(v Stats) bool {
		t.Helper()
		b, err := json.Marshal(v)
		must(err)
		got, ok := ReadStats(string(b))
		return ok && got == v
	}
	if !roundTrip(a) {
		t.Fatal("worker lost check history")
	}
	for _, mutate := range []func(*Stats){
		func(a *Stats) { a.LastProbeUnix = -1 },
		func(a *Stats) { a.LastFreshUnix = 0 },
		func(a *Stats) { a.LastFreshMiB = 0 },
		func(a *Stats) { a.LastFreshMiB = 2048 },
		func(a *Stats) { a.Pairs = 0 },
		func(a *Stats) { a.HeatPauseUnix = 1 },
		func(a *Stats) { a.HeatPauseUnix = -1 },
	} {
		bad := a
		mutate(&bad)
		if roundTrip(bad) {
			t.Fatal("invalid check history accepted", bad)
		}
	}
}
