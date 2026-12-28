//go:build linux && simulation

package worker

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Exercise discovery, ownership, both verification probes, telemetry and
// shutdown through the real worker protocol. Only the GPU is simulated.
func TestExpandedProcess(t *testing.T) {
	if os.Getenv("VRAM_SIM_EXPANDED_CHILD") == "1" {
		Run()
		return
	}
	if os.Getenv("VRAM_INTEGRATION") != "1" {
		t.Skip("set VRAM_INTEGRATION=1 for process tests")
	}
	for _, tc := range []struct {
		sim         string
		held, fresh int
		failure     string
	}{
		{"expanded-quiet", 129, 1214, ""},
		{"expanded-limit", 160, 1183, ""},
		{"expanded-fresh", 129, 1214, "Error outside hold"},
		{"expanded-short", 129, 1174, "Inadequate free memory"},
	} {
		t.Run(tc.sim, func(t *testing.T) {
			t.Parallel()
			runExpandedProcess(t, tc.sim, tc.held, tc.fresh, tc.failure)
		})
	}
}

func runExpandedProcess(t *testing.T, sim string, held, fresh int, failure string) {
	root := t.TempDir()
	pause, trip := filepath.Join(root, "pause"), filepath.Join(root, "trip")
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestExpandedProcess$")
	cmd.Env = append(os.Environ(), "SIM="+sim, "LOCALAPPDATA="+root,
		"VRAM_SIM_EXPANDED_CHILD=1", "VRAM_SIMULATED_PAUSE="+pause, "VRAM_SIMULATED_TRIP="+trip)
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
	_, err = io.WriteString(in, "VRAM3 manual\n")
	must(err)
	var a Stats
	readReport := func() string {
		data, err := os.ReadFile(filepath.Join(root, "VRAM-Live", "Results", a.Session, "Report.html"))
		must(err)
		return string(data)
	}
	var selected, amber, paused, done bool
	stream := bufio.NewScanner(out)
	for stream.Scan() {
		line, ok := strings.CutPrefix(stream.Text(), Prefix)
		if !ok {
			continue
		}
		kind, detail, ok := strings.Cut(line, "|")
		if !ok || done {
			t.Fatal("unexpected worker message", line)
		}
		switch kind {
		case "device-ready", "ping", "wait", "scan":
		case "stats":
			a, ok = ReadStats(detail)
			if !ok || a.Model != holdModel || a.ScanOnly || a.Learning {
				t.Fatal("invalid original worker stats", detail)
			}
			if !selected && a.HeldMiB == 0 {
				continue
			}
			// Synthetic anchor 373. The one unexpected region must stay
			// visible, even if both verification probes find it quiet.
			if !a.Shifted || a.First != 369 || a.HeldMiB != held*16 || len(a.Tiles) != held ||
				a.Tiles[held-5] != 'x' || a.Unexpected != 1 || !ValidSessionName(a.Session) {
				t.Fatal("wrong size, map or lost warning", a)
			}
			selected = true
			if a.HeatPaused && !paused {
				if !amber || sim != "expanded-quiet" || a.HeatPauses != 1 || a.CoreC != CoreLimitC {
					t.Fatal("invalid heat pause", a)
				}
				paused = true
				must(os.WriteFile(trip, nil, 0600))
			}
		case "unverified":
			if failure != "" || amber || !selected || a.Pairs != 1 || a.DeviceDone != [2]int{64, 64} ||
				a.Primary != 3 || a.Total != 3 || a.Secondary != 1 {
				t.Fatal("missing or incomplete verification", a)
			}
			if report := readReport(); !strings.Contains(report, "<h1>Expanded hold</h1>") ||
				!strings.Contains(report, "Unverified") || strings.Contains(report, "try gaming cautiously") {
				t.Fatal("active report did not preserve the warning")
			}
			amber = true
			if sim == "expanded-quiet" {
				must(os.WriteFile(pause, nil, 0600))
			} else {
				must(in.Close())
			}
		case "heat-pause":
			if !amber || sim != "expanded-quiet" {
				t.Fatal("unexpected pause", detail)
			}
		case "thermal":
			if !paused || detail != "85 70" {
				t.Fatal("unexpected release", detail)
			}
			done = true
		case "failed":
			if failure == "" || !strings.Contains(detail, failure) || a.Pairs != 0 {
				t.Fatal("unexpected stop", detail)
			}
			done = true
		default:
			// No teal result, fallback to learning or retry is valid here.
			t.Fatal("unexpected worker outcome", line)
		}
	}
	must(stream.Err())
	if err := cmd.Wait(); err != nil || !selected || amber != (failure == "") || done != (sim != "expanded-limit") {
		t.Fatal("missing result or unclean exit", selected, amber, paused, done, err)
	}
	dir := filepath.Join(root, "VRAM-Live", "Results", a.Session)
	report := readReport()
	if !strings.Contains(report, "Historical snapshot.") || !strings.Contains(report, "64 / 64 GPU sweeps") ||
		!strings.Contains(report, "Discovery faults beyond the two expected patterns") ||
		strings.Count(report, `title="Buffer `) != held {
		t.Fatal("incomplete history, temperature analysis or reservation map")
	}
	if sim != "expanded-limit" && !strings.Contains(report, "<td>+120</td><td>16 / 64</td>") {
		t.Fatal("unexpected temperature evidence for the discovery outlier")
	}
	rows := func(name string) [][]string {
		f, err := os.Open(filepath.Join(dir, name))
		must(err)
		defer f.Close()
		return logs(t, f)[1:]
	}
	blocks := rows("blocks.csv")
	if len(blocks) != 1305+fresh {
		t.Fatal("wrong discovery or fresh coverage", len(blocks))
	}
	for i, row := range blocks[:1305] {
		if row[0] != "1" || row[2] != "68" || (row[7] == "true") != (i >= 369 && i < 369+held) {
			t.Fatal("error in contiguous discovery selection", row)
		}
	}
	if outlier := blocks[373+120]; sim != "expanded-limit" && (outlier[3] != "16" || outlier[4] != "32") {
		t.Fatal("unexpected boundary fault", outlier)
	}
	for _, row := range blocks[1305:] {
		if row[0] != "2" || row[7] != "false" || amber && (row[2] != "68" || row[3] != "0") {
			t.Fatal("invalid or incomplete fresh comparison", row)
		}
	}
	pairs := rows("pairs.csv")
	if !amber {
		if len(pairs) != 0 {
			t.Fatal("verification completed after a fresh failure", pairs)
		}
		return
	}
	extra := "0"
	if sim == "expanded-limit" {
		extra = "1"
	}
	if len(pairs) != 1 || pairs[0][2] != strconv.Itoa(fresh*16) ||
		strings.Join(pairs[0][8:12], ",") != "0,true,true,true" || pairs[0][12] != extra || pairs[0][13] != extra {
		t.Fatal("unexpected loaded or held-alone evidence", pairs)
	}
}
