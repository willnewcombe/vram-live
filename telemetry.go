package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

// Small, process-local status snapshots. No paths, addresses, device identifiers
// or log contents cross the worker pipe. Each snapshot replaces the previous one.
type liveStats struct {
	Session, Stage, Tiles, LastProbe                            string
	Round, Sweep, CoreC, MemoryC, FreeMiB, HeldMiB              int
	First, Primary, Total, Secondary, Unexpected, Pairs, Probes int
	Pending                                                     bool
}

func (s *test) sendStats() {
	a := s.telemetry
	a.First = s.selection.first
	if s.dir != "" {
		a.Session = filepath.Base(s.dir)
	}
	a.Stage, a.HeldMiB, a.Pairs, a.Probes = s.stage, len(s.held)*16, s.verifications, s.liveProbes
	b, err := json.Marshal(a)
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
		a.HeldMiB < 0 || a.HeldMiB > 2048 || a.Sweep < 0 || a.Sweep > passes {
		return liveStats{}, false
	}
	return a, true
}
