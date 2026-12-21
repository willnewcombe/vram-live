//go:build simulation

package worker

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func renderSession(t *testing.T, s *test, status string, expected ...string) string {
	t.Helper()
	s.report(status)
	body, err := os.ReadFile(filepath.Join(s.dir, "Report.html"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(body)
	for _, want := range expected {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, unsafe := range []string{"<script", "http://", "https://", "%!", "NaN"} {
		if strings.Contains(got, unsafe) {
			t.Errorf("found %q", unsafe)
		}
	}
	if files, err := filepath.Glob(filepath.Join(s.dir, "*.partial")); err != nil || len(files) != 0 {
		t.Fatalf("unfinished snapshot %v (%v)", files, err)
	}
	return got
}

func TestReportWarningsAndRegions(t *testing.T) {
	s := &test{dir: t.TempDir(), start: time.Now(), live: true, unverified: true,
		selection: plan{first: 12, last: 139, anchor: 40}, decision: insideWarning(),
		telemetry: Stats{CoreC: 70, Pending: true}}
	for i := 0; i < HeldBlocks; i++ {
		s.held = append(s.held, &block{round: 1, index: 12 + i, checks: Passes, kept: true})
	}
	s.held[before].bins, s.held[before].hits = 4, 1
	s.reportedBins[before] = 5     // One new primary bin.
	s.reportedBins[before+54] = 8  // Expected secondary fault.
	s.reportedBins[before+80] = 16 // Margin fault.
	s.history = [][]*block{s.held}
	monitor := filepath.Join(s.dir, "monitor.csv")
	fresh := filepath.Join(s.dir, "fresh.csv")
	const stamp = "2020-01-01T12:00:00Z,"
	must(os.WriteFile(monitor, []byte(stamp+"Hold quick,3,3,8,8,0,70,1,0,N/A,2,999,9,12.000\n"), 0644))
	must(os.WriteFile(fresh, []byte(stamp+"deferred-busy,0,0,70,N/A,12.00\n"), 0644))
	page := renderSession(t, s, "UNVERIFIED. Check the tray for current status.",
		"Unexpected faults inside the hold", "2 GiB", "70 °C", "Unavailable", "128 × 16 MiB",
		"40, 120", "Deferred (busy)", "An automatic recheck is pending", "2 unexpected",
		`class="main hit extra"`, `class="secondary hit"`, `class="margin hit extra"`)
	if strings.Count(page, `title="Buffer `) != HeldBlocks || strings.Contains(page, ">0 °C</dd>") {
		t.Fatal("incorrect selection map or sensor value")
	}
	s.live, s.caution = false, true
	must(os.WriteFile(fresh, []byte(stamp+"recheck-mismatch,1024,57,70,N/A,16.00\n"), 0644))
	renderSession(t, s, "Failure <script>bad</script>", "Fresh memory returned errors", "Failed · no valid hold", "1024 MiB", "<td>57</td>", "&lt;script&gt;")
}

func TestReportMissingLogsAndFreshScan(t *testing.T) {
	s := &test{dir: t.TempDir(), start: time.Now()}
	renderSession(t, s, "Stopped", "No active hold", "No held probe readings", "No completed fresh scan")
	s.history = [][]*block{{{round: 1, checks: Passes}}, {{round: 2, checks: 2, hits: 1, errors: 9}}}
	renderSession(t, s, "Stopped", "Fresh memory returned errors", "9 incorrect words", "Fresh allocations returned incorrect data")
}

func TestReportBoundedProbeHistory(t *testing.T) {
	s := &test{dir: t.TempDir(), start: time.Now(), live: true, decision: decision{mode: active}}
	const line = "2020-01-01T12:00:00+01:00,Hold <script>,3,3,8,8,0,54,0,0,75,0,128,10,123.0\n"
	path := filepath.Join(s.dir, "monitor.csv")
	must(os.WriteFile(path, []byte(strings.Repeat(line, 1000)+"truncated"), 0644))
	if got := len(recentProbes(s.dir)); got != 48 {
		t.Fatal(got)
	}
	renderSession(t, s, "Test", "48 probes", "Hold &lt;script&gt;", "75 °C", "Both patterns repeated")
	must(os.WriteFile(path, []byte("bad,line\n"+strings.Replace(line, ",3,3,", ",2,3,", 1)), 0644))
	renderSession(t, s, "Test", "Main pattern changed", "Stop GPU work")
}

func TestReportLongSessionThermalStop(t *testing.T) {
	start := time.Date(2030, 6, 1, 23, 45, 0, 0, time.UTC)
	s := &test{dir: t.TempDir(), start: start, live: true, decision: decision{mode: diagnostic}, telemetry: Stats{CoreC: 61}}
	for i := 0; i < HeldBlocks; i++ {
		s.held = append(s.held, &block{round: 1, index: i, checks: Passes, kept: true})
	}
	s.timeline.reading(start, 61, 0)
	s.timeline.probe(start, 61, 0)
	renderSession(t, s, diagnostic+". Check the tray for current status.",
		"3.10 beta", "Active · partial match", "Second pattern unconfirmed", "Game stability remains uncertain.", "Memory Unavailable")

	// First and peak extra faults are beyond the 48-probe chart. Tied
	// counts keep the original peak time. A later clean probe cannot erase it.
	for i := 1; i <= 70; i++ {
		at := start.Add(time.Duration(i) * time.Minute)
		core, extra := 63, 0
		switch i {
		case 1:
			core, extra = 70, 2
		case 2:
			core, extra = 76, 9
		case 3:
			core, extra = 78, 9
		case 69:
			core, extra = 71, 5
		}
		s.timeline.reading(at, core, 0)
		s.timeline.probe(at, core, extra)
	}
	for i := 0; i < 20; i++ {
		s.timeline.fresh("deferred-busy", 0)
	}
	s.timeline.fresh("recheck-deferred-busy", 0)
	s.unverified, s.decision, s.telemetry.Pending = true, insideWarning(), true
	renderSession(t, s, unverified+". Check the tray for current status.",
		"Degraded · stop GPU work", "An automatic recheck is pending", "71 held probes",
		"First extra", "01 Jun 23:46:00", "2 regions", "Peak count", "01 Jun 23:47:00", "9 regions",
		"Last extra", "02 Jun 00:54:00", "5 regions", "70 to 78 °C · 4 probes", "61 to 63 °C · 67 probes",
		"cannot establish a thermal cause", "0 of 21 tested fresh memory. 21 skipped while busy.",
		"No fresh memory was tested by these additional checks.")
	s.live, s.caution, s.telemetry.CoreC = false, true, 85
	s.timeline.reading(start.Add(71*time.Minute), 85, 0)
	page := renderSession(t, s, thermalTrip{core: 85, holding: true}.Error()+" No active hold.",
		"Temperature limit reached", "GPU core reached 85 C (85 C limit)", "Stopped · no valid hold",
		"Stopped at 02 Jun 2030, 00:56:00 Z", "Released memory</dt><dd>2 GiB", "Historical snapshot.",
		"Check the tray for cooldown or a new scan", "Core 85 °C", "76 °C core", "Stop GPU work")
	for _, stale := range []string{"Selected memory", "automatic recheck is pending", "stays reserved", "Active · partial match"} {
		if strings.Contains(page, stale) {
			t.Errorf("stale status %q", stale)
		}
	}
}

func TestReportHeatPause(t *testing.T) {
	for _, mode := range []string{"original", "learning"} {
		t.Run(mode, func(t *testing.T) {
			var s *test
			if mode == "learning" {
				s = learningReportFixture(t)
			} else {
				ds := reportDiscovery(200, 203, 206)
				p, err := derivePlan(ds)
				if err != nil {
					t.Fatal(err)
				}
				s = &test{dir: t.TempDir(), live: true, selection: p, history: [][]*block{ds},
					held: ds[p.first : p.last+1], decision: decision{mode: active}, verifications: 1}
			}
			s.stage = "Heat pause"
			s.telemetry.CoreC, s.telemetry.HeatPaused, s.telemetry.HeatPauses = 80, true, 1
			page := renderSession(t, s, s.decision.mode, `class="mast warn"`, "<h1>Heat pause</h1>",
				"Stop GPU work", "still reserved and unverified", "temperature monitoring continues",
				"30 continuous seconds", "at or below 75 °C", "below 92 °C", "85 °C core or 96 °C memory",
				"Heat pauses</strong> &nbsp; 1", "Completed checks after cooling</strong> &nbsp; 0")
			if mode == "learning" && !strings.Contains(page, "80 °C during scans · 85 °C during a hold") {
				t.Fatal("misleading learned hold temperature limit")
			}
			s.stage, s.telemetry.CoreC = "Heat recheck", 72
			check := renderSession(t, s, s.decision.mode, `class="mast warn"`, "<h1>Heat recheck</h1>", "unverified")
			for _, stale := range []string{`class="mast good"`, "try gaming", s.decision.mode} {
				if strings.Contains(page, stale) || strings.Contains(check, stale) {
					t.Errorf("stale approval during heat pause or recheck %q", stale)
				}
			}

			s.stage, s.telemetry.HeatPaused, s.telemetry.HeatRechecks = "Hold", false, 1
			renderSession(t, s, s.decision.mode, `class="mast good"`, "Completed checks after cooling</strong> &nbsp; 1")
			if mode == "original" {
				s.unverified = true
				s.telemetry.HeatPaused, s.telemetry.HeatPauses = true, 2
				renderSession(t, s, "Hold", "<h1>Heat pause</h1>", "Earlier unexpected errors")
				s.telemetry.HeatPaused, s.telemetry.HeatRechecks = false, 2
				renderSession(t, s, "Hold", `class="mast warn"`, "remains unverified")
			}

			// A user can release the hold before the next recheck.
			s.live, s.telemetry.HeatPaused = false, true
			s.telemetry.HeatPauses++
			clear(s.owners)
			page = renderSession(t, s, "Hold released. Session ended.", "Historical snapshot.",
				fmt.Sprintf("Heat pauses</strong> &nbsp; %d", s.telemetry.HeatPauses),
				fmt.Sprintf("Completed checks after cooling</strong> &nbsp; %d", s.telemetry.HeatRechecks))
			if strings.Contains(page, "still reserved") || strings.Contains(page, "<h1>Heat pause") {
				t.Fatal("historical pause mistaken for current reservation")
			}
		})
	}
}

func reportDiscovery(indices ...int) []*block {
	ds := make([]*block, minBlocks)
	for i := range ds {
		ds[i] = &block{round: 1, index: i, checks: Passes}
	}
	for _, i := range indices {
		d := ds[i]
		d.hits, d.errors, d.mask, d.bins = 18, 40, 1, 1
	}
	return ds
}

func TestReportFailedSelectionAndOtherStops(t *testing.T) {
	ds := reportDiscovery(200, 203, 206, 328)
	_, err := derivePlan(ds)
	if err == nil {
		t.Fatal("129-buffer span should exceed the hold limit")
	}
	s := &test{dir: t.TempDir(), history: [][]*block{ds}, selectionFailed: true}
	renderSession(t, s, err.Error()+" No active hold.", "Could not select a hold", "Stopped · no valid hold",
		"Verification could not start", "Discovery summary", "68 sweeps · 18.00 GiB",
		"First 200", "Last 328", "129 buffers (2064 MiB)", "fixed limit of 128 buffers (2048 MiB)",
		"200, 203, 206, 328", "No complete set of buffers was selected", "No completed fresh scan")
	s.selectionFailed = false
	for status, headline := range map[string]string{
		"User requested stop":         "Session ended",
		thermalTrip{core: 81}.Error(): "Temperature limit reached",
	} {
		page := renderSession(t, s, status, headline, "Discovery summary", "200, 203, 206, 328")
		if strings.Contains(page, "Could not select") || strings.Contains(page, "fixed limit") {
			t.Fatal("wrong reason for stopping", status)
		}
	}
	s.selectionFailed = true
	s.history[0] = reportDiscovery(200, 203, 206, 320)
	renderSession(t, s, "Could not fit both margins.", "121 buffers (1936 MiB)", "4 spare buffers at each end", "at most 120 buffers")
}

func TestReportCompletedDiscoveryOnly(t *testing.T) {
	ds := reportDiscovery(0)
	s := &test{dir: t.TempDir(), history: [][]*block{ds}, selectionFailed: true}
	renderSession(t, s, "No reproducible main cluster", "Could not select a hold", "First 0", "Last 0", "1 buffer (16 MiB)")
	s.selectionFailed = false
	s.history[0] = reportDiscovery()
	renderSession(t, s, "No baseline errors reproduced", "Discovery summary", "No errors appeared in the 1152 tested buffers")
	s.history[0] = ds
	ds[0].checks--
	page := renderSession(t, s, "User requested stop", "Session ended")
	if strings.Contains(page, "Discovery summary") {
		t.Fatal("interrupted discovery shown as complete")
	}
}

func TestReportActiveAdviceRequiresTeal(t *testing.T) {
	ds := reportDiscovery(200, 203, 206)
	p, err := derivePlan(ds)
	if err != nil {
		t.Fatal(err)
	}
	s := &test{dir: t.TempDir(), live: true, selection: p, history: [][]*block{ds},
		held: ds[p.first : p.last+1], decision: decision{mode: diagnostic}, verifications: 1}
	for _, d := range s.held {
		d.kept = true
	}
	const advice = "If the tray still shows an active teal hold, you can try gaming cautiously."
	page := renderSession(t, s, diagnostic+". Independent testing required.", advice, "What do the tray colours mean?",
		"Amber · Warning", "Stop games and GPU tests", "Selected range <strong>172 to 299")
	for _, stale := range []string{"Adjusted range", "Repeated margin errors", "Independent testing required."} {
		if strings.Contains(page, stale) {
			t.Errorf("unexpected guidance %q", stale)
		}
	}
	s.decision.mode = active
	renderSession(t, s, active, advice)
	s.telemetry.Unexpected = 1
	page = renderSession(t, s, active, `class="mast warn"`, "Stop GPU work")
	if strings.Contains(page, advice) {
		t.Fatal("gaming advice after unexpected errors")
	}
	s.live = false
	page = renderSession(t, s, "Hold released.", "Session ended")
	if strings.Contains(page, advice) {
		t.Fatal("gaming advice in historical snapshot")
	}
}

func TestReportAdjustedHoldAndMarginEvidence(t *testing.T) {
	ds := reportDiscovery(200, 203, 206, 254, 310, 311)
	ds[311].hits, ds[311].bins = 1, 0x6
	p, err := derivePlan(ds)
	if err != nil || p.first == p.anchor-before {
		t.Fatalf("expected adjusted range, got %v, %v", p, err)
	}
	s := &test{dir: t.TempDir(), live: true, selection: p, history: [][]*block{ds}, held: ds[p.first : p.last+1]}
	seen := make([]uint32, HeldBlocks)
	for i, d := range s.held {
		d.kept = true
		seen[i] = d.bins
	}
	s.rememberHeld(seen)
	s.heavy = assess(p, s.held, seen)
	seen[310-p.first] = 0
	seen[311-p.first] = 0x4
	s.light = assess(p, s.held, seen)
	s.decision, s.verifications = classify(s.heavy, s.light), 1
	renderSession(t, s, "Check the tray", `class="mast warn"`, "Degraded · stop GPU work",
		"Original range <strong>172 to 299", fmt.Sprintf("Adjusted range <strong>%d to %d", p.first, p.last),
		"Shifted hold", "6 of 1152 buffers affected", "First 200", "Last 311", "112 buffers (1792 MiB)",
		"200, 203, 206, 254, 310, 311", "allocation order", "Repeated margin errors",
		"Loaded <strong>3 / 3", "Held alone <strong>1 / 3", "session stays unverified")
	seen[311-p.first] = 0
	s.heavy = assess(p, s.held, seen)
	s.light = s.heavy
	s.verifications++
	renderSession(t, s, "Check the tray", `class="mast warn"`, "Loaded <strong>0 / 3", "Held alone <strong>0 / 3")
}

func TestReportMemoryLimitAndInvalidSensor(t *testing.T) {
	start := time.Date(2030, 6, 1, 10, 0, 0, 0, time.UTC)
	s := &test{dir: t.TempDir(), start: start, live: true, decision: decision{mode: active}, telemetry: Stats{CoreC: 60, MemoryC: 92}}
	s.timeline.reading(start, 60, 92)
	s.timeline.fresh("sampled", 256)
	s.timeline.fresh("recheck-skipped", 0)
	page := renderSession(t, s, "Test", "Near temperature limit", "1 of 2 tested fresh memory. 0 skipped while busy.")
	if strings.Contains(page, "Active · experimental hold") || strings.Contains(page, "No fresh memory was tested") {
		t.Fatal("stale active or busy status")
	}
	s.live, s.caution, s.telemetry.MemoryC = false, true, 96
	s.timeline.reading(start.Add(time.Minute), 61, 96)
	renderSession(t, s, thermalTrip{core: 61, memory: 96}.Error()+" No active hold.",
		"Temperature limit reached", "VRAM reached 96 C (96 C limit)", "Memory 96 °C", "Core 61 °C", "Stopped at 01 Jun 2030, 10:01:00 Z")
	s.telemetry.MemoryC = 255
	page = renderSession(t, s, "Temperature reading invalid. No active hold.", "Validation failed", "Unavailable")
	if strings.Contains(page, "Temperature limit reached") {
		t.Fatal("invalid sensor mistaken for thermal stop")
	}
}

func renderDiagnostic(t *testing.T, s *test, status string, expected ...string) string {
	t.Helper()
	page := renderSession(t, s, status, expected...)
	// Only a completed scan with errors can offer the separate opt-in
	// action. The diagnostic itself must never describe an active hold.
	verdict := page
	if strings.Contains(page, "Scan only · Complete") && strings.Contains(page, "VRAM errors detected") {
		verdict = strings.Replace(page, "Controls → Learn &amp; hold", "", 1)
	}
	for _, forbidden := range []string{"RTX 3090 Ti", "hold", "try gaming", "Verification pairs",
		"Fresh memory", "Selected allocations", "Selected without errors", "Periodic probes",
		"held probe", "experimental hold", `class="mast good"`, "monitor.csv", "pairs.csv"} {
		if strings.Contains(verdict, forbidden) {
			t.Errorf("diagnostic report includes %q", forbidden)
		}
	}
	return page
}

func TestReportScanOnlyComplete(t *testing.T) {
	ds := reportDiscovery()[:384]
	s := &test{dir: t.TempDir(), start: time.Now(), diagnosticComplete: true, history: [][]*block{ds},
		telemetry: Stats{ScanOnly: true, Model: "RTX 4070 Ti SUPER", TotalMiB: 16384}}
	s.timeline.reading(s.start, 44, 0)
	s.timeline.reading(s.start.Add(time.Second), 59, 67)
	log := "2030-01-01T10:00:00Z,44,Round 1 GPU 1,1024,N/A\n" +
		"2030-01-01T10:00:01Z,59,Round 1 GPU 2,1024,67\n" +
		"2030-01-01T10:00:02Z,<script>,Round 1 GPU 3,1024,68\n"
	must(os.WriteFile(filepath.Join(s.dir, "samples.csv"), []byte(log), 0644))
	renderDiagnostic(t, s, "Hold released. Session ended.", "3.10 beta", "RTX 4070 Ti SUPER", "Scan only · Complete",
		"No errors observed", "Intermittent errors can still occur", "6144 MiB", "37.5% of the GPU’s reported 16384 MiB", "384 finished all 68 sweeps", "68 / 68",
		"Temperature history", "Recent readings", "59 °C", "67 °C", "80 °C", "96 °C", "10:00:01", "Unavailable",
		`viewBox="0 0 128 3"`, "cannot test every physical location")
}

func TestReportScanOnlyFaults(t *testing.T) {
	ds := reportDiscovery(0, 47, 48, 511)[:512]
	s := &test{dir: t.TempDir(), diagnosticComplete: true, diagnosticFailures: 4, history: [][]*block{ds},
		telemetry: Stats{ScanOnly: true, Model: "RTX 3080"}}
	page := renderDiagnostic(t, s, "Complete", "RTX 3080", "Scan only · Complete", "VRAM errors detected",
		"8192 MiB", "0, 47, 48, 511", "Affected buffers</dt><dd>4", "Incorrect words</dt><dd>160",
		"Stop games and GPU tests", "cannot identify a physical chip", "This test released all its memory.", "Controls → Learn &amp; hold", "a separate experimental scan")
	if strings.Contains(page, "No errors observed") {
		t.Fatal("faulty diagnostic reported a clean scan")
	}
	// Even if the final count hasn't been set, partial data must show all
	// observed errors and distinguish allocation size from checked coverage.
	s.diagnosticComplete, s.diagnosticFailures = false, 0
	ds[511].checks = 20
	ds[510].checks = 0
	renderDiagnostic(t, s, "User requested stop. No active hold.", "Stopped early", "VRAM errors detected",
		"User requested stop.", "8176 MiB", "0 / 68", "510 finished all 68 sweeps", "0, 47, 48, 511")
}

func TestReportScanOnlyInterrupted(t *testing.T) {
	s := &test{dir: t.TempDir(), telemetry: Stats{ScanOnly: true, Model: "RTX 4060"}}
	s.timeline.reading(time.Now(), 81, 0)
	renderDiagnostic(t, s, thermalTrip{core: 81}.Error()+" No active hold.", "Stopped early", "Temperature limit reached",
		"No buffer checks finished", "81 °C", "let the card cool")
	s.history = [][]*block{reportDiscovery()[:256]}
	for _, d := range s.history[0] {
		d.checks = 3
	}
	s.diagnosticComplete = true // incomplete records must override a stale completion flag
	page := renderDiagnostic(t, s, "Stop <script>", "Scan incomplete", "3 / 68", "4096 MiB", "&lt;script&gt;")
	if strings.Contains(page, "No errors observed") {
		t.Fatal("interrupted diagnostic reported a clean scan")
	}
	page = renderDiagnostic(t, s, `File write failed at C:\TestData\TestSubject\monitor.csv`, "Scan incomplete")
	if strings.Contains(page, "TestSubject") {
		t.Fatal("private path exposed in scan result")
	}
}
