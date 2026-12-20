//go:build simulation

package main

import (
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
		telemetry: liveStats{CoreC: 70, Pending: true}}
	for i := 0; i < heldBlocks; i++ {
		s.held = append(s.held, &block{round: 1, index: 12 + i, checks: passes, kept: true})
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
	if strings.Count(page, `title="Buffer `) != heldBlocks || strings.Contains(page, ">0 °C</dd>") {
		t.Fatal("incorrect selection map or sensor value")
	}
	s.live, s.caution = false, true
	must(os.WriteFile(fresh, []byte(stamp+"recheck-mismatch,1024,57,70,N/A,16.00\n"), 0644))
	renderSession(t, s, "Failure <script>bad</script>", "Fresh memory returned errors", "Failed · no valid hold", "1024 MiB", "<td>57</td>", "&lt;script&gt;")
}

func TestReportMissingLogsAndFreshScan(t *testing.T) {
	s := &test{dir: t.TempDir(), start: time.Now()}
	renderSession(t, s, "Stopped", "No active hold", "No held probe readings", "No completed fresh scan")
	s.history = [][]*block{{{round: 1, checks: passes}}, {{round: 2, checks: 2, hits: 1, errors: 9}}}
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
