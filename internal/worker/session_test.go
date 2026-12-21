//go:build simulation

package worker

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func expectStop(t *testing.T, match string, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil || !strings.Contains(fmt.Sprint(r), match) {
			t.Fatalf("wanted %q, got %v", match, r)
		}
	}()
	f()
}
func TestLiveTiming(t *testing.T) {
	at := func(clock string) time.Time {
		v, e := time.Parse(time.RFC3339, "2000-01-01T"+clock+"Z")
		must(e)
		return v
	}
	s := &test{live: true, holdStart: at("16:22:16"), last: at("16:22:16")}
	s.timing(at("16:22:18"))
	s.last = at("16:37:14")
	s.timing(at("16:37:15"))
	s.timing(at("16:37:16"))
	s.last = at("16:41:06")
	expectStop(t, "Monitoring interrupted", func() { s.timing(at("16:46:17")) })
	if !s.caution {
		t.Fatal("missed loss of continuity")
	}
	if !Interrupted(at("16:30:12"), at("16:29:12")) {
		t.Fatal("missed reversed clock")
	}
	if Interrupted(time.Time{}, at("16:25:00")) {
		t.Fatal("first call treated as gap")
	}
}

func TestScanProgressElapsed(t *testing.T) {
	now := time.Unix(7890, 0)
	s := &test{}
	if s.snapshot(now).ElapsedSeconds != 0 {
		t.Fatal("idle time counted")
	}
	s.start = now.Add(-125*time.Second - 5*time.Millisecond)
	if s.snapshot(now).ElapsedSeconds != 125 {
		t.Fatal("elapsed timing incorrect")
	}
	s.live = true
	if s.snapshot(now).ElapsedSeconds != 0 {
		t.Fatal("hold counted toward scan time")
	}
	s.holdStart = now
	s.extraStart = now.Add(time.Hour)
	a := s.snapshot(s.extraStart.Add(50 * time.Second))
	if a.ElapsedSeconds != 125 || a.ExtendedSeconds != 50 {
		t.Fatal("scan and optional check clocks overlapped", a)
	}
	s.extraStart = time.Time{}
	if a := s.snapshot(now.Add(24 * time.Hour)); a.ElapsedSeconds != 125 || a.ExtendedSeconds != 0 {
		t.Fatal("lost original duration after optional check", a)
	}
	s.live = false
	s.start = now
	if s.snapshot(now).ElapsedSeconds != 0 {
		t.Fatal("new scan carried previous timing")
	}
}

func TestSweepTiming(t *testing.T) {
	s := &test{}
	for r := 1; r <= 2; r++ {
		for pass := 0; pass < Passes; pass++ {
			s.telemetry.PartPermille = 867
			s.finishSweep(r, pass, time.Duration(10*r+pass)*time.Millisecond)
			if s.telemetry.PartPermille != 0 {
				t.Fatal("carried fractional progress across sweeps")
			}
		}
	}
	a := s.telemetry
	if a.HostMS != [2][4]int{{10, 11, 12, 13}, {20, 21, 22, 23}} ||
		a.DeviceDone != [2]int{64, 64} || a.DeviceMS != [2]int{2912, 3552} {
		t.Fatal("wrong duration or sweep count", a)
	}
	s.extraStart = time.Now()
	for _, round := range []int{2, 3, 40} {
		s.finishSweep(round, 0, time.Second)
		s.finishSweep(round, 4, time.Second)
	}
	if a != s.telemetry {
		t.Fatal("optional sweeps overwrote initial scan timings")
	}
}

func TestProgressProtocol(t *testing.T) {
	a := Stats{Round: 1, Sweep: 3, PartPermille: 700, HostMS: [2][4]int{{4500, 4100}}}
	b, err := json.Marshal(a)
	must(err)
	if got, ok := ReadStats(string(b)); !ok || got != a {
		t.Fatal("progress did not round trip", got)
	}
	for _, detail := range []string{
		`{"PartPermille":-1}`, `{"PartPermille":1001}`, `{"IdleChecks":4}`, `{"IdleChecks":-1}`,
		`{"ExtendedSeconds":-1}`, `{"ExtendedSeconds":4201}`,
		`{"DeviceDone":[0,0]}`,
		strings.Replace(string(b), "[4500,4100,0,0]", "[0,0,0]", 1),
		strings.Replace(string(b), "[4500,4100,0,0]", "[0,0,0,0,1]", 1),
		strings.Replace(string(b), "4500", "-1", 1),
		strings.Replace(string(b), "4500", "1800001", 1),
		strings.Replace(string(b), `"DeviceMS":[0,0]`, `"DeviceMS":[1,0]`, 1),
		strings.Replace(string(b), `"DeviceDone":[0,0]`, `"DeviceDone":[0,0,0]`, 1),
		strings.Replace(string(b), `"DeviceDone":[0,0]`, `"DeviceDone":[65,0]`, 1),
	} {
		if _, ok := ReadStats(detail); ok {
			t.Errorf("accepted invalid scan timing %s", detail)
		}
	}
}
