package main

import (
	"fmt"
	"math"
	"strings"

	"github.com/willnewcombe/vram-live/internal/worker"
)

const gpuSweeps = worker.Passes - 4

// One slot per mode, in RAM only. A previous run can inform the estimate
// after wake. No addresses, result, sample map or session name survive here.
type scanTiming struct {
	model         string
	size, seconds int
	ms            [2][5]int // Four host passes and one group of GPU sweeps per round.
}

func timingSlot(a worker.Stats) int {
	if a.ScanOnly {
		return 1
	}
	if a.Learning {
		return 2
	}
	return 0
}

func (c *controller) saveTiming() {
	a := c.stats
	if a.Model == "" || a.Round < 1 || a.Round > 2 || a.ExtendedSeconds != 0 {
		return
	}
	switch c.status.code {
	case "clear", "faults":
		if !a.ScanOnly || !a.DiagnosticResult(c.status.code == "faults") {
			return
		}
	case "held", "partial", "learned":
		if a.Round != 2 || a.Pairs != 1 || a.HeatPaused || c.hot || c.flagged {
			return
		}
	default:
		return
	}
	t := scanTiming{model: a.Model, size: a.TotalMiB, seconds: a.ElapsedSeconds}
	for i := 0; i < a.Round; i++ {
		if a.DeviceDone[i] != gpuSweeps || a.DeviceMS[i] <= 0 {
			return
		}
		for j, m := range a.HostMS[i] {
			if m <= 0 {
				return
			}
			t.ms[i][j] = m
		}
		t.ms[i][4] = a.DeviceMS[i]
	}
	c.timings[timingSlot(a)] = t
}

type scanView struct {
	percent     int
	eta         string
	lastSeconds int // duration of the previous scan only
	seconds     int // queue countdown only
	wake        bool
}

func (c *controller) scanView(d displayState) scanView {
	if d.Status.code == "wait" || d.Status.code == "queued" {
		v := scanView{}
		last := c.timings[timingSlot(d.Stats)]
		if last.model == d.Stats.Model && last.size == d.Stats.TotalMiB {
			v.lastSeconds = last.seconds
		}
		if d.Status.code == "wait" {
			return v
		}
		delay := max(0, int(math.Ceil(c.due.Sub(c.last).Seconds())))
		v.seconds = delay
		v.wake = !c.lastWake.IsZero() && c.due.Equal(c.lastWake.Add(wakeDelay)) && !c.retried
		return v
	}
	if d.Status.code != "scan" || d.Hot {
		return scanView{}
	}
	a := d.Stats
	if !d.normalScan() {
		return extendedProgress(a.ExtendedSeconds)
	}
	return scanProgress(a, c.timings[timingSlot(a)])
}

func extendedProgress(elapsed int) scanView {
	// The optional test always finishes its last pair, even if that
	// carries it past its target. The hour is not a hard deadline.
	v := scanView{percent: min(99, 100*elapsed/3600), eta: "Finishing round"}
	if elapsed < 3600 {
		v.eta = fmt.Sprintf("%02d:%02d to 60 min", (3600-elapsed)/60, (3600-elapsed)%60)
	}
	return v
}

func estimatedTime(seconds int) string {
	if seconds < 5 {
		return "Almost done"
	}
	// Coarse estimates avoid implying second-by-second precision.
	step := 5
	if seconds >= 60 {
		step = 10
	}
	if seconds >= 300 {
		step = 30
	}
	n := ((seconds + step/2) / step) * step
	if n < 60 {
		return fmt.Sprintf("About %d s left", n)
	}
	if n%60 == 0 {
		return fmt.Sprintf("About %d min left", n/60)
	}
	return fmt.Sprintf("About %d min %d s left", n/60, n%60)
}

func finalChecks(a worker.Stats) bool {
	return a.ScanOnly && a.Stage == "Test complete" ||
		a.Round == 2 && (a.Stage == "Held alone" || a.Pairs > 0 || a.Stage == "Hold")
}

