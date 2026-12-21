package worker

import (
	"fmt"
	"time"

	"github.com/willnewcombe/vram-live/internal/desktop"
)

const (
	CoreLimitC       = 80
	HoldLimitC       = 85
	HoldResumeC      = 75
	HoldCoolInterval = 30 * time.Second
	MemoryLimitC     = 96
	CoreWarningC     = 78
	MemoryWarningC   = 92
	coolCoreC        = 65
	coolMemoryC      = 80
	CoolInterval     = 60 * time.Second
)

// Only a typed trip from a live monitoring session can schedule recovery.
// The worker exits, taking its allocations with it, before the next one starts.
type thermalTrip struct {
	core, memory      int
	eligible, holding bool
}

func (t thermalTrip) Error() string {
	if t.memory >= MemoryLimitC {
		return fmt.Sprintf("VRAM reached %d C (%d C limit).", t.memory, MemoryLimitC)
	}
	limit := CoreLimitC
	if t.holding {
		limit = HoldLimitC
	}
	return fmt.Sprintf("GPU core reached %d C (%d C limit). Stop external tests.", t.core, limit)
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
	// Only the watch loop can retain a verified allocation set. Discovery,
	// verification and the optional extended stress test keep their limits.
	holding := s.live && s.monitoring && s.extraStart.IsZero() && !s.caution
	if memory >= MemoryLimitC || core >= HoldLimitC || !holding && core >= CoreLimitC {
		recoverable := !s.telemetry.Learning && s.live && s.extraStart.IsZero() && !s.caution && !s.testingFresh
		s.caution = true
		panic(thermalTrip{core, memory, recoverable, holding})
	}
	if holding && core >= CoreLimitC && (!s.telemetry.HeatPaused || s.stage != "Heat pause") {
		panic(pauseForHeat{})
	}
	return core, mem
}

type coolGate struct {
	since, last time.Time
}

func (g *coolGate) sample(now time.Time, core, memory int, idle, busy, noInput bool) (bool, string) {
	if Interrupted(g.last, now) || now.Sub(g.last) > 5*time.Second {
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
	if elapsed < CoolInterval {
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
		ready, detail := gate.sample(now, core, s.telemetry.MemoryC, idle, desktop.GameBusy(), desktop.Idle())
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

func NearLimit(core, memory int) bool {
	return core >= CoreWarningC || memory >= MemoryWarningC
}
