package main

import (
	"fmt"
	"time"

	"github.com/willnewcombe/vram-live/internal/worker"
)

// These are the live states that can keep their allocations during a heat
// pause. Manual pauses and post-release cooling discard the reservation.
func monitoring(code string) bool {
	switch code {
	case "held", "partial", "weak", "unverified", "learned", "heat-pause":
		return true
	}
	return false
}

func (c *controller) heatEvent(u update) bool {
	a := c.stats
	if u.code == "heat-pause" {
		// A heat pause can cross a request to start an extended check.
		if c.cooling || a.ScanOnly || a.Pairs < 1 || a.HeldMiB <= 0 || !worker.ValidSessionName(a.Session) ||
			(!monitoring(c.status.code) && c.status.code != "scan") {
			c.failClosed("Unexpected heat pause. Stop GPU work.")
			return true
		}
		if c.status.code != "heat-pause" {
			c.notice = "Testing paused for heat. VRAM stays reserved but unverified. Stop GPU work and let the card cool."
		}
		c.pauseProbes = -1
		c.status = u
		c.readyRequested, c.warned = false, true
		return true
	}
	if c.status.code == "heat-pause" {
		switch u.code {
		case "held", "partial", "learned", "weak", "unverified":
			// A status and its stats travel separately. A cool reading alone
			// cannot bring back a pre-pause success.
			if c.pauseProbes < 0 || a.HeatPaused || a.Stage != "Hold" || a.Probes <= c.pauseProbes {
				c.failClosed("Incomplete heat recheck. Stop GPU work.")
				return true
			}
		case "stats", "note", "ping", "failed", "lost", "thermal", "heat-stop":
		default:
			c.failClosed("Unexpected status during heat pause. Stop GPU work.")
			return true
		}
	}
	return false
}

func (c *controller) validHeatUpdate(a worker.Stats) bool {
	if c.status.code != "heat-pause" {
		return !a.HeatPaused
	}
	old := c.stats
	if a.Session != old.Session || a.HeldMiB != old.HeldMiB || a.First != old.First ||
		a.Pairs < old.Pairs || a.Probes < old.Probes || old.MemoryC > 0 && a.MemoryC == 0 {
		return false
	}
	// ReadStats already validated the paused stage and temperature limits.
	return a.HeatPaused || c.pauseProbes >= 0 && a.Probes > c.pauseProbes && a.Stage == "Hold" &&
		a.CoreC > 0 && a.CoreC < worker.CoreLimitC && a.MemoryC >= 0 && a.MemoryC < worker.MemoryLimitC
}

func (c *controller) updateHeat(a worker.Stats) {
	if c.cooling || a.CoreC < 1 {
		return
	}
	if c.status.code == "heat-pause" {
		// Cooling has its own gate. Re-evaluate warnings on the final
		// reading instead of keeping a stale warning after a full recheck.
		c.hot = worker.NearLimit(a.CoreC, a.MemoryC)
		return
	}
	if a.CoreC <= worker.CoreWarningC-3 && a.MemoryC <= worker.MemoryWarningC-4 {
		c.hot = false
	}
	if worker.NearLimit(a.CoreC, a.MemoryC) {
		c.hot = true
		if !c.warned {
			c.warned = true
			cause := fmt.Sprintf("GPU core %d °C. Testing stops at %d °C.", a.CoreC, worker.CoreLimitC)
			if monitoring(c.status.code) {
				cause = fmt.Sprintf("GPU core %d °C. Testing pauses at %d °C with VRAM reserved.", a.CoreC, worker.CoreLimitC)
			}
			if a.MemoryC >= worker.MemoryWarningC {
				cause = fmt.Sprintf("VRAM %d °C. Cutoff at %d °C.", a.MemoryC, worker.MemoryLimitC)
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
	active := monitoring(c.status.code)
	limit := worker.CoreLimitC
	if eligible {
		limit = worker.HoldLimitC
	}
	if err != nil || n != 2 || fmt.Sprintf("%d %d", core, memory) != detail || c.cooling || core < 1 || core > 130 || memory < 0 || memory > 150 || (memory == 0 && c.stats.MemoryC > 0) || (core < limit && memory < worker.MemoryLimitC) {
		c.failClosed("Unexpected temperature stop. Check the report.")
		return
	}
	cause := fmt.Sprintf("%d °C core", core)
	if memory >= worker.MemoryLimitC {
		cause = fmt.Sprintf("%d °C memory", memory)
	}
	label := "Hold released at " + cause
	if !eligible || !active {
		label = "Stopped at " + cause
	}
	c.lastStop = now.Format("15:04:05") + " · " + label
	c.hot = false
	if !eligible || !active || c.thermalUsed || c.startJob == nil {
		c.failClosed(label + ". Stop GPU work. Review before rescanning.")
		return
	}
	c.thermalUsed, c.cooling, c.requireMemory = true, true, memory > 0
	c.queue(now, 2*time.Second, worker.Cooling, "Waiting for cooling before one fresh scan.")
	c.notice = label + ". Stop GPU work. One fresh scan after cooling and 60 seconds idle."
}
