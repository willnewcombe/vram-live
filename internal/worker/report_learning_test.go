//go:build simulation

package worker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func learningReportFixture(t *testing.T) *test {
	t.Helper()
	// Two disconnected groups on an 8 GB desktop GPU. No legacy spacing.
	ds := make([]*block, 320)
	for i := range ds {
		d := &block{ptr: uintptr(i + 1), round: 1, index: i, checks: Passes}
		o := observation{}
		if i == 31 || i == 246 {
			o = observation{count: 1, mask: 2, bins: 8, first: 3 * mib / 4}
			d.hits, d.mask, d.bins, d.errors, d.gpuHits = nativePasses, o.mask, o.bins, nativePasses, ^uint64(0)
		}
		for pass := 0; pass < nativePasses; pass++ {
			d.trace.add(pass, o)
		}
		ds[i] = d
	}
	p, err := learnPlan(ds, "RTX 4060")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "20300621-140315.123")
	must(os.Mkdir(dir, 0700))
	s := &test{dir: dir, start: time.Now(), live: true, stage: "Hold", learned: p, verifications: 1,
		owners: make(map[uintptr]bool), decision: decision{mode: learnedActive},
		telemetry: Stats{Model: "RTX 4060", TotalMiB: 8192, Learning: true, CoreC: 57, FreeMiB: 6144,
			TestedMiB: len(ds) * 16, Faulty: p.faulty, Clusters: p.clusters, Primary: p.regions, Total: p.regions,
			Round: 2, Sweep: Passes, LastProbe: "14:08:35"}}
	for _, i := range p.indices {
		d := ds[i]
		d.kept = true
		s.owners[d.ptr] = true
		s.held = append(s.held, d)
		if d.hits > 0 {
			s.telemetry.Tiles += "m"
		} else {
			s.telemetry.Tiles += "."
		}
	}
	fresh := make([]*block, len(ds)-len(s.held))
	for i := range fresh {
		fresh[i] = &block{round: 2, index: i, checks: Passes}
	}
	s.history = [][]*block{ds, fresh}
	s.timeline.reading(s.start, 57, 0)
	return s
}

func TestReportLearnedHold(t *testing.T) {
	s := learningReportFixture(t)
	must(os.WriteFile(filepath.Join(s.dir, "monitor.csv"), []byte("2030-06-21T14:08:35Z,Learned <script>,2,2,2,2,0,57,0,0,N/A,0,128,64,2.000\n"), 0600))
	page := renderSession(t, s, learnedActive, "3.12", "RTX 4060", "Learn &amp; hold", `class="mast good"`,
		"Learned hold active at this check", "Only try gaming cautiously", "5120 MiB", "512 MiB", "2 groups", "288 MiB covers suspect buffers", "remaining 224 MiB",
		"2 affected 1 MiB regions", "32 × 16 MiB", "<td>246</td><td>3</td><td>32</td><td>32</td>",
		"Learned &lt;script&gt;", "2 / 2", "No errors in the completed fresh scan", "57 °C", "288 of 288 buffers fully checked")
	for _, stale := range []string{"RTX 3090 Ti", "Main window", "Selected range", "Secondary window", "2 GiB", "Partial match", "secondary pattern", "60-minute"} {
		if strings.Contains(page, stale) {
			t.Errorf("legacy wording %q in learning report", stale)
		}
	}
	if strings.Count(page, `title="Buffer `) != 32 {
		t.Error("wrong number of selected tiles")
	}
	csv, err := os.ReadFile(filepath.Join(s.dir, "blocks.csv"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(csv), ",true,learned\n") != 2 || strings.Count(string(csv), ",true,reserve\n") != 30 {
		t.Error("CSV lost selection roles")
	}
}

func TestReportLearnedHoldFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name, status, want string
		change             func(*test)
	}{
		{"stopped", "Hold released. Session ended.", "Historical snapshot.", func(s *test) { s.live = false; clear(s.owners) }},
		{"changed", "Pattern changed.", "The pattern could not be verified", func(s *test) { s.live = false; clear(s.owners); s.caution = true }},
		{"coverage", "Missing data.", "No valid learned hold", func(s *test) { s.history[1] = s.history[1][:287] }},
		{"short", "Stopped", "No valid learned hold", func(s *test) { s.history[1][1].checks-- }},
		{"ownership", "Stopped", "No valid learned hold", func(s *test) { delete(s.owners, 32) }},
		{"approval", "Stopped", "No valid learned hold", func(s *test) { s.verifications = 0 }},
		{"moved", "Stopped", "No valid learned hold", func(s *test) { s.learned.indices[2]++ }},
		{"legacy", "Stopped", "No valid learned hold", func(s *test) { s.decision.mode = active }},
		{"heat", "Warning", "Near temperature limit", func(s *test) { s.telemetry.CoreC = CoreWarningC }},
		{"fresh", "Mismatch", "Fresh memory returned errors", func(s *test) { s.history[1][2].hits = 1 }},
		{"idle", "Mismatch", "Fresh memory returned errors", func(s *test) {
			must(os.WriteFile(filepath.Join(s.dir, "fresh.csv"), []byte("2030-06-21T14:08:35Z,mismatch,256,8,57,N/A,16.00\n"), 0600))
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := learningReportFixture(t)
			tc.change(s)
			page := renderSession(t, s, tc.status, tc.want)
			for _, stale := range []string{`class="mast good"`, "try gaming", learnedActive} {
				if strings.Contains(page, stale) {
					t.Errorf("unexpected active guidance %q", stale)
				}
			}
		})
	}
}

func TestReportLearningProgressAndRejection(t *testing.T) {
	s := learningReportFixture(t)
	s.live = false
	s.verifications = 0
	s.decision = decision{}
	s.history = s.history[:1]
	renderSession(t, s, "Checking.", "Checking the learned pattern", "Keep games and other GPU tests closed", "No completed fresh scan.")
	clear(s.owners)
	s.held = nil
	s.selectionFailed = true
	s.learned = learnedPlan{}
	for _, d := range s.history[0] {
		d.kept = false
	}
	page := renderSession(t, s, `File at C:\TestData\TestSubject\status.csv`, "No reliable pattern to reserve", "No buffers selected", "Historical snapshot.")
	if strings.Contains(page, "TestSubject") {
		t.Error("private path in report")
	}
	renderSession(t, s, "Error <script>", "Error &lt;script&gt;")
	s.history = nil
	renderSession(t, s, thermalTrip{core: 81}.Error(), "Temperature limit reached", "let the card cool")
}

func TestReportLearningNoPattern(t *testing.T) {
	ds := reportDiscovery()[:320]
	s := &test{dir: t.TempDir(), telemetry: Stats{Model: "RTX 4060", Learning: true}, selectionFailed: true, history: [][]*block{ds}}
	page := renderSession(t, s, "No repeatable errors found. Nothing to hold.", "No errors to learn from", "No memory was reserved.", "Historical snapshot.")
	if strings.Contains(page, "Discovery errors by region") {
		t.Error("invented regions on a clean sample")
	}
	// Keep a widespread fault report bounded. A CPU-only mismatch at the
	// start is retained in the table even with zero failing GPU sweeps.
	for _, d := range ds {
		d.hits, d.bins, d.mask, d.errors = 1, 0xffff, 1, 16
	}
	page = renderSession(t, s, "Too many regions.", "No reliable pattern to reserve", "Discovery errors by region", "<td>0</td><td>0</td><td>0</td><td>0</td>")
	if strings.Contains(page, "<td>8</td><td>0</td><td>0</td><td>0</td>") {
		t.Error("unbounded discovery table")
	}
}
