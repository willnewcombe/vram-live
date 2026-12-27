//go:build simulation

package worker

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLocalDiscoveryComparison(t *testing.T) {
	root := t.TempDir()
	session := func(tag string, indices ...int) *test {
		t.Helper()
		dir := filepath.Join(root, "20240101-1"+tag+"0000.000")
		must(os.Mkdir(dir, 0700))
		return &test{start: time.Now(), dir: dir, history: [][]*block{reportDiscovery(indices...)}, telemetry: Stats{Model: holdModel, TotalMiB: 24576}}
	}
	older := session("0", 103, 106, 109, 220, 500)
	extraFailure(older.history[0], 220, 3, 4)
	extraFailure(older.history[0], 500, 2, 1)
	_, e := derivePlan(older.history[0])
	if e == nil || !strings.Contains(e.Error(), "2 buffers outside") {
		t.Fatal(e)
	}
	older.selectionFailed = true
	renderSession(t, older, e.Error(), "2 buffers outside the normal range", "<td>+117</td>", "<td>+397</td>", "3 / 68", "2 / 68", "Isolated, insufficient repeats")
	changed := session("1", 193, 196, 199)
	for _, d := range changed.history[0] {
		d.bins <<= 3
	}
	changed.history = append(changed.history, []*block{{round: 9, index: 0, checks: Passes}})
	renderSession(t, changed, "Stopped", "<td>3</td><td>2</td><td>0</td>", "2 buffers outside normal range")
	broken := session("2", 120, 123, 126)
	broken.history[0][0].checks--
	renderSession(t, broken, "Incomplete")
	other := session("3", 120, 123, 126)
	other.telemetry.Model, other.telemetry.ScanOnly = "RTX 4090", true
	renderSession(t, other, "Stopped")
	learned := session("4", 120, 123, 126)
	learned.telemetry.Learning = true
	renderSession(t, learned, "Stopped")
	current := session("5", 433, 436, 439)
	renderSession(t, current, "Stopped", "Same pattern", "Different pattern")
	rows := current.timeline.comparisons.rows
	if len(rows) != 2 || rows[0].total != 3 || rows[0].shared != 3 || rows[1].total != 5 || rows[1].outside != 2 {
		t.Fatal(rows)
	}
	if current.selection != (plan{}) || current.live || len(current.held) != 0 || current.telemetry.HeldMiB != 0 {
		t.Fatal("history changed the active session")
	}
	must(os.WriteFile(filepath.Join(older.dir, "blocks.csv"), []byte(blockColumns+"\n1,0,68"), 0600))
	if _, ok := readPattern(older.dir, current.telemetry, minBlocks); ok {
		t.Fatal("accepted truncated history")
	}
	if _, ok := readPattern(changed.dir, current.telemetry, minBlocks-1); ok {
		t.Fatal("different coverage")
	}
	if _, ok := readPattern(changed.dir, learned.telemetry, minBlocks); ok {
		t.Fatal("mixed modes")
	}
}

func TestTemperatureBandsAndFollowup(t *testing.T) {
	a := Stats{Model: holdModel, TotalMiB: 24576, HeldMiB: 2048, Pairs: 1, LastFreshMiB: 256, LastFreshUnix: 100, LastProbeUnix: 200, FreshDeferred: true}
	for _, temp := range []int{0, 64, 65, 69, 70, 74, 75, 79, 85} {
		extra := 0
		if temp >= 70 {
			extra = 3
		}
		a.recordQuickCheck(temp, extra)
	}
	if a.QuickBands != ([4]TemperatureBand{{1, 0}, {2, 0}, {2, 2}, {2, 2}}) {
		t.Fatal(a.QuickBands)
	}
	data, _ := json.Marshal(a)
	got, ok := ReadStats(string(data))
	if !ok || got != a {
		t.Fatal("lost band counts")
	}
	if _, ok := ReadStats(`{"QuickBands":[{},{}]}`); ok {
		t.Fatal("truncated chart")
	}
	a.QuickBands[1].Extra = 3
	data, _ = json.Marshal(a)
	if _, ok := ReadStats(string(data)); ok {
		t.Fatal("impossible number of extra faults")
	}
	s := &test{dir: t.TempDir(), telemetry: got, live: true, verifications: 1}
	renderSession(t, s, "Testing", "Extra faults by core temperature", "2 / 2", "7 checks", "256 MiB", "Last completed check inside", "Last successful fresh follow-up", "waiting for idle conditions")
	s.live = false
	if strings.Contains(renderSession(t, s, "Released"), "A fresh sample is waiting") {
		t.Fatal("stale queue")
	}
}
