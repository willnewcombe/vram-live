package main

import (
	"time"

	"github.com/willnewcombe/vram-live/internal/worker"
)

func returnLabel(model string) string {
	if model == "RTX 3090 Ti" {
		return "Return to default"
	}
	return "Scan only"
}

// These are the only transitions between a newly identified card, a
// learning session, and a completed sample with no retained memory.
// Ordinary stats cannot switch modes or establish either outcome.
func (c *controller) automaticEvent(u update) bool {
	switch u.code {
	case "auto-learn":
		v, ok := worker.ReadStats(u.detail)
		profile := worker.Stats{Model: v.Model, TotalMiB: v.TotalMiB, Learning: true}
		if !ok || v != profile || v.Model == "" || v.Model == "RTX 3090 Ti" ||
			c.status.code != "wait" || c.stats != (worker.Stats{}) || c.learning() ||
			c.deviceReady || c.cooling || c.diagnosticOnly ||
			(c.origin != worker.AppLaunch && c.origin != worker.Manual) {
			c.failClosed("Unexpected automatic learning request. Reopen VRAM Live.")
			return true
		}
		c.learnCard, c.stats = profile, profile
		return true
	case "sample-clean":
		v, ok := worker.ReadStats(u.detail)
		a := c.stats
		if !ok || !c.learning() || !a.Learning || c.status.code != "scan" ||
			!v.DiagnosticResult(false) || v.Model != c.learnCard.Model || v.TotalMiB != c.learnCard.TotalMiB ||
			v.Session != a.Session || a.Model != v.Model || a.TotalMiB != v.TotalMiB ||
			a.Round > 1 || a.HeldMiB != 0 || a.TestedMiB != 0 || a.Faulty != 0 || a.Pairs != 0 || a.Probes != 0 ||
			v.Total != 0 || v.Primary != 0 || v.Secondary != 0 || v.Unexpected != 0 ||
			v.DeviceDone != [2]int{worker.Passes - 4, 0} || v.HostMS[1] != [4]int{} ||
			v.HostMS[0][0] == 0 || v.HostMS[0][1] == 0 || v.HostMS[0][2] == 0 || v.HostMS[0][3] == 0 {
			c.failClosed("Incomplete discovery. No hold confirmed. Review the report.")
			return true
		}
		c.task.stop()
		c.due = time.Time{}
		c.hot, c.readyRequested = false, false
		c.stats, c.learnCard = v, worker.Stats{}
		c.reportSession = v.Session
		c.notice = "No errors observed in the sample. No memory held."
		c.status = update{"clear", c.notice}
		return true
	}
	return false
}
