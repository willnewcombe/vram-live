package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/willnewcombe/vram-live/internal/worker"
)

// The cache only informs the ETA. The tray never restores worker stats,
// device identifiers, sessions, outcomes or allocation evidence from it.
const (
	timingWindow    = 5
	timingGroups    = 8
	timingFileLimit = 32 << 10
)

type elapsedSample struct {
	Seconds int
	PassMS  [2][5]int
}

type timingGroup struct {
	Model     string
	MiB, Mode int
	Samples   []elapsedSample
}

type timingHistory struct {
	path   string
	groups []timingGroup
}

func (g timingGroup) matches(a worker.Stats) bool {
	return g.Model == a.Model && g.MiB == a.TotalMiB && g.Mode == timingSlot(a)
}

func (g timingGroup) valid() bool {
	if !strings.HasPrefix(g.Model, "RTX ") || len(g.Model) > 24 || g.MiB < 7680 || g.MiB > 24576 ||
		g.Mode < 0 || g.Mode > 2 || len(g.Samples) == 0 || len(g.Samples) > timingWindow {
		return false
	}
	for _, s := range g.Samples {
		if s.Seconds < 1 || s.Seconds > 30*60 {
			return false
		}
		total := 0
		for r, row := range s.PassMS {
			for _, ms := range row {
				if g.Mode == 1 && r == 1 {
					if ms != 0 {
						return false
					}
					continue
				}
				if ms <= 0 || ms > 30*60*1000 {
					return false
				}
				total += ms
			}
		}
		// Allow truncation of the elapsed seconds and rounding of sweeps.
		if total > (s.Seconds+2)*1000 {
			return false
		}
	}
	return true
}

func openTimingHistory() timingHistory {
	root := os.Getenv("LOCALAPPDATA")
	if !filepath.IsAbs(root) || strings.HasPrefix(root, `\\`) {
		return timingHistory{}
	}
	h := timingHistory{path: filepath.Join(root, "VRAM-Live", "scan-timings.json")}
	f, err := os.Open(h.path)
	if err != nil {
		return h
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, timingFileLimit+1))
	var groups []timingGroup
	if err != nil || len(data) > timingFileLimit || json.Unmarshal(data, &groups) != nil || len(groups) > timingGroups {
		return h
	}
	for _, g := range groups {
		if !g.valid() {
			return h
		}
	}
	h.groups = groups
	return h
}

// Failure to write an optional estimate must never stop a scan. Replace
// the whole file only after writing and closing its sibling successfully.
func (h *timingHistory) save() {
	if h.path == "" {
		return
	}
	dir := filepath.Dir(h.path)
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	f, err := os.CreateTemp(dir, ".timings-*")
	if err != nil {
		return
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(h.groups)
	if f.Close() == nil && err == nil {
		_ = os.Rename(f.Name(), h.path)
	}
}

func (h *timingHistory) record(a worker.Stats, t scanTiming) {
	g := timingGroup{Model: a.Model, MiB: a.TotalMiB, Mode: timingSlot(a)}
	index := slices.IndexFunc(h.groups, func(x timingGroup) bool { return x.matches(a) })
	if index >= 0 {
		g.Samples = h.groups[index].Samples
	}
	if len(g.Samples) == timingWindow {
		g.Samples = g.Samples[1:]
	}
	g.Samples = append(g.Samples, elapsedSample{Seconds: t.seconds, PassMS: t.ms})
	if !g.valid() {
		return
	}
	if index >= 0 {
		h.groups = slices.Delete(h.groups, index, index+1)
	}
	if len(h.groups) == timingGroups {
		h.groups = h.groups[1:]
	}
	h.groups = append(h.groups, g)
	h.save()
}

// Use the median of recent scans for predictions. Keep the most recent
// elapsed duration separate for the "Last scan took" label.
func (c *controller) predictedTiming(a worker.Stats) (scanTiming, int) {
	for _, g := range c.durationHistory.groups {
		if !g.matches(a) {
			continue
		}
		median := func(value func(elapsedSample) int) int {
			var sorted [timingWindow]int
			n := len(g.Samples)
			for i, s := range g.Samples {
				sorted[i] = value(s)
			}
			slices.Sort(sorted[:n])
			return (sorted[(n-1)/2] + sorted[n/2] + 1) / 2
		}
		t := scanTiming{model: g.Model, size: g.MiB, seconds: median(func(s elapsedSample) int { return s.Seconds })}
		for i, row := range t.ms {
			for j := range row {
				t.ms[i][j] = median(func(s elapsedSample) int { return s.PassMS[i][j] })
			}
		}
		return t, g.Samples[len(g.Samples)-1].Seconds
	}
	t := c.timings[timingSlot(a)]
	if t.model == "" || t.model != a.Model || t.size != a.TotalMiB {
		return scanTiming{}, 0
	}
	return t, t.seconds
}
