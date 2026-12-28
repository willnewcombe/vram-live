//go:build simulation

package worker

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/willnewcombe/vram-live/internal/updater"
)

func TestJournalStandaloneAndContentPolicy(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	if journalVersion != updater.CurrentTag {
		t.Errorf("journal version %s needs to match release %s", journalVersion, updater.CurrentTag)
	}
	path, err := OpenJournalPath()
	if err != nil || path != filepath.Join(ResultsBase(), "Game-journal.html") {
		t.Fatalf("unexpected journal path %q, %v", path, err)
	}
	page, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(page, journalPage) {
		t.Fatalf("unexpected journal document, %v", err)
	}
	html := string(page)
	_, body, _ := strings.Cut(html, "<script>")
	js, _, ok := strings.Cut(body, "</script>")
	hash := sha256.Sum256([]byte(js))
	if !ok || js == "" || !strings.Contains(html, "script-src 'sha256-"+base64.StdEncoding.EncodeToString(hash[:])+"'") ||
		!strings.Contains(html, "connect-src 'none'") || !strings.Contains(html, "form-action 'none'") ||
		!strings.Contains(html, "default-src 'none'") || strings.Count(html, "<script") != 1 {
		t.Fatal("the offline page must only execute the bundled script")
	}
	const issue = "https://github.com/willnewcombe/vram-live/issues/new?template=card_report.md"
	if strings.Count(html, "https://") != 1 || !strings.Contains(html, `href="`+issue+`"`) {
		t.Fatal("expected only a direct, user-initiated issue link")
	}
	for _, forbidden := range []string{"SCRIPT_DIGEST", "JOURNAL_SCRIPT", "http://", "fetch(", "sendBeacon", "XMLHttpRequest", "innerHTML", ResultsBase()} {
		if strings.Contains(html, forbidden) {
			t.Errorf("unexpected journal content %q", forbidden)
		}
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = OpenJournalPath(); err != nil {
		t.Fatal(err)
	}
	if after, err := os.Stat(path); err != nil || !os.SameFile(before, after) {
		t.Fatal("rewrote the offline page unnecessarily")
	}
	page[0] = '!'
	must(os.WriteFile(path, page, 0600))
	if _, err = OpenJournalPath(); err != nil {
		t.Fatal(err)
	}
	if repaired, err := os.ReadFile(path); err != nil || !bytes.Equal(repaired, journalPage) {
		t.Fatal("stale journal content survived")
	}
}

func TestJournalLinksAndPrivacy(t *testing.T) {
	t.Setenv("LOCALAPPDATA", t.TempDir())
	const session = "20301102-031500.123"
	s := &test{dir: filepath.Join(ResultsBase(), session), start: time.Now(),
		telemetry: Stats{Model: "RTX 4070 SUPER", TotalMiB: 12280, Learning: true, Session: session}}
	must(os.MkdirAll(s.dir, 0700))
	renderSession(t, s, "Stopped", "../Game-journal.html#RTX%204070%20SUPER/12/learned/incomplete/"+journalVersion)
	for _, name := range sessionFiles {
		if name != "Report.html" && name != "blocks.csv" {
			must(os.WriteFile(filepath.Join(s.dir, name), nil, 0600))
		}
	}
	must(s.exportZIP())
	z, err := zip.OpenReader(s.dir + ".zip")
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, file := range z.File {
		if file.Name != "Report.html" && !strings.HasSuffix(file.Name, ".csv") {
			t.Errorf("unexpected file in session archive %q", file.Name)
		}
	}

	link := func() string {
		var h bytes.Buffer
		s.writeJournalLink(&h, "private-label <script> 0xBAD", nil)
		out := h.String()
		for _, secret := range []string{session, "private-label", "0xBAD", "<script>", ResultsBase()} {
			if strings.Contains(out, secret) {
				t.Errorf("journal link exposed %q", secret)
			}
		}
		return out
	}
	s.telemetry = Stats{Model: holdModel, TotalMiB: 22912}
	if got := link(); !strings.Contains(got, "#RTX%203090%20Ti/24/original/incomplete/") {
		t.Fatal(got)
	}
	s.telemetry = Stats{Model: "RTX 3050", TotalMiB: 7680, ScanOnly: true}
	if got := link(); !strings.Contains(got, "#RTX%203050/8/scan/incomplete/") {
		t.Fatal(got)
	}
	s.finishedWithoutHold = true
	if got := link(); !strings.Contains(got, "/8/learned/incomplete/") {
		t.Fatal("clean learned session lost its initial mode")
	}
	s.finishedWithoutHold = false
	must(os.Remove(filepath.Join(ResultsBase(), journalFile)))
	must(os.Mkdir(filepath.Join(ResultsBase(), journalFile), 0700))
	renderSession(t, s, "Stopped", "Game journal unavailable", "Scan incomplete")
	s.dir = filepath.Join(t.TempDir(), session)
	if link() != "" {
		t.Fatal("wrote a journal link outside Results")
	}
	s.dir = filepath.Join(ResultsBase(), "not-a-session")
	if link() != "" {
		t.Fatal("wrote a journal link outside a session")
	}
	s.dir = filepath.Join(ResultsBase(), session)
	for _, a := range []Stats{
		{Model: "RTX 3050/private-label", TotalMiB: 8192, Learning: true},
		{Model: holdModel, TotalMiB: 16384},
		{Model: "RTX 4070", TotalMiB: 12288},
		{Model: "RTX 4090", TotalMiB: 24576, Learning: true, ScanOnly: true},
	} {
		s.telemetry = a
		if link() != "" {
			t.Errorf("unsafe snapshot for %+v", a)
		}
	}
}

func TestJournalResultIsHistorical(t *testing.T) {
	bad := roundSummary{number: 1, blocks: []*block{{}}, complete: 1, bad: 1, words: 9}
	clear := roundSummary{number: 1, blocks: []*block{{}}, complete: 1}
	got := func(s *test, status string, want string, rounds ...roundSummary) {
		t.Helper()
		if result := s.journalResult(status, rounds); result != want {
			t.Errorf("got %q, want %q", result, want)
		}
	}
	s := &test{telemetry: Stats{ScanOnly: true}}
	got(s, "", "incomplete")
	got(s, "Stopped", "incomplete", clear)
	s.diagnosticComplete = true
	got(s, "", "clear", clear)
	got(s, "", "errors", bad)
	s = &test{telemetry: Stats{Learning: true}, dir: t.TempDir()}
	got(s, "", "unverified", bad)
	s.selectionFailed = true
	got(s, "", "rejected", bad)
	s.selectionFailed, s.verifications = false, 1
	got(s, "Hold released. Session ended.", "compared", bad)
	got(s, "Stopped. No active hold.", "warning", bad)
	got(s, "", "fresh", bad, roundSummary{number: 2, words: 1})
	s.telemetry.HeatPaused = true
	got(s, "", "cooling", bad)
	got(s, "VRAM reached 100", "thermal", bad)
	s.telemetry.HeatPaused, s.caution = false, true
	must(os.WriteFile(filepath.Join(s.dir, "fresh.csv"), []byte("2030-11-02T03:15:00Z,recheck-mismatch,256,4\n"), 0600))
	got(s, "", "fresh", bad)
}

func TestJournalScript(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js unavailable for the offline journal tests")
	}
	if out, err := exec.Command(node, "journal_test.js").CombinedOutput(); err != nil {
		t.Fatalf("journal tests: %v\n%s", err, out)
	}
}
