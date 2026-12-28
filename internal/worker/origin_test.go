//go:build simulation

package worker

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/willnewcombe/vram-live/internal/desktop"
)

func TestOriginProtocol(t *testing.T) {
	for _, o := range []Origin{AppLaunch, SignIn, Wake, Manual, Diagnostic, DesktopRetry, HoldRecovery, Learn, LearnWake, Cooling, CoolingMemory} {
		got, ok := parseOrigin("VRAM3 " + string(o) + "\n")
		if !ok || got != o || o.label() == "" {
			t.Fatal(o, got)
		}
	}
	for _, input := range []string{"", "VRAM3 ", "VRAM3 \n", "VRAM3 wake", "VRAM3 learn \n", "vram3 start\n", "VRAM3 wake\nVRAM3 start\n", "VRAM3 test\n"} {
		if _, ok := parseOrigin(input); ok {
			t.Fatal("accepted unknown origin", input)
		}
	}
}

func TestDesktopInterruptionGuard(t *testing.T) {
	interruption := func(s *test, reason desktop.Reason) (v any) {
		defer func() { v = recover() }()
		s.checkDesktop(reason)
		return nil
	}
	for _, o := range []Origin{AppLaunch, SignIn, Wake, Manual, Diagnostic, DesktopRetry, HoldRecovery, Learn, LearnWake, Cooling, CoolingMemory} {
		s := &test{origin: o, telemetry: Stats{CoreC: 55}}
		if got := interruption(s, desktop.Clear); got != nil {
			t.Fatal("clear desktop interfered", o, got)
		}
		got := interruption(s, desktop.Switch)
		_, retry := got.(desktopInterruption)
		if !strings.Contains(fmt.Sprint(got), string(desktop.Switch)) || retry != (o == AppLaunch || o == SignIn || o == Wake) {
			t.Fatal(o, got)
		}
	}
	for _, mutate := range []func(*test){
		func(s *test) { s.telemetry.CoreC = CoreWarningC },
		func(s *test) { s.telemetry.MemoryC = MemoryWarningC },
		func(s *test) { s.telemetry.Learning = true },
		func(s *test) { s.telemetry.ScanOnly = true },
		func(s *test) { s.caution = true },
		func(s *test) { s.selectionFailed = true },
		func(s *test) { s.unverified = true },
		func(s *test) { s.verifications = 1 },
		func(s *test) { s.live = true },
		func(s *test) { s.extraStart = time.Now() },
	} {
		s := &test{origin: Wake, telemetry: Stats{CoreC: 55}}
		mutate(s)
		got := interruption(s, desktop.FullScreen)
		if _, ok := got.(desktopInterruption); ok || got == nil {
			t.Fatal("unsafe retry", got)
		}
	}
}

func TestIdleReasonProtocol(t *testing.T) {
	a := Stats{CoreC: 55, Model: "RTX 3090 Ti", TotalMiB: 24576, FreeMiB: 23200, Idle: IdleReading{DesktopBusy: true, RequiredMiB: 22912, Reason: desktop.Switch}}
	check := func(valid bool) {
		t.Helper()
		raw, err := json.Marshal(a)
		must(err)
		got, ok := ReadStats(string(raw))
		if ok != valid || valid && (!strings.Contains(got.IdleDetail(), string(desktop.Switch)) || got != a) {
			t.Fatal("wrong reason", got)
		}
	}
	check(true)
	a.Idle.Reason = "unknown label"
	check(false)
	a.Idle.Reason = desktop.FullScreen
	a.Idle.DesktopBusy = false
	a.IdleChecks = 1
	check(false)
}
