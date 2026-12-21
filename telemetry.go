package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"time"
)

// Small, process-local status snapshots. No paths, addresses, device identifiers
// or log contents cross the worker pipe. Each snapshot replaces the previous one.
type liveStats struct {
	Session, Stage, Tiles, LastProbe                            string
	Round, Sweep, CoreC, MemoryC, FreeMiB, HeldMiB              int
	ElapsedSeconds                                              int
	First, Primary, Total, Secondary, Unexpected, Pairs, Probes int
	Pending, Shifted                                            bool
}

func (s *test) snapshot(now time.Time) liveStats {
	a := s.telemetry
	a.First = s.selection.first
	a.Shifted = len(s.held) == heldBlocks && s.selection.shifted()
	if s.dir != "" {
		a.Session = filepath.Base(s.dir)
	}
	// Count the current scan only, never time spent waiting for an idle GPU,
	// cooling after a trip, monitoring an active hold or running optional checks.
	if !s.start.IsZero() && !s.live && now.After(s.start) {
		a.ElapsedSeconds = int(now.Sub(s.start) / time.Second)
	}
	a.Stage, a.HeldMiB, a.Pairs, a.Probes = s.stage, len(s.held)*16, s.verifications, s.liveProbes
	return a
}

func (s *test) sendStats() {
	b, err := json.Marshal(s.snapshot(time.Now()))
	if err == nil {
		signalUI("stats", string(b))
	}
}

// Sessions use the worker's fixed local timestamp format. The only path the
// dashboard can open is a Report.html under the known local results directory.
func sessionName(name string) bool {
	const layout = "00000000-000000.000"
	if len(name) != len(layout) {
		return false
	}
	for i := 0; i < len(name); i++ {
		if layout[i] == '0' {
			if name[i] < '0' || name[i] > '9' {
				return false
			}
		} else if name[i] != layout[i] {
			return false
		}
	}
	return true
}

func readStats(detail string) (liveStats, bool) {
	var a liveStats
	if len(detail) > 2048 || json.Unmarshal([]byte(detail), &a) != nil ||
		a.Session != "" && !sessionName(a.Session) ||
		a.Tiles != "" && (len(a.Tiles) != heldBlocks || strings.Trim(a.Tiles, ".msx") != "") ||
		a.ElapsedSeconds < 0 || a.ElapsedSeconds > 24*60*60 ||
		a.HeldMiB < 0 || a.HeldMiB > 2048 || a.Sweep < 0 || a.Sweep > passes {
		return liveStats{}, false
	}
	return a, true
}
