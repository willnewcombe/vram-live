//go:build simulation

package main

import (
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
	if !interrupted(at("16:30:12"), at("16:29:12")) {
		t.Fatal("missed reversed clock")
	}
	if interrupted(time.Time{}, at("16:25:00")) {
		t.Fatal("first call treated as gap")
	}
}
