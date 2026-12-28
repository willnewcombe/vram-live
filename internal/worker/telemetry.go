package worker

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"github.com/willnewcombe/vram-live/internal/desktop"
)

// IdleReading is present only while waiting for the scan to start. A zero
// RequiredMiB means the worker has no current readiness sample.
type IdleReading struct {
	Reason                   desktop.Reason
	LoadPercent, RequiredMiB int
	DesktopBusy              bool
}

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
	ElapsedSeconds, ExtendedSeconds                             int
	IdleChecks, PartPermille                                    int
	Idle                                                        IdleReading
	First, Primary, Total, Secondary, Unexpected, Pairs, Probes int
	Pending, Shifted                                            bool

	// Wall-clock seconds let the dashboard show elapsed time across midnight.
	// Zero means no completed check (or no active heat pause). A deferred
	// request never replaces the time or size of a successful fresh sample.
	LastProbeUnix, LastFreshUnix, HeatPauseUnix int64
	LastFreshMiB                                int
	FreshDeferred                               bool
	QuickBands                                  [4]TemperatureBand

	// Durations of completed sweeps in the original scan, indexed by
	// round - 1. Fixed arrays keep snapshots comparable and bounded.
	HostMS     [2][4]int
	DeviceMS   [2]int
	DeviceDone [2]int
}

func (a Stats) validIdleReading() bool {
	r := a.Idle
	if r.Reason != desktop.Clear && (!r.DesktopBusy || !r.Reason.ValidBlock()) {
		return false
	}
	if r.RequiredMiB == 0 {
		return r == (IdleReading{}) && a.IdleChecks == 0
	}
	if a.Model == "" || a.Session != "" || a.Stage != "" || a.Round != 0 || a.Sweep != 0 ||
		a.HeldMiB != 0 || a.Pairs != 0 || a.IdleChecks < 0 || a.IdleChecks >= IdleReadings ||
		r.LoadPercent < 0 || r.LoadPercent > 100 || a.FreeMiB < 0 || a.FreeMiB > a.TotalMiB ||
		r.RequiredMiB > a.TotalMiB || r.RequiredMiB != a.scanRequiredMiB() {
		return false
	}
	quiet := !r.DesktopBusy && r.LoadPercent < IdleLoadLimit && a.FreeMiB >= r.RequiredMiB
	return quiet == (a.IdleChecks > 0)
}

func (a Stats) validMonitorTimes() bool {
	const maxUnix = 253402300799 // last second of year 9999
	for _, stamp := range [...]int64{a.LastProbeUnix, a.LastFreshUnix, a.HeatPauseUnix} {
		if stamp < 0 || stamp > maxUnix {
			return false
		}
	}
	if a.HeatPauseUnix != 0 && !a.HeatPaused || a.LastProbeUnix != 0 && (a.ScanOnly || a.HeldMiB == 0) {
		return false
	}
	if (a.LastFreshUnix != 0 || a.FreshDeferred) && (a.ScanOnly || a.HeldMiB == 0 || a.Pairs < 1) {
		return false
	}
	if a.LastFreshUnix == 0 {
		return a.LastFreshMiB == 0
	}
	return a.LastFreshMiB == 256 || a.LastFreshMiB == 1024 && !a.Learning
}

func (s *test) snapshot(now time.Time) Stats {
	a := s.telemetry
	a.First = s.selection.first
	a.Shifted = !a.Learning && s.selection.matchesSize(len(s.held)) && s.selection.shifted()
	if s.dir != "" {
		a.Session = filepath.Base(s.dir)
	}
	// Count the current scan only, never time spent waiting for an idle GPU,
	// cooling after a trip, monitoring an active hold or running optional checks.
	end := now
	if s.live {
		end = s.holdStart
	}
	if !s.start.IsZero() && end.After(s.start) {
		a.ElapsedSeconds = int(end.Sub(s.start) / time.Second)
	}
	if !s.extraStart.IsZero() && now.After(s.extraStart) {
		a.ExtendedSeconds = int(now.Sub(s.extraStart) / time.Second)
	}
	a.Stage, a.HeldMiB, a.Pairs, a.Probes = s.stage, len(s.held)*16, s.verifications, s.liveProbes
	return a
}

