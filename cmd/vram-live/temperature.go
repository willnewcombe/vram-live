package main

import (
	"fmt"
	"time"

	"github.com/willnewcombe/vram-live/internal/worker"
)

func (c *controller) updateHeat(a worker.Stats) {
	if c.cooling || a.CoreC < 1 {
		return
	}
	if a.CoreC <= worker.CoreWarningC-3 && a.MemoryC <= worker.MemoryWarningC-4 {
		c.hot = false
	}
	if worker.NearLimit(a.CoreC, a.MemoryC) {
		c.hot = true
		if !c.warned {
			c.warned = true
			cause := fmt.Sprintf("GPU core %d °C. Cutoff at %d °C.", a.CoreC, worker.CoreLimitC)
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
	active := c.status.code == "held" || c.status.code == "partial" || c.status.code == "weak" || c.status.code == "unverified"
	if err != nil || n != 2 || fmt.Sprintf("%d %d", core, memory) != detail || c.cooling || core < 1 || core > 130 || memory < 0 || memory > 150 || (memory == 0 && c.stats.MemoryC > 0) || (core < worker.CoreLimitC && memory < worker.MemoryLimitC) {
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
	if !eligible || !active || c.thermalUsed || c.startCooling == nil {
		c.failClosed(label + ". Stop GPU work. Review before rescanning.")
		return
	}
	c.thermalUsed, c.cooling, c.requireMemory = true, true, memory > 0
	c.queue(now, 2*time.Second, "Waiting for cooling before one fresh scan.")
	c.notice = label + ". Stop GPU work. One fresh scan after cooling and 60 seconds idle."
}
