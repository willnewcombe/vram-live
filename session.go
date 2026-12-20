package main

import (
	"fmt"
	"time"
)

const heartbeatLimit = 10 * time.Second

// time.Time's monotonic clock may pause while the PC sleeps. Check the
// difference in wall time too. A clock jump also invalidates the experiment.
func interrupted(last, now time.Time) bool {
	if last.IsZero() {
		return false
	}
	wall := now.Round(0).Sub(last.Round(0))
	return wall < 0 || wall > heartbeatLimit || now.Sub(last) > heartbeatLimit
}
func (s *test) timing(now time.Time) {
	if interrupted(s.last, now) {
		s.caution = true
		panic(restartNeeded("Monitoring interrupted. Old result invalid."))
	}

}
func (s *test) sample() {
	now := time.Now()
	s.timing(now)
	if !s.last.IsZero() && now.Sub(s.last) < time.Second {
		return
	}
	s.last = now
	if now.Sub(s.pingAt) >= 4*time.Second {
		signalUI("ping", "")
		s.pingAt = now
	}
	t := s.temp()
	mem := "N/A"
	if g, ok := s.gpu.(interface{ vramTemp() int }); ok {
		v := g.vramTemp()
		if v == 0 && s.memAvailable {
			fail("Memory temperature sensor lost.")
		}
		if v > 0 {
			mem = fmt.Sprint(v)
			s.memAvailable = true
		}
		if v >= 96 {
			s.caution = true
			fail(fmt.Sprintf("VRAM reached %d C (96 C limit).", v))
		}
	}
	if t >= 80 {
		s.caution = true
		fail(fmt.Sprintf("GPU core reached %d C (80 C limit). Stop external tests.", t))
	}
	if s.events == nil || s.live && s.extraStart.IsZero() && now.Sub(s.loggedAt) < time.Minute {
		return
	}
	// CUDA's estimate is contextual only. It does not identify another app,
	// establish page placement, or tell us whether an external test passed.
	s.loggedAt = now
	remaining := ""
	if s.live {
		free, _ := s.mem()
		remaining = fmt.Sprint(free / mib)
	}
	printTo(s.events, "%s,%d,%s,%s,%s\n", now.Format(time.RFC3339), t, s.stage, remaining, mem)
}
