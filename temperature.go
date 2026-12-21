package main

import (
	"fmt"
	"time"
)

const (
	coreLimitC     = 80
	memoryLimitC   = 96
	coreWarningC   = 78
	memoryWarningC = 92
	coolCoreC      = 65
	coolMemoryC    = 80
	coolInterval   = 60 * time.Second
)

// Only a typed trip from a live monitoring session can schedule recovery.
// The worker exits, taking its allocations with it, before the next one starts.
type thermalTrip struct {
	core, memory int
	eligible     bool
}

func (t thermalTrip) Error() string {
	if t.memory >= memoryLimitC {
		return fmt.Sprintf("VRAM reached %d C (%d C limit).", t.memory, memoryLimitC)
	}
	return fmt.Sprintf("GPU core reached %d C (%d C limit). Stop external tests.", t.core, coreLimitC)
}

// Read while cooling without performing test work. An absent sensor is
// accepted only if this card did not provide that reading before the trip.
func (s *test) readSensors() (int, string) {
	core := s.temp()
	s.telemetry.CoreC = core
	memory := 0
	if g, ok := s.gpu.(interface{ vramTemp() int }); ok {
		memory = g.vramTemp()
	}
	s.telemetry.MemoryC = memory
	if memory == 0 && s.memAvailable {
		s.caution = true
		fail("Memory temperature sensor lost.")
	}
	if memory < 0 || memory > 150 || core < 1 || core > 130 {
		s.caution = true
		fail("Temperature reading invalid.")
	}
	if !s.start.IsZero() {
		s.timeline.reading(time.Now(), core, memory)
	}
	if memory == 0 {
		return core, "N/A"
	}
	s.memAvailable = true
	return core, fmt.Sprint(memory)
}

func (s *test) temperatures() (int, string) {
	core, mem := s.readSensors()
	memory := s.telemetry.MemoryC
	if core >= coreLimitC || memory >= memoryLimitC {
		// Scan failures and other outstanding errors need deliberate review.
		recoverable := s.live && s.extraStart.IsZero() && !s.caution && !s.testingFresh
		s.caution = true
		panic(thermalTrip{core, memory, recoverable})
	}
	return core, mem
}

type coolGate struct {
	since, last time.Time
}

func (g *coolGate) sample(now time.Time, core, memory int, idle, busy, noInput bool) (bool, string) {
	if interrupted(g.last, now) || now.Sub(g.last) > 5*time.Second {
		g.since = time.Time{}
	}
	g.last = now
	reason := ""
	switch {
	case core > coolCoreC || memory > coolMemoryC:
		reason = "Waiting for cooling. Core target 65 °C, memory 80 °C if available."
	case busy:
		reason = "Waiting for the desktop. Close games and full-screen apps."
	case !idle:
		reason = "Close games. Waiting for low GPU use and 22.38 GiB free."
	}
	if reason != "" {
		g.since = time.Time{}
		return false, reason
	}
	if g.since.IsZero() {
		g.since = now
	}
	elapsed := now.Sub(g.since)
	if elapsed < coolInterval {
		return false, fmt.Sprintf("Cool and quiet for %d of 60 s. Leave the PC idle for a fresh scan.", int(elapsed/time.Second))
	}
	if !noInput {
		return false, "Leave the PC idle for 60 seconds to start a fresh scan."
	}
	return true, ""
}

func (s *test) waitForCooling() {
	var gate coolGate
	s.stage = "Cooling"
	for {
		select {
		case <-s.stop:
			return
		default:
		}
		now := time.Now()
		s.timing(now)
		s.last = now
		core, _ := s.readSensors()
		idle, _ := s.isIdle()
		free, _ := s.mem()
		s.telemetry.FreeMiB = int(free / mib)
		ready, detail := gate.sample(now, core, s.telemetry.MemoryC, idle, gameBusy(), desktopIdle())
		s.sendStats()
		if ready {
			select {
			case <-s.stop:
				return
			default:
			}
			signalUI("cooled", "Starting a fresh scan. Keep GPU apps closed.")
			return
		}
		signalUI("cooling", detail)
		select {
		case <-s.stop:
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func nearLimit(core, memory int) bool {
	return core >= coreWarningC || memory >= memoryWarningC
}

func (c *controller) updateHeat(a liveStats) {
	if c.cooling || a.CoreC < 1 {
		return
	}
	if a.CoreC <= coreWarningC-3 && a.MemoryC <= memoryWarningC-4 {
		c.hot = false
	}
	if nearLimit(a.CoreC, a.MemoryC) {
		c.hot = true
		if !c.warned {
			c.warned = true
			cause := fmt.Sprintf("GPU core %d °C. Cutoff at %d °C.", a.CoreC, coreLimitC)
			if a.MemoryC >= memoryWarningC {
				cause = fmt.Sprintf("VRAM %d °C. Cutoff at %d °C.", a.MemoryC, memoryLimitC)
			}
			c.notice = cause + " Stop GPU work and let the card cool."
		}
	}
}

// This message is emitted only after the old session's cleanup has unwound.
// Never recover from free-form text, a missing sensor or a second trip.
func (c *controller) thermalStop(now time.Time, detail string, eligible bool) {
	var core, memory int
	n, err := fmt.Sscanf(detail, "%d %d", &core, &memory)
	active := c.status.code == "held" || c.status.code == "partial" || c.status.code == "weak" || c.status.code == "unverified"
	if err != nil || n != 2 || fmt.Sprintf("%d %d", core, memory) != detail || c.cooling || core < 1 || core > 130 || memory < 0 || memory > 150 || (memory == 0 && c.stats.MemoryC > 0) || (core < coreLimitC && memory < memoryLimitC) {
		c.failClosed("Unexpected temperature stop. Check the report.")
		return
	}
	cause := fmt.Sprintf("%d °C core", core)
	if memory >= memoryLimitC {
		cause = fmt.Sprintf("%d °C memory", memory)
	}
	label := "Hold released at " + cause
	if !eligible || !active {
		label = "Stopped at " + cause
	}
	c.lastStop = now.Format("15:04:05") + " · " + label
	c.hot = false
	if !eligible || !active || c.thermalUsed || c.startCooling == nil {
		c.failClosed(label + ". Stop GPU work. Review before rescanning.")
		return
	}
	c.thermalUsed, c.cooling, c.requireMemory = true, true, memory > 0
	c.queue(now, 2*time.Second, "Waiting for cooling before one fresh scan.")
	c.notice = label + ". Stop GPU work. One fresh scan after cooling and 60 seconds idle."
}
