//go:build simulation

package worker

import (
	"testing"
	"time"
)

func TestCoolingGate(t *testing.T) {
	start := time.Unix(123456, 0)
	for _, cause := range []string{"core", "memory", "fullscreen", "gpu", "gap", "clock"} {
		var g coolGate
		for sec := 0; sec <= 120; sec += 2 {
			now := start.Add(time.Duration(sec) * time.Second)
			core, memory, idle, busy := 65, 80, true, false
			if sec == 58 {
				switch cause {
				case "core":
					core++
				case "memory":
					memory++
				case "fullscreen":
					busy = true
				case "gpu":
					idle = false
				case "gap":
					continue
				case "clock":
					now = now.Add(-10 * time.Second)
				}
			}
			if sec == 56 && cause == "gap" {
				continue
			}
			ready, detail := g.sample(now, core, memory, idle, busy, true)
			if ready != (sec == 120) {
				t.Fatalf("%s: %d %s", cause, sec, detail)
			}
		}
	}
	var gate coolGate
	for i := 0; i <= 70; i++ {
		ready, _ := gate.sample(start.Add(time.Duration(i)*time.Second), 60, 0, true, false, i == 70)
		if ready != (i == 70) {
			t.Fatal("input gate", i)
		}
	}
}

func TestThermalEligibilityAndSensorLoss(t *testing.T) {
	for _, phase := range []string{"live", "extra", "fresh", "scan", "caution"} {
		g := &monitorBoard{board: openGPU(), memoryC: 96}
		s := &test{gpu: g, live: phase != "scan", testingFresh: phase == "fresh", caution: phase == "caution"}
		if phase == "extra" {
			s.extraStart = time.Now()
		}
		func() {
			defer func() {
				trip, ok := recover().(thermalTrip)
				if !ok || trip.eligible != (phase == "live") || !s.caution {
					t.Fatal(phase, trip)
				}
			}()
			s.temperatures()
		}()
		g.close()
	}
	g := &monitorBoard{board: openGPU()}
	defer g.close()
	s := &test{gpu: g, memAvailable: true}
	expectStop(t, "sensor lost", func() { s.readSensors() })
	g.memoryC = -1
	expectStop(t, "invalid", func() { s.readSensors() })
}
