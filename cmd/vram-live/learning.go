package main

import (
	"time"

	"github.com/willnewcombe/vram-live/internal/worker"
)

const (
	learnID         = 12
	returnDefaultID = 13
)

// Learning is scoped to this app session. Preserve the selected model
// across worker restarts, but never copy an allocation map into a new run.
func (c *controller) learning() bool { return c.learnCard.Learning }

func (c *controller) canLearn() bool {
	if c.learning() || c.stopped || c.asleep || c.paused || c.hot || c.cooling {
		return false
	}
	if c.stats.ScanOnly {
		return c.status.code == "faults" && c.stats.DiagnosticResult(true)
	}
	if !c.holdProfile() || !c.deviceReady {
		return false
	}
	switch c.status.code {
	case "failed":
		// Only a failed selection qualifies. Never treat an error message
		// about a lost sensor or a failed fresh sample as an invitation.
		return c.learnOption
	case "held", "partial":
		return c.task != nil && !c.task.stopping && c.displayHoldValid()
	case "unverified":
		return c.task != nil && !c.task.stopping && c.stats.Shifted && c.stats.Pairs > 0
	}
	return false
}

func (c *controller) displayHoldValid() bool {
	a := c.stats
	return a.Pairs > 0 && a.HeldMiB == worker.HeldBlocks*16 && !a.Pending && !a.Shifted && a.Unexpected == 0
}

func (c *controller) beginLearning(now time.Time) {
	if !c.canLearn() {
		return
	}
	// A menu may stay open while the old hold fails. Recheck queued
	// evidence before replacing the worker or clearing its notice.
	if j := c.task; j != nil && !j.stopping {
		for len(j.news) > 0 {
			c.accept(<-j.news, now)
		}
		if j.ended() || !c.canLearn() {
			return
		}
	}
	c.learnCard = worker.Stats{Model: c.stats.Model, TotalMiB: c.stats.TotalMiB, Learning: true}
	c.diagnosticOnly = false
	c.stats = c.learnCard
	c.deviceReady, c.learnOption = false, false
	c.notice, c.reportSession = "", ""
	c.queue(now, 0, worker.Learn, "Starting Learn & hold. Keep games closed.")
}

func (c *controller) returnToDefault() {
	c.task.stop()
	c.paused = true
	c.due = time.Time{}
	c.stats = worker.Stats{Model: c.learnCard.Model, TotalMiB: c.learnCard.TotalMiB, ScanOnly: c.learnCard.Model != "RTX 3090 Ti"}
	c.diagnosticOnly = c.stats.ScanOnly
	c.learnCard = worker.Stats{}
	c.deviceReady, c.readyRequested = false, false
	c.status = update{"paused", "Default mode restored. Choose Resume scan to start."}
	if c.diagnosticOnly {
		c.status = update{"paused", "Scan only selected. Resume to test without holding memory."}
	}
	c.notice = ""
}

// Short-circuit the legacy hold and diagnostic messages. A stale status from
// another kind of scan must never turn the tray teal or change login settings.
func (c *controller) learningEvent(u update) bool {
	if !c.learning() {
		if u.code == "learned" {
			c.failClosed("Unexpected learned result. Stop GPU work.")
			return true
		}
		if u.code == "learn-option" {
			c.learnOption = u.detail == "" && c.holdProfile() && c.deviceReady && c.status.code == "scan"
			return true
		}
		return false
	}
	switch u.code {
	case "learned":
		if (c.status.code != "scan" && c.status.code != "learned" && c.status.code != "heat-pause") || !c.stats.LearnedResult() || c.stats.Stage != "Hold" {
			c.failClosed("Incomplete learning evidence. Stop GPU work.")
			return true
		}
		c.status = u
		return true
	case "stats", "ping", "note", "failed", "heat-stop":
		return false
	case "wait", "scan":
		if c.status.code != "learned" {
			return false
		}
	}
	c.failClosed("Learn & hold interrupted. Stop GPU work and review the report.")
	return true
}

// Never reuse a success after a worker changes sessions, drops part of its
// pattern, or starts reporting a different reservation in the background.
func (c *controller) validLearnUpdate(v worker.Stats) bool {
	if v.Learning != c.learning() {
		return false
	}
	if !c.learning() {
		return true
	}
	old := c.stats
	if v.Model != c.learnCard.Model || v.TotalMiB != c.learnCard.TotalMiB || v.ScanOnly ||
		(old.Session != "" && v.Session != old.Session) {
		return false
	}
	if c.status.code != "learned" && c.status.code != "heat-pause" {
		return true
	}
	// The frozen selection must survive cooling. Paused stats can never
	// establish success, even if every region matched before the pause.
	valid := v.LearnedResult() || v.HeatPaused && v.Primary == v.Total
	return valid && v.Tiles == old.Tiles && v.Total == old.Total && v.Clusters == old.Clusters &&
		v.TestedMiB == old.TestedMiB && v.Probes >= old.Probes
}

// A live hold, including one paused for heat, learns anew after sleep.
// Drain pending failures before deciding. A scan interrupted by sleep must
// wait for a deliberate resume. An earlier failure remains visible.
func (c *controller) suspendLearning(now time.Time) {
	if !c.learning() || c.asleep || c.paused || c.status.code == "failed" {
		return
	}
	j := c.task
	if j != nil && !j.stopping {
		for len(j.news) > 0 {
			c.accept(<-j.news, now)
		}
		if c.status.code == "failed" {
			return
		}
		if j.ended() {
			c.failClosed("Learning stopped unexpectedly. Review before rescanning.")
			return
		}
		if c.status.code == "heat-pause" || c.status.code == "learned" && c.stats.LearnedResult() && !c.hot {
			return
		}
	}
	c.paused = true
	c.task.stop()
	c.due = time.Time{}
	c.status = update{"paused", "Interrupted. Choose Resume scan to learn again."}
}
