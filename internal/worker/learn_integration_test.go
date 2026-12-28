//go:build linux && simulation

package worker

import (
	"archive/zip"
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Exercise the actual worker handshake, both scans and a clean pipe shutdown.
// Each subprocess gets its own result directory and simulated GPU.
func TestLearningProcess(t *testing.T) {
	if os.Getenv("VRAM_SIM_LEARN_CHILD") == "1" {
		Run()
		return
	}
	if os.Getenv("VRAM_INTEGRATION") != "1" {
		t.Skip("set VRAM_INTEGRATION=1 for process tests")
	}
	for _, sim := range []string{
		"fault", "learn-single", "learn-small", "learn-weak", "learn-fresh",
		"learn-loaded-lost", "learn-alone-mask", "learn-reserve",
	} {
		t.Run(sim, func(t *testing.T) {
			t.Parallel()
			testLearningProcess(t, sim)
		})
	}
}

func testLearningProcess(t *testing.T, sim string) {
	wantHold := sim == "learn-single" || sim == "learn-small" || sim == "fault"
	// Check adaptive and memory-limited sizes, plus explicit learning
	// on the card that would normally use the built-in profile.
	model, capacity, groups, affected := "RTX 4060", 8192, 2, 2
	sample, retained, second := 319, 31, 288
	switch sim {
	case "learn-single":
		groups, affected, retained, second = 1, 1, 17, 302
	case "fault":
		model, capacity, groups, affected = "RTX 3090 Ti", 24576, 1, 3
		sample, retained, second = 1305, 128, 1215
	}
	root := t.TempDir()
	trip := filepath.Join(root, "simulated-trip")
	pause := filepath.Join(root, "simulated-pause")
	paused, cooled := false, false
	var session string
	ctx, cancel := context.WithTimeout(context.Background(), 105*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestLearningProcess$")
	cmd.Env = append(os.Environ(), "SIM="+sim, "LOCALAPPDATA="+root,
		"VRAM_SIM_LEARN_CHILD=1", "VRAM_SIMULATED_TRIP="+trip, "VRAM_SIMULATED_PAUSE="+pause)
	in, err := cmd.StdinPipe()
	must(err)
	out, err := cmd.StdoutPipe()
	must(err)
	cmd.Stderr = cmd.Stdout
	must(cmd.Start())
	defer func() {
		cancel()
		if cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	}()
	_, err = io.WriteString(in, "VRAM3 learn\n")
	must(err)
	var last Stats
	var idleChecks int
	var verdict string
	stream := bufio.NewScanner(out)
	for stream.Scan() {
		line, ok := strings.CutPrefix(stream.Text(), Prefix)
		if !ok {
			continue
		}
		code, detail, ok := strings.Cut(line, "|")
		if !ok {
			t.Fatal("malformed status")
		}
		switch code {
		case "wait", "scan", "ping", "note":
		case "stats":
			last, ok = ReadStats(detail)
			if !ok || last.ScanOnly || !last.Learning || last.Model != model || last.TotalMiB != capacity {
				t.Fatalf("invalid learning telemetry: %s", detail)
			}
			if last.Session == "" && last.IdleChecks > 0 {
				idleChecks++
				if last.IdleChecks != idleChecks || last.Idle.RequiredMiB != capacity/2+2048 {
					t.Fatal("missing quiet GPU sample", idleChecks, last.IdleChecks, last.Idle)
				}
			}
			if last.Session != "" && (idleChecks != IdleReadings-1 || last.IdleChecks != 0 || last.Idle != (IdleReading{})) {
				t.Fatal("scan started with incorrect readiness history", idleChecks, last)
			}
			if !wantHold && last.LearnedResult() {
				t.Fatal("premature positive on a failed test", last)
			}
			if last.HeatPaused && (last.LearnedResult() || last.HeldMiB != retained*16 || last.Session != session || !paused) {
				t.Fatal("invalid paused allocation set", last)
			}
		case "heat-pause":
			if sim != "learn-small" || verdict != "learned" || paused {
				t.Fatal("unexpected heat pause", code, detail)
			}
			paused = true
			must(os.Remove(pause))
		case "learned", "failed":
			if sim == "learn-small" && code == "learned" && paused && !cooled {
				if last.Session != session || !last.LearnedResult() || last.HeatPauses != 1 || last.HeatRechecks != 1 || last.Probes != 1 || last.HeldMiB != retained*16 {
					t.Fatal("lost learned selection across cooling", last)
				}
				cooled = true
				must(in.Close())
				continue
			}
			if verdict != "" || (code == "learned") != wantHold || detail == "" {
				t.Fatal("unexpected worker outcome", verdict, code, detail)
			}
			verdict = code
			if strings.Contains(detail, "leaked memory") || strings.Contains(detail, "double release") {
				t.Fatal(detail)
			}
			if wantHold && (!last.LearnedResult() || last.Clusters != groups || last.Faulty != affected ||
				last.Total != affected || last.Primary != affected || last.TestedMiB != sample*16 || last.HeldMiB != retained*16) {
				t.Fatal("unexpected learning verdict or hold budget", last)
			}
			if wantHold {
				if last.PartPermille != 0 || last.ExtendedSeconds != 0 || last.ElapsedSeconds <= 0 ||
					last.DeviceDone != [2]int{nativePasses, nativePasses} {
					t.Fatal("incomplete timing on hold", last)
				}
				for r, durations := range last.HostMS {
					for _, ms := range durations {
						if ms <= 0 || last.DeviceMS[r] <= 0 {
							t.Fatal("missing sweep timing", last)
						}
					}
				}
				report, err := os.ReadFile(filepath.Join(root, "VRAM-Live", "Results", last.Session, "Report.html"))
				must(err)
				if !strings.Contains(string(report), "Learned hold active at this check") {
					t.Fatal("worker declared a hold without an active report")
				}
			}
			if sim == "fault" {
				// Trigger a synthetic heat trip only after validation. A
				// learned 3090 Ti must not request legacy cooldown recovery.
				must(os.WriteFile(trip, nil, 0600))
			} else if sim == "learn-small" {
				session = last.Session
				must(os.WriteFile(pause, nil, 0600))
			} else {
				must(in.Close())
			}
		case "heat-stop":
			if sim != "fault" || verdict != "learned" || detail != "85 70" {
				t.Fatal("unexpected heat stop", verdict, code, detail)
			}
			verdict = code
		default:
			// No startup registration, legacy hold, diagnostic, cooldown or
			// fallback to a less strict mode, even if the pattern disappears.
			t.Fatal("unexpected worker signal", code, detail)
		}
	}
	must(stream.Err())
	if err := cmd.Wait(); err != nil || verdict == "" || !ValidSessionName(last.Session) {
		t.Fatal("missing result or worker did not exit", last, err)
	}
	if sim == "learn-small" && !cooled {
		t.Fatal("missing learned recheck")
	}
	if sim == "fault" && verdict != "heat-stop" {
		t.Fatal("missing heat stop")
	}
	dir := filepath.Join(root, "VRAM-Live", "Results", last.Session)
	checkLearningFiles(t, dir, sim, wantHold, sample, retained, second, affected)
}

func checkLearningFiles(t *testing.T, dir, sim string, wantHold bool, sample, retained, second, affected int) {
	t.Helper()
	z, err := zip.OpenReader(dir + ".zip")
	must(err)
	defer z.Close()
	if len(z.File) != len(sessionFiles) {
		t.Fatal("incomplete result archive")
	}
	report, err := os.ReadFile(filepath.Join(dir, "Report.html"))
	must(err)
	if !strings.Contains(string(report), "Historical snapshot.") || strings.Contains(string(report), "Learned hold active at this check") {
		t.Fatal("closed worker left a live result")
	}
	readCSV := func(name string) [][]string {
		f, err := os.Open(filepath.Join(dir, name))
		must(err)
		defer f.Close()
		return logs(t, f)[1:]
	}
	pairs := readCSV("pairs.csv")
	if sim == "learn-weak" || sim == "learn-fresh" {
		if len(pairs) != 0 {
			t.Fatal("a rejected scan produced a verification pair")
		}
	} else if len(pairs) != 1 || (pairs[0][5] == "true") != (sim != "learn-loaded-lost") ||
		(pairs[0][6] == "true") != wantHold {
		t.Fatal("unexpected verification evidence", pairs)
	}
	rows := readCSV("blocks.csv")
	discovered, selected, faults, fresh, badFresh := 0, 0, 0, 0, 0
	for _, row := range rows {
		switch row[0] {
		case "1":
			discovered++
			if row[7] == "true" {
				selected++
				if row[8] == "learned" {
					faults++
				}
			}
		case "2":
			fresh++
			if row[3] != "0" {
				badFresh++
			}
			if sim != "learn-fresh" && row[2] != "68" {
				t.Fatal("unexpected short verification", row)
			}
		default:
			t.Fatal("unexpected allocation round", row)
		}
	}
	if discovered != sample || (sim == "learn-weak" && (selected != 0 || fresh != 0)) ||
		(sim != "learn-weak" && (selected != retained || faults != affected || fresh != second)) ||
		(sim == "learn-fresh") != (badFresh > 0) {
		t.Fatal("unexpected scan history", discovered, selected, faults, fresh, badFresh)
	}
}
