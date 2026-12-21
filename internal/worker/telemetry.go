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
	HeatPaused                                                  bool
	HeatPauses, HeatRechecks                                    int
	Learning                                                    bool
	Clusters                                                    int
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
	a.Shifted = !a.Learning && len(s.held) == HeldBlocks && s.selection.shifted()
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
		a.HeatPauses < 0 || a.HeatRechecks < 0 || a.HeatRechecks > a.HeatPauses ||
		a.HeatPaused != (a.Stage == "Heat pause" || a.Stage == "Heat recheck") ||
		a.HeatPaused && (a.HeldMiB == 0 || a.ScanOnly || a.Pairs < 1 || !ValidSessionName(a.Session) ||
			a.CoreC < 1 || a.CoreC >= HoldLimitC || a.MemoryC < 0 || a.MemoryC >= MemoryLimitC) ||
		a.Learning && !a.validLearningStats() ||
		!a.Learning && (a.Clusters != 0 || a.Tiles != "" && (len(a.Tiles) != HeldBlocks || strings.Trim(a.Tiles, ".msx") != "")) ||
		a.Model != "" && (architecture(a.Model) == 0 || a.ScanOnly != (!a.Learning && a.Model != holdModel) || a.TotalMiB < 7680 || a.TotalMiB > 24576) ||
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
		if a.HeldMiB == HeldBlocks*16 || a.Learning && a.HeldMiB > 0 {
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

// The learned map represents selection order, not physical addresses.
func (a Stats) validLearningStats() bool {
	if !a.Learning || a.ScanOnly || architecture(a.Model) == 0 ||
		a.TotalMiB < 7680 || a.TotalMiB > 24576 || a.Model == holdModel && a.TotalMiB < 22912 ||
		a.Shifted || a.Pending || a.Secondary != 0 || a.Unexpected != 0 || a.First != 0 ||
		a.Round < 0 || a.Round > 2 || a.Sweep < 0 || a.Sweep > Passes ||
		a.Probes < 0 || a.Pairs < 0 || a.Pairs > 1 || a.Probes > 0 && a.Pairs != 1 {
		return false
	}
	if a.HeldMiB == 0 {
		return a.Round <= 1 && a.Pairs == 0 && a.Tiles == "" && a.Clusters == 0 &&
			a.Total == 0 && a.Primary == 0 && a.TestedMiB == 0 && a.Faulty == 0
	}
	return a.Round >= 1 && (a.Round == 2 || a.Sweep == Passes && a.Pairs == 0) &&
		a.TestedMiB >= a.minimumBlocks()*16 && a.TestedMiB <= a.TotalMiB*85/100+1 &&
		a.TestedMiB%16 == 0 && a.TestedMiB+scanReserve/mib <= a.TotalMiB &&
		len(a.Tiles) == min(holdLimit, a.TestedMiB/16/10) && a.HeldMiB == 16*len(a.Tiles) &&
		strings.Trim(a.Tiles, ".m") == "" && strings.Count(a.Tiles, "m") == a.Faulty &&
		a.Faulty > 0 && a.Faulty <= maxLearnedFaulty && a.Total >= a.Faulty &&
		a.Total <= min(maxLearnedRegions, 16*a.Faulty) && a.Clusters > 0 && a.Clusters <= min(a.Faulty, maxLearnedClusters) &&
		a.Primary >= 0 && a.Primary <= a.Total
}

// LearnedResult rechecks the worker's completed evidence at the tray boundary.
func (a Stats) LearnedResult() bool {
	if a.HeatPaused || !a.validLearningStats() || !ValidSessionName(a.Session) ||
		a.Round != 2 || a.Sweep != Passes || a.Primary != a.Total || a.Pairs != 1 ||
		a.CoreC < 1 || a.CoreC >= CoreLimitC || a.MemoryC < 0 || a.MemoryC >= MemoryLimitC ||
		(a.Stage != "Hold" && a.Stage != "Checking learned hold" && a.Stage != "Fresh sample") {
		return false
	}
	_, err := time.Parse("15:04:05", a.LastProbe)
	return err == nil && len(a.LastProbe) == 8
}
