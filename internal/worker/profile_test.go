//go:build simulation

package worker

import "testing"

func TestDesktopProfiles(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		major, minor, capacity int
		mode                   string
	}{
		{"NVIDIA GeForce RTX 3050", 8, 6, 8192, "scan"},
		{"NVIDIA GeForce RTX 3060 Ti", 8, 6, 8060, "scan"},
		{"GeForce RTX 3090", 8, 6, 24576, "scan"},
		{"NVIDIA GeForce RTX 3090 Ti", 8, 6, 24576, "hold"},
		{"GeForce RTX 3090 Ti", 8, 6, 24342, "hold"},
		{"NVIDIA GeForce RTX 4070 Ti SUPER", 8, 9, 16384, "scan"},
		{"NVIDIA GeForce RTX 4090", 8, 9, 24576, "scan"},
		{"NVIDIA GeForce RTX 3050", 8, 6, 6144, ""},
		{"NVIDIA GeForce RTX 3090 Ti", 8, 6, 12288, ""},
		{"NVIDIA GeForce RTX 3090 Ti", 8, 9, 24576, ""},
		{"NVIDIA GeForce RTX 3090 Ti Laptop GPU", 8, 6, 24576, ""},
		{"NVIDIA GeForce RTX 4090 Laptop GPU", 8, 9, 16384, ""},
		{"NVIDIA GeForce RTX 5090", 12, 0, 32768, ""},
		{"NVIDIA RTX 4000 Ada Generation", 8, 9, 20480, ""},
		{"NVIDIA GeForce RTX 2080 Ti", 7, 5, 11264, ""},
		{"NVIDIA GeForce RTX 4090", 8, 9, 49152, ""},
		{"GeForce RTX 4000", 8, 0, 12288, ""},
		{"other 3090 Ti", 8, 6, 24576, ""},
	} {
		s, e := deviceStats(tc.name, tc.major, tc.minor, uint64(tc.capacity)*mib)
		if (e == nil) != (tc.mode != "") || e == nil && (s.ScanOnly != (tc.mode == "scan") || s.TotalMiB != tc.capacity) {
			t.Errorf("%+v: got %+v %v", tc, s, e)
		}
	}
}

func TestDiagnosticBudget(t *testing.T) {
	g := openGPU()
	g.cfg = "scanonly"
	defer g.close()
	stats, e := g.profile()
	if e != nil || stats.minimumBlocks() != 256 {
		t.Fatal(stats, e)
	}
	s := &test{gpu: g, telemetry: stats}
	if ok, _ := s.isIdle(); !ok {
		t.Fatal("idle 8 GB card blocked")
	}
	for i := 0; i < 65; i++ {
		p := g.get()
		defer g.free(p)
	}
	if ok, _ := s.isIdle(); ok {
		t.Fatal("insufficient headroom accepted")
	}
	if (Stats{TotalMiB: 24576}).minimumBlocks() != minBlocks {
		t.Fatal("relaxed 3090 Ti coverage")
	}
}

func TestDefaultProfileByOrigin(t *testing.T) {
	for _, model := range []string{"RTX 3090 Ti", "RTX 3090", "RTX 3060", "RTX 4060", "RTX 4090"} {
		a, err := deviceStats("NVIDIA GeForce "+model, 8, architecture(model), 24576*mib)
		if err != nil {
			t.Fatal(err)
		}
		for _, origin := range []Origin{AppLaunch, SignIn, Wake, Manual, DesktopRetry, HoldRecovery, Learn, LearnWake, Cooling, CoolingMemory, Diagnostic} {
			p, auto := a.forSession(origin)
			want := model != "RTX 3090 Ti" && (origin == AppLaunch || origin == Manual)
			learn := want || origin == Learn || origin == LearnWake
			if auto != want || p.Learning != learn || p.ScanOnly != (model != "RTX 3090 Ti" && !learn) ||
				p.Model != model || p.TotalMiB != a.TotalMiB || model == "RTX 3090 Ti" && !learn && p != a {
				t.Fatalf("%s / %s: unexpected profile %+v", model, origin, p)
			}
		}
	}
}
