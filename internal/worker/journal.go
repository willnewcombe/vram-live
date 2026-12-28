package worker

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const journalFile = "Game-journal.html"
const journalVersion = "v3.12.0"

// The journal is always the same offline page. No session data, personal
// entries or storage snapshots go into the generated document or the ZIP.
//
//go:embed journal.html
var journalTemplate string

//go:embed journal.js
var journalJS string

var journalPage = func() []byte {
	// HTML normalises line endings before the browser checks the script hash.
	script := strings.ReplaceAll(journalJS, "\r\n", "\n")
	sum := sha256.Sum256([]byte(script))
	return []byte(strings.NewReplacer("SCRIPT_DIGEST", base64.StdEncoding.EncodeToString(sum[:]),
		"JOURNAL_SCRIPT", script).Replace(journalTemplate))
}()

// OpenJournalPath prepares a stable file for a single browser profile across
// sessions. Only the tray explicitly opens it. A report link supplies a short
// snapshot in its fragment. Opening it directly starts without that snapshot.
func OpenJournalPath() (string, error) {
	dir := ResultsBase()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, journalFile)
	if fi, err := os.Lstat(path); err == nil {
		if !fi.Mode().IsRegular() {
			return "", fmt.Errorf("unexpected journal file type")
		}
		if fi.Size() == int64(len(journalPage)) {
			if f := historyFile(path); f != nil {
				previous, e := io.ReadAll(io.LimitReader(f, int64(len(journalPage)+1)))
				f.Close()
				if e == nil && bytes.Equal(previous, journalPage) {
					return path, nil
				}
			}
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	// Use a unique temporary name because both worker and tray can prepare
	// this file. Never truncate an existing link or a live browser document.
	f, err := os.CreateTemp(dir, ".journal-*.partial")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(journalPage)
	closeErr := f.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return "", err
	}
	return path, nil
}

// Pass only a closed set of result categories. Do not pass report text,
// timestamps, paths, allocations or any identifier through to the journal.
// These are historical observations. A journal can never assert a live hold.
func (s *test) journalResult(status string, rounds []roundSummary) string {
	a := s.telemetry
	switch {
	case strings.HasPrefix(status, "GPU core reached "), strings.HasPrefix(status, "VRAM reached "):
		return "thermal"
	case a.HeatPaused:
		return "cooling"
	case freshFailed(nil, rounds) || (s.caution && freshFailed(recentFresh(s.dir), nil)):
		return "fresh"
	case len(rounds) == 0 || rounds[0].number != 1 || rounds[0].complete == 0 || rounds[0].complete != len(rounds[0].blocks):
		return "incomplete"
	case a.ScanOnly && !s.diagnosticComplete:
		return "incomplete"
	case a.ScanOnly && (rounds[0].bad != 0 || rounds[0].words != 0 || s.diagnosticFailures > 0):
		return "errors"
	case rounds[0].bad == 0 && rounds[0].words == 0:
		if !s.caution && !s.unverified {
			return "clear"
		}
		return "warning"
	case s.selectionFailed:
		return "rejected"
	case s.caution || s.unverified || a.Unexpected != 0 || a.Pending || a.Shifted || strings.HasSuffix(status, " No active hold."):
		return "warning"
	case s.verifications > 0:
		return "compared"
	}
	return "unverified"
}

func (s *test) writeJournalLink(h *bytes.Buffer, status string, rounds []roundSummary) {
	if !ValidSessionName(filepath.Base(s.dir)) || filepath.Dir(s.dir) != ResultsBase() {
		return
	}
	a := s.telemetry
	if architecture(a.Model) == 0 || a.TotalMiB < 7680 || a.TotalMiB > 24576 ||
		a.Model == holdModel && a.TotalMiB < 22912 || a.ScanOnly && a.Learning {
		return
	}
	mode := "original"
	if a.Learning || s.finishedWithoutHold {
		mode = "learned"
	} else if a.ScanOnly {
		mode = "scan"
	} else if a.Model != holdModel {
		return
	}
	if _, err := OpenJournalPath(); err != nil {
		// An optional diary must never invalidate a report or a live hold.
		h.WriteString(`<p class="meta">Game journal unavailable. The scan is unaffected.</p>`)
		return
	}
	capacity := (a.TotalMiB + 1023) / 1024
	if a.Model == holdModel {
		capacity = 24
	}
	printTo(h, `<p class="meta"><a style="color:var(--teal)" href="../%s#%s/%d/%s/%s/%s" target="_blank" rel="noopener noreferrer">Game journal &amp; compatibility</a> · Log play time privately or preview a summary to share. Open this link from the local results folder.</p>`,
		journalFile, url.PathEscape(a.Model), capacity, mode, s.journalResult(status, rounds), journalVersion)
}
