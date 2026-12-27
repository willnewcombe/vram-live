//go:build simulation

package main

import (
	"os"
	"strings"
	"testing"

	"github.com/willnewcombe/vram-live/internal/worker"
)

func withTiming(a worker.Stats, seconds int) worker.Stats {
	a.ElapsedSeconds = seconds
	for r := 0; r < a.Round; r++ {
		part := seconds * 1000 / (a.Round * 6)
		a.HostMS[r] = [4]int{part, part, part, part}
		a.DeviceDone[r], a.DeviceMS[r] = gpuSweeps, part
	}
	return a
}

func timedHold(seconds int) worker.Stats {
	return withTiming(worker.Stats{Model: "RTX 3090 Ti", TotalMiB: 24576, Round: 2, Sweep: worker.Passes, Stage: "Hold", HeldMiB: 2048, Pairs: 1, Session: "20010101-123000.456"}, seconds)
}

func TestLocalTimingScopeAndMedian(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	c := controller{durationHistory: openTimingHistory()}
	c.status.code = "partial"
	for _, seconds := range []int{60, 110, 120, 130, 140, 800} {
		c.stats = timedHold(seconds)
		c.saveTiming()
	}
	c.stats, c.status.code = withTiming(diagnosticMismatch(), 35), "faults"
	c.saveTiming()
	c.stats, c.status.code = withTiming(learnedSnapshot(), 75), "learned"
	c.saveTiming()

	data, err := os.ReadFile(c.durationHistory.path)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{"Session", "Held", "Fault", "Tile", "Pair", "20010101", "learned", "partial"} {
		if strings.Contains(string(data), private) {
			t.Fatal("saved more than durations and scope", private)
		}
	}
	next := controller{durationHistory: openTimingHistory()}
	if len(next.durationHistory.groups) != 3 || len(next.durationHistory.groups[0].Samples) != timingWindow {
		t.Fatal("history bounds", next.durationHistory)
	}
	for _, tc := range []struct {
		a            worker.Stats
		median, last int
	}{
		{timedHold(130), 130, 800}, {diagnosticMismatch(), 35, 35}, {learnedSnapshot(), 75, 75},
		{worker.Stats{Model: "RTX 3090 Ti", TotalMiB: 24575}, 0, 0},
		{worker.Stats{Model: "RTX 3090 Ti", TotalMiB: 24576, Learning: true}, 0, 0},
		{worker.Stats{Model: "RTX 4060 Ti", TotalMiB: 8192, ScanOnly: true}, 0, 0},
	} {
		prediction, last := next.predictedTiming(tc.a)
		if prediction.seconds != tc.median || last != tc.last {
			t.Fatal("wrong scope or median", tc, prediction, last)
		}
	}
	ready := worker.Stats{Model: "RTX 3090 Ti", TotalMiB: 24576, IdleChecks: 2}
	v := next.scanView(displayState{Status: update{code: "wait"}, Stats: ready})
	if v.untilResult != estimatedTime(130+quietSeconds(2)) || v.lastSeconds != 800 {
		t.Fatal(v)
	}
	ready.IdleChecks = 0
	if next.scanView(displayState{Status: update{code: "wait"}, Stats: ready}).untilResult != "" {
		t.Fatal("countdown on uncertain wait")
	}
	v = next.scanView(displayState{Status: update{code: "scan"}, Stats: ready})
	if v.percent != 0 || v.eta != estimatedTime(109+7) {
		t.Fatal("missing per-pass median", v)
	}
	if next.stats != (worker.Stats{}) || next.reportSession != "" {
		t.Fatal("restored old evidence")
	}
}

func TestTimingExcludesUnverifiedAndInterruptedScans(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	c := controller{durationHistory: openTimingHistory()}
	for _, change := range []func(*controller){
		func(c *controller) { c.status.code = "failed" },
		func(c *controller) { c.status.code = "unverified" },
		func(c *controller) { c.stats.ExtendedSeconds = 1 },
		func(c *controller) { c.stats.HeatPaused = true },
		func(c *controller) { c.stats.Pending = true },
		func(c *controller) { c.stats.Probes = 1 },
		func(c *controller) { c.stats.HeatPauses = 1 },
		func(c *controller) { c.stats.Shifted = true },
		func(c *controller) { c.stats.DeviceDone[1]-- },
		func(c *controller) { c.stats.HostMS[0][2] = 0 },
	} {
		c.stats, c.status.code = timedHold(105), "held"
		change(&c)
		c.saveTiming()
	}
	if len(c.durationHistory.groups) > 0 || c.timings[0].seconds != 0 {
		t.Fatal("saved a partial duration")
	}
	if _, err := os.Stat(c.durationHistory.path); !os.IsNotExist(err) {
		t.Fatal("created a cache prematurely")
	}
}

func TestTimingCorruptionAndScopeBounds(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	c := controller{durationHistory: openTimingHistory()}
	c.status.code = "held"
	for i := 0; i < timingGroups+1; i++ {
		c.stats = timedHold(100)
		c.stats.TotalMiB -= i
		c.saveTiming()
	}
	next := controller{durationHistory: openTimingHistory()}
	if len(next.durationHistory.groups) != timingGroups {
		t.Fatal("wrong group count")
	}
	if _, last := next.predictedTiming(timedHold(100)); last != 0 {
		t.Fatal("stale scope persisted")
	}
	for _, bad := range []string{"{", strings.Repeat("X", timingFileLimit+1), `[{"Model":"RTX 3090 Ti","MiB":24576,"Mode":0,"Samples":[{"Seconds":120}]}]`} {
		if err := os.WriteFile(c.durationHistory.path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if len(openTimingHistory().groups) != 0 {
			t.Fatal("accepted malformed cache")
		}
	}
	t.Setenv("LOCALAPPDATA", "")
	c = controller{durationHistory: openTimingHistory(), stats: timedHold(100), status: update{code: "held"}}
	c.saveTiming()
	if c.durationHistory.path != "" || len(c.durationHistory.groups) != 1 {
		t.Fatal("memory-only fallback")
	}
}