// Progress follows work, not a countdown. The first two patterns are
// generated on the CPU and are much slower than the other two. All 64 GPU
// sweeps together can be faster than just one host pass. Use fixed weights
// so a change of pace never makes the bar go backwards. Reserve the end
// for comparing the held sample and publishing the result.
func scanProgress(a worker.Stats, last scanTiming) scanView {
	rounds := 2
	if a.ScanOnly {
		rounds = 1
	}
	weights := [5]int{18, 18, 10, 10, 6}
	remainingMS, work, total := 0, 0, 0
	previous := a.Model != "" && last.model == a.Model && last.size == a.TotalMiB
	if !previous {
		last = scanTiming{}
	}
	base := a.HostMS[0][0]
	for r := 0; r < rounds; r++ {
		for j, w := range weights {
			// Fraction of this pass or GPU group already done.
			part := 0
			switch {
			case r+1 < a.Round || finalChecks(a):
				part = 1000
			case r+1 == a.Round:
				switch {
				case j == 4:
					passes := max(a.DeviceDone[r], a.Sweep-5)
					part = 1000 * min(gpuSweeps, passes) / gpuSweeps
				case a.Sweep > j+1 || a.HostMS[r][j] > 0:
					part = 1000
				case a.Sweep == j+1:
					part = a.PartPermille
				}
			}
			total += w
			work += part * w
			// Predict each remaining host pass from its counterpart, then
			// from a previous run, then from the first timed CPU pattern.
			ms := last.ms[r][j]
			if ms == 0 {
				ms = base * w / weights[0]
			}
			if j < 4 {
				if r == 1 && a.HostMS[0][j] > 0 {
					ms = a.HostMS[0][j]
				}
				if j == 1 && a.HostMS[r][0] > 0 {
					ms = a.HostMS[r][0]
				}
				if j == 3 && a.HostMS[r][2] > 0 {
					ms = a.HostMS[r][2]
				}
			} else if a.DeviceDone[r] >= 8 {
				ms = a.DeviceMS[r] * gpuSweeps / a.DeviceDone[r]
			} else if r == 1 && a.DeviceDone[0] == gpuSweeps {
				ms = a.DeviceMS[0]
			}
			remainingMS += ms * (1000 - part) / 1000
		}
	}
	// The hold path rests for three seconds before each verification.
	reserve := 1
	total++
	if !a.ScanOnly {
		reserve = 7
		total += 6
		if a.Round >= 2 {
			work += 3000
			reserve -= 3
		}
	}
	v := scanView{percent: min(99, work/(total*10)), eta: "Estimating time"}
	switch {
	case finalChecks(a) || a.Round == rounds && a.DeviceDone[rounds-1] == gpuSweeps:
		v.eta = "Final checks"
	case previous || base > 0:
		v.eta = estimatedTime((remainingMS+999)/1000 + reserve)
	}
	return v
}

func (d displayState) caption() string {
	if d.Status.code == "scan" && !d.Hot && d.visualCode() == "scan" {
		mode := "Scan"
		if d.scanOnly() {
			mode = "Scan only"
		}
		if d.Stats.Learning {
			mode = "Learn & hold"
		}
		if !d.normalScan() {
			mode = "Optional check"
		}
		return fmt.Sprintf("%s %d%% · %s", mode, d.Progress.percent, d.Progress.eta)
	}
	if d.Progress.wake && d.Progress.seconds > 0 {
		return fmt.Sprintf("Waking up · GPU check in %d s", d.Progress.seconds)
	}
	return d.stateStyle().caption
}

// Prefer an actionable cause to repeating the raw worker telemetry.
func (d displayState) waitMessage() string {
	switch {
	case d.Stats.IdleChecks > 0:
		return "Keep games closed. The scan starts automatically after four quiet GPU readings."
	case strings.Contains(d.Status.detail, "Waiting for the desktop"):
		return "Close games and full-screen apps. The scan starts automatically when the desktop is available."
	case strings.Contains(d.Status.detail, "GiB free"):
		return "Close games and other GPU apps to free up memory. The scan starts automatically."
	case d.Stats.Model == "":
		return "Checking your graphics card and sensors. Keep games and other GPU tests closed."
	default:
		return "Checking free memory and GPU activity. Keep games and other GPU tests closed."
	}
}

func (d displayState) tipDetail() string {
	if d.Status.code == "scan" && d.visualCode() == "scan" {
		st, _, _, _ := d.hero()
		return st.heading + " · Keep games closed"
	}
	if d.Status.code == "wait" && !d.Hot && d.Stats.IdleChecks > 0 {
		return fmt.Sprintf("%d of 4 quiet readings · Keep games closed", d.Stats.IdleChecks)
	}
	return d.Status.detail
}
