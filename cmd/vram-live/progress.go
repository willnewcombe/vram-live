package main

import (
	"fmt"
	"math"
	"time"

	"github.com/willnewcombe/vram-live/internal/worker"
)

const gpuSweeps = worker.Passes - 4

// A completed duration or a prediction for one GPU, capacity and mode.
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
	if a.Model == "" || a.Round < 1 || a.Round > 2 || a.ExtendedSeconds != 0 ||
		a.ElapsedSeconds <= 0 || a.ElapsedSeconds > 30*60 || a.Probes != 0 || a.HeatPaused || a.HeatPauses != 0 || c.hot || c.flagged {
		return
	}
	switch c.status.code {
	case "clear", "faults":
		if !a.ScanOnly || !a.DiagnosticResult(c.status.code == "faults") {
			return
		}
	case "held", "partial", "learned":
		if a.Round != 2 || a.Pairs != 1 || a.Sweep != worker.Passes || a.Stage != "Hold" ||
			a.ScanOnly || a.Learning != (c.status.code == "learned") ||
			a.Learning && !a.LearnedResult() || !a.Learning && !c.displayHoldValid() {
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
	c.durationHistory.record(a, t)
}

type scanView struct {
	interruption string
	percent      int
	eta          string
	lastSeconds  int    // duration of the previous scan only
	untilResult  string // conditional estimate including time before the scan
	seconds      int    // queue countdown only
	wake         bool
}

func (c *controller) scanView(d displayState) scanView {
	if d.Status.code == "wait" || d.Status.code == "queued" {
		v := scanView{interruption: c.interruption}
		expected, last := c.predictedTiming(d.Stats)
		if !d.Hot {
			v.lastSeconds = last
		}
		if d.Status.code == "wait" {
			if d.Stats.IdleChecks > 0 && v.lastSeconds > 0 {
				v.untilResult = estimatedTime(expected.seconds + quietSeconds(d.Stats.IdleChecks))
			}
			return v
		}
		delay := max(0, int(math.Ceil(c.due.Sub(c.last).Seconds())))
		v.seconds = delay
		v.wake = !c.lastWake.IsZero() && c.due.Equal(c.lastWake.Add(wakeDelay)) && !c.retried
		if v.wake && delay > 0 && v.lastSeconds > 0 {
			v.untilResult = estimatedTime(delay + quietSeconds(0) + expected.seconds)
		}
		return v
	}
	if d.Status.code != "scan" || d.Hot {
		return scanView{}
	}
	a := d.Stats
	if !d.normalScan() {
		return extendedProgress(a.ExtendedSeconds)
	}
	expected, _ := c.predictedTiming(a)
	return scanProgress(a, expected)
}

// The first idle reading is immediate. Waiting for the desktop, a busy
// GPU or the previous worker to exit can take arbitrarily long.
func quietSeconds(done int) int {
	return (worker.IdleReadings - max(1, done)) * int(worker.IdleInterval/time.Second)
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
	if d.Status.code == "wait" && d.visualCode() == "wait" && d.Stats.Idle.RequiredMiB > 0 {
		st, _, _, _ := d.hero()
		if d.scanOnly() {
			return "Scan only · " + st.heading
		}
		return st.heading
	}
	if d.Progress.wake && d.Progress.seconds > 0 {
		return fmt.Sprintf("Waking up · GPU check in %d s", d.Progress.seconds)
	}
	return d.stateStyle().caption
}

// Work from one complete readiness snapshot. The status text and sensor
// reading can arrive on different tray ticks.
func (d displayState) waitHero(st stateStyle) (stateStyle, string, string, string) {
	a := d.Stats
	r := a.Idle
	switch {
	case r.DesktopBusy:
		st.heading = "Waiting for the desktop"
		if r.Reason.ValidBlock() {
			return st, string(r.Reason) + ". Return to the desktop and close games or full-screen apps.", "", ""
		}
		return st, "Return to the desktop and close games or full-screen apps. We’ll check again automatically.", "", ""
	case a.IdleChecks > 0:
		st.heading = "GPU settling"
		return st, "Keep games closed. The scan starts automatically if GPU activity stays low.",
			fmt.Sprintf("%d/%d", a.IdleChecks, worker.IdleReadings), "quiet checks"
	case r.RequiredMiB > a.FreeMiB:
		st.heading = "More VRAM needed"
		if r.LoadPercent >= worker.IdleLoadLimit {
			st.heading = "GPU and VRAM busy"
			return st, a.IdleDetail(), fmt.Sprintf("%d%%", r.LoadPercent), "GPU use"
		}
		return st, a.IdleDetail(), "", ""
	case r.LoadPercent >= worker.IdleLoadLimit:
		st.heading = "GPU is busy"
		return st, fmt.Sprintf("There’s enough free VRAM. Close games and GPU tests or wait for usage to drop below %d%%.", worker.IdleLoadLimit),
			fmt.Sprintf("%d%%", r.LoadPercent), "GPU use"
	case a.Model == "":
		return st, "Checking your graphics card and sensors. Keep games and other GPU tests closed.", "", ""
	default:
		return st, "Checking free memory and GPU activity. Keep games and other GPU tests closed.", "", ""
	}
}

func (d displayState) tipDetail() string {
	if d.visualCode() == "unverified" && expandedHold(d.Stats) {
		return fmt.Sprintf("%d MiB reserved · Unverified. Review the report.", d.Stats.HeldMiB)
	}
	if d.Progress.interruption != "" && d.showProgress() {
		return "No hold. One retry when idle. " + d.Progress.interruption
	}
	if d.Status.code == "scan" && d.visualCode() == "scan" {
		st, _, _, _ := d.hero()
		return st.heading + " · Keep games closed"
	}
	if d.Progress.untilResult != "" && d.showProgress() {
		if d.Status.code == "wait" {
			return fmt.Sprintf("%d of %d quiet readings · %s if idle", d.Stats.IdleChecks, worker.IdleReadings, d.Progress.untilResult)
		}
		return d.Progress.untilResult + " if idle · Keep games closed"
	}
	if d.Status.code == "wait" && d.visualCode() == "wait" {
		if detail := d.Stats.IdleDetail(); detail != "" {
			return detail
		}
	}
	return d.Status.detail
}
