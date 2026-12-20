package main

import (
	"fmt"
	"math/bits"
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
	core, memory := s.temperatures()
	// The CUDA estimate is contextual. It cannot confirm physical ownership.
	free, _ := s.mem()
	s.telemetry.FreeMiB = int(free / mib)
	if now.Sub(s.lastStats) >= 2*time.Second {
		s.sendStats()
		s.lastStats = now
	}
	if s.events == nil || s.live && s.extraStart.IsZero() && now.Sub(s.loggedAt) < time.Minute {
		return
	}
	s.loggedAt = now
	printTo(s.events, "%s,%d,%s,%d,%s\n", now.Format(time.RFC3339), core, s.stage, s.telemetry.FreeMiB, memory)
}

// Read sensors again at probe completion. Never estimate missing readings.
func (s *test) temperatures() (int, string) {
	t := s.temp()
	s.telemetry.CoreC = t
	s.telemetry.MemoryC = 0
	mem := "N/A"
	if g, ok := s.gpu.(interface{ vramTemp() int }); ok {
		v := g.vramTemp()
		s.telemetry.MemoryC = v
		if v == 0 && s.memAvailable {
			s.caution = true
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
	return t, mem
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