// Carry forward the first two rounds' timing samples during later checks.
// A failed or interrupted sweep never contributes a partial duration.
func (s *test) finishSweep(round, pass int, elapsed time.Duration) {
	a := &s.telemetry
	a.PartPermille = 0
	if !s.extraStart.IsZero() || round < 1 || round > len(a.HostMS) {
		return
	}
	r := round - 1
	ms := max(1, int(elapsed.Round(time.Millisecond)/time.Millisecond))
	if pass < len(a.HostMS[r]) {
		a.HostMS[r][pass] = ms
	} else {
		a.DeviceMS[r] += ms
		a.DeviceDone[r]++
	}
}

func (s *test) sendStats() { s.sendSnapshot("stats") }

func (s *test) sendSnapshot(kind string) {
	b, err := json.Marshal(s.snapshot(time.Now()))
	if err == nil {
		signalUI(kind, string(b))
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

// The JSON decoder silently truncates long arrays and pads short ones.
// Check the wire dimensions before copying optional progress samples.
func (a *Stats) decode(detail string) bool {
	wire := struct {
		*Stats
		HostMS               [][]int
		DeviceMS, DeviceDone []int
		QuickBands           []TemperatureBand
	}{Stats: a}
	if len(detail) > 2048 || json.Unmarshal([]byte(detail), &wire) != nil ||
		a.PartPermille < 0 || a.PartPermille > 1000 || !a.validIdleReading() ||
		a.ExtendedSeconds < 0 || a.ExtendedSeconds > 70*60 {
		return false
	}
	if wire.QuickBands != nil {
		if len(wire.QuickBands) != len(a.QuickBands) {
			return false
		}
		copy(a.QuickBands[:], wire.QuickBands)
	}
	if wire.HostMS == nil && wire.DeviceMS == nil && wire.DeviceDone == nil {
		return true
	}
	if len(wire.HostMS) != len(a.HostMS) || len(wire.DeviceMS) != len(a.DeviceMS) || len(wire.DeviceDone) != len(a.DeviceDone) {
		return false
	}
	const maxMS = 30 * 60 * 1000
	for r, host := range wire.HostMS {
		ms, done := wire.DeviceMS[r], wire.DeviceDone[r]
		if len(host) != len(a.HostMS[r]) || done < 0 || done > nativePasses ||
			ms < 0 || ms > maxMS || (ms == 0) != (done == 0) {
			return false
		}
		for i, duration := range host {
			if duration < 0 || duration > maxMS {
				return false
			}
			a.HostMS[r][i] = duration
		}
		a.DeviceMS[r], a.DeviceDone[r] = ms, done
	}
	return true
}

// OriginalHoldSize checks capacity only. An expanded hold must always
// carry the shifted warning. No size alone establishes readiness.
func (a Stats) OriginalHoldSize() bool {
	return !a.ScanOnly && !a.Learning && (a.HeldMiB == HeldBlocks*16 ||
		a.Shifted && a.HeldMiB > HeldBlocks*16 && a.HeldMiB <= MaxOriginalBlocks*16 && a.HeldMiB%16 == 0)
}

func (a Stats) validOriginalMap() bool {
	if a.HeldMiB == 0 {
		return a.Tiles == "" && !a.Shifted
	}
	if !a.OriginalHoldSize() || strings.Trim(a.Tiles, ".msx") != "" {
		return false
	}
	n := a.HeldMiB / 16
	if n == HeldBlocks {
		return a.Tiles == "" || len(a.Tiles) == n
	}
	// Wider selections are contiguous and keep all discovery evidence
	// on the map, even after a quiet check. An outlier must remain visible
	// in addition to the three or more original main buffers. The first
	// and last faults still mark the inner edges of the two fixed guards.
	// A later fault may appear anywhere, including within a guard.
	return a.Model == holdModel && a.TotalMiB >= 22912 && ValidSessionName(a.Session) &&
		a.First >= 0 && a.First <= (a.TotalMiB*85/100+1)/16-n &&
		a.Round >= 1 && (a.Round > 1 || a.Sweep == Passes && a.Pairs == 0) &&
		a.Pairs >= 0 && a.Probes >= 0 && (a.Probes == 0 || a.Pairs > 0) &&
		a.Unexpected > 0 && a.Unexpected <= a.HeldMiB &&
		len(a.Tiles) == n && a.Tiles[n-1-edgeGuard] == 'x' &&
		(a.Tiles[edgeGuard] == 'm' || a.Tiles[edgeGuard] == 'x') &&
		strings.Count(a.Tiles, "m")+strings.Count(a.Tiles, "x") >= 4
}

func ReadStats(detail string) (Stats, bool) {
	var a Stats
	if !a.decode(detail) || !a.validMonitorTimes() || !a.validBands() ||
		a.Session != "" && !ValidSessionName(a.Session) ||
		a.HeatPauses < 0 || a.HeatRechecks < 0 || a.HeatRechecks > a.HeatPauses ||
		a.HeatPaused != (a.Stage == "Heat pause" || a.Stage == "Heat recheck") ||
		a.HeatPaused && (a.HeldMiB == 0 || a.ScanOnly || a.Pairs < 1 || !ValidSessionName(a.Session) ||
			a.CoreC < 1 || a.CoreC >= HoldLimitC || a.MemoryC < 0 || a.MemoryC >= MemoryLimitC) ||
		a.Learning && !a.validLearningStats() ||
		!a.Learning && (a.Clusters != 0 || !a.validOriginalMap()) ||
		a.Model != "" && (architecture(a.Model) == 0 || a.ScanOnly != (!a.Learning && a.Model != holdModel) || a.TotalMiB < 7680 || a.TotalMiB > 24576) ||
		a.ScanOnly && (a.Model == "" || a.HeldMiB != 0 || a.Tiles != "" || a.Round > 1 || a.Pairs != 0 || a.Probes != 0 || a.Pending || a.Shifted) ||
		a.ElapsedSeconds < 0 || a.ElapsedSeconds > 24*60*60 ||
		a.HeldMiB < 0 || a.HeldMiB > MaxOriginalBlocks*16 || a.Sweep < 0 || a.Sweep > Passes {
		return Stats{}, false
	}
	return a, true
}

// Sweep is set before the work starts. The two progress bars count only
// sweeps known to have finished, never the one currently on the ring.
func (a Stats) CompletedSweeps() int {
	switch a.Round {
	case 1:
		if a.OriginalHoldSize() || a.Learning && a.HeldMiB > 0 {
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

// Removing unselected buffers never shortens a gap within a group. The
// four required neighbours on each side also keep different groups at
// least nine tiles apart. This lets the tray check the exact reservation
// using the compact map, without receiving any discovery positions.
func (a Stats) validLearnedMap() bool {
	if len(a.Tiles) == 0 || len(a.Tiles) > holdLimit || a.HeldMiB != 16*len(a.Tiles) {
		return false
	}
	var footprint learnedFootprint
	faulty := 0
	for i, tile := range a.Tiles {
		switch tile {
		case '.':
		case 'm':
			if i < edgeGuard || i+edgeGuard >= len(a.Tiles) {
				return false
			}
			footprint.include(i)
			faulty++
		default:
			return false
		}
	}
	return faulty == a.Faulty && footprint.clusters == a.Clusters &&
		len(a.Tiles) == footprint.reservation(a.Model, a.TestedMiB/16)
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
		a.validLearnedMap() &&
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
