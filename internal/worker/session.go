package worker

import (
	"math/bits"
	"time"

	"github.com/willnewcombe/vram-live/internal/desktop"
)

const heartbeatLimit = 10 * time.Second

// time.Time's monotonic clock may pause while the PC sleeps. Check the
// difference in wall time too. A clock jump also invalidates the experiment.
func Interrupted(last, now time.Time) bool {
	if last.IsZero() {
		return false
	}
	wall := now.Round(0).Sub(last.Round(0))
	return wall < 0 || wall > heartbeatLimit || now.Sub(last) > heartbeatLimit
}
func (s *test) timing(now time.Time) {
	if Interrupted(s.last, now) {
		s.caution = true
		if s.telemetry.Learning {
			fail("Monitoring interrupted. Start a new learning scan when idle.")
		}
		panic(restartNeeded("Monitoring interrupted. Old result invalid."))
	}
}

// Only this typed signal can queue a desktop retry. It travels after the
// worker has released its allocations and written its final snapshot.
type desktopInterruption desktop.Reason

func (d desktopInterruption) Error() string {
	return string(d) + ". Scan interrupted."
}

func (s *test) checkDesktop(reason desktop.Reason) {
	if reason == desktop.Clear {
		return
	}
	if !reason.ValidBlock() {
		fail("Could not verify desktop activity.")
	}
	if s.caution {
		fail("Scan stopped with errors. Stop GPU work and review the report.")
	}
	if s.origin == DesktopRetry && !s.live {
		fail(string(reason) + ". Retry stopped. Rescan when idle.")
	}
	// No recovery from a warning, a manual scan, an extended check or
	// an existing recovery. The tray checks the origin independently.
	a := s.telemetry
	if !s.origin.DesktopRetryAllowed() || a.ScanOnly || a.Learning || s.live ||
		s.monitoring || !s.extraStart.IsZero() || s.selectionFailed || s.unverified ||
		s.verifications > 0 || NearLimit(a.CoreC, a.MemoryC) {
		fail(string(reason) + ". Scan cancelled.")
	}
	if !s.start.IsZero() {
		s.sendStats()
	}
	panic(desktopInterruption(reason))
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
	wasWarm := NearLimit(s.telemetry.CoreC, s.telemetry.MemoryC)
	core, memory := s.temperatures()
	if s.autoScan && (!s.live || !s.extraStart.IsZero()) && !s.start.IsZero() {
		s.checkDesktop(desktop.Activity())
	}
	// The CUDA estimate is contextual. It cannot confirm physical ownership.
	free, _ := s.mem()
	s.telemetry.FreeMiB = int(free / mib)
	// Scans use each one-second sample for progress. While waiting for
	// idle, send once after the readiness check so the count is current.
	scanning := !s.live || !s.extraStart.IsZero()
	if !s.start.IsZero() && (scanning || now.Sub(s.lastStats) >= 2*time.Second || (!wasWarm && NearLimit(core, s.telemetry.MemoryC))) {
		s.sendStats()
		s.lastStats = now
	}
	if s.events == nil || s.live && s.extraStart.IsZero() && now.Sub(s.loggedAt) < time.Minute {
		return
	}
	s.loggedAt = now
	printTo(s.events, "%s,%d,%s,%d,%s\n", now.Format(time.RFC3339), core, s.stage, s.telemetry.FreeMiB, memory)
}

// Accumulate only within this allocation set. Discovery and later probes
// share the retained buffers, but no tile survives a new worker/session.
func (s *test) rememberHeld(seen []uint32) {
	tiles := make([]byte, len(s.held))
	unexpected := 0
	for j, d := range s.held {
		s.reportedBins[j] |= seen[j]
		unexpected += bits.OnesCount32(s.selection.unexpectedBins(d, seen[j]))
		switch {
		case s.selection.unexpectedBins(d, s.reportedBins[j]) != 0:
			tiles[j] = 'x'
		case s.reportedBins[j] == 0:
			tiles[j] = '.'
		case s.selection.secondary(d.index):
			tiles[j] = 's'
		default:
			tiles[j] = 'm'
		}
	}
	s.telemetry.Tiles = string(tiles)
	s.telemetry.Unexpected = max(s.telemetry.Unexpected, unexpected)
	if unexpected > 0 {
		s.unverified = true
		s.telemetry.Pending = s.recheckResult == ""
		if s.live {
			s.decision = insideWarning()
		}
	}
}

func (s *test) discoveryStats() {
	seen := make([]uint32, len(s.held))
	for j, d := range s.held {
		seen[j] = d.bins
	}
	s.rememberHeld(seen)
	s.sendStats()
}

func insideWarning() decision {
	return decision{unverified, "Unexpected errors appeared inside retained buffers. Treat this hold as unverified for this session."}
}
