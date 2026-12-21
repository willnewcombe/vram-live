package worker

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"time"
)

// Small, process-local status snapshots. No paths, addresses, device identifiers
// or log contents cross the worker pipe. Each snapshot replaces the previous one.
type Stats struct {
	Model                                                       string
	ScanOnly                                                    bool
	TotalMiB, TestedMiB, Faulty                                 int
	Session, Stage, Tiles, LastProbe                            string
	Round, Sweep, CoreC, MemoryC, FreeMiB, HeldMiB              int
	ElapsedSeconds                                              int
	First, Primary, Total, Secondary, Unexpected, Pairs, Probes int
	Pending, Shifted                                            bool
}

func (s *test) snapshot(now time.Time) Stats {
	a := s.telemetry
	a.First = s.selection.first
	a.Shifted = len(s.held) == HeldBlocks && s.selection.shifted()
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
func ValidSessionName(name string) bool {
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

func ReadStats(detail string) (Stats, bool) {
	var a Stats
	if len(detail) > 2048 || json.Unmarshal([]byte(detail), &a) != nil ||
		a.Session != "" && !ValidSessionName(a.Session) ||
		a.Tiles != "" && (len(a.Tiles) != HeldBlocks || strings.Trim(a.Tiles, ".msx") != "") ||
		a.Model != "" && (architecture(a.Model) == 0 || a.ScanOnly != (a.Model != holdModel) || a.TotalMiB < 7680 || a.TotalMiB > 24576) ||
		a.ScanOnly && (a.Model == "" || a.HeldMiB != 0 || a.Tiles != "" || a.Round > 1 || a.Pairs != 0 || a.Probes != 0 || a.Pending || a.Shifted) ||
		a.ElapsedSeconds < 0 || a.ElapsedSeconds > 24*60*60 ||
		a.HeldMiB < 0 || a.HeldMiB > 2048 || a.Sweep < 0 || a.Sweep > Passes {
		return Stats{}, false
	}
	return a, true
}

// Sweep is set before the work starts. The two progress bars count only
// sweeps known to have finished, never the one currently on the ring.
func (a Stats) CompletedSweeps() int {
	switch a.Round {
	case 1:
		if a.HeldMiB == HeldBlocks*16 {
			return Passes
		}
		return max(0, a.Sweep-1)
	case 2:
		if a.Stage == "Held alone" || a.Pairs > 0 {
			return 2 * Passes
		}
		return Passes + max(0, a.Sweep-1)
	}
	return 0
}
