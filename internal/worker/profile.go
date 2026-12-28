package worker

import (
	"errors"
	"strings"
)

// The embedded sm_86 kernel can also run on Ada (8.9). Match a desktop
// model AND the queried architecture before starting the first sweep.
// Only one model has a hold profile. Never borrow it based on VRAM size.
const holdModel = "RTX 3090 Ti"

func architecture(model string) int {
	switch model {
	case "RTX 3050", "RTX 3060", "RTX 3060 Ti", "RTX 3070", "RTX 3070 Ti",
		"RTX 3080", "RTX 3080 Ti", "RTX 3090", holdModel:
		return 6
	case "RTX 4060", "RTX 4060 Ti", "RTX 4070", "RTX 4070 SUPER", "RTX 4070 Ti",
		"RTX 4070 Ti SUPER", "RTX 4080", "RTX 4080 SUPER", "RTX 4090", "RTX 4090 D":
		return 9
	}
	return 0
}

func deviceStats(name string, major, minor int, total uint64) (Stats, error) {
	model, ok := strings.CutPrefix(strings.TrimPrefix(name, "NVIDIA "), "GeForce ")
	if !ok || major != 8 || architecture(model) == 0 || minor != architecture(model) {
		return Stats{}, errors.New("Unsupported GPU. Use one desktop GeForce RTX 30 or 40 series card with 8 to 24 GB.")
	}
	// The CUDA total can be slightly below the nominal size on the box.
	if total < 7680*mib || total > 24576*mib || (model == holdModel && total < 22912*mib) {
		return Stats{}, errors.New("Unsupported VRAM size. Use 8 to 24 GB, or 24 GB for the RTX 3090 Ti.")
	}
	return Stats{Model: model, TotalMiB: int(total / mib), ScanOnly: model != holdModel}, nil
}

// Automatic learning is restricted to a fresh user launch or a manual
// rescan. A previous login entry, wake or recovery never opts a GPU in.
// Explicit Learn and LearnWake are pinned to a model by the supervisor.
func (a Stats) forSession(origin Origin) (Stats, bool) {
	automatic := a.ScanOnly && (origin == AppLaunch || origin == Manual)
	if automatic || origin == Learn || origin == LearnWake {
		a.Learning, a.ScanOnly = true, false
	}
	return a, automatic
}

// Half of reported VRAM rounded up to a whole buffer. Keep the same 2 GiB
// desktop reserve even on an 8 GB card. The hold needs its original coverage.
func (a Stats) minimumBlocks() int {
	if !a.ScanOnly && !a.Learning {
		return minBlocks
	}
	return (a.TotalMiB + 31) / 32
}

// A partial scan, interrupted worker or hold message must never become a
// diagnostic verdict. Revalidate the sample bounds at the tray boundary.
func (a Stats) DiagnosticResult(faults bool) bool {
	return a.ScanOnly && !a.Learning && a.Model != holdModel && architecture(a.Model) != 0 &&
		ValidSessionName(a.Session) && a.Round == 1 && a.Sweep == Passes && a.Stage == "Test complete" &&
		a.TotalMiB >= 7680 && a.TotalMiB <= 24576 && a.TestedMiB%16 == 0 &&
		a.TestedMiB >= a.minimumBlocks()*16 && a.TestedMiB+scanReserve/mib <= a.TotalMiB &&
		a.TestedMiB <= a.TotalMiB*85/100+1 && a.Faulty >= 0 && a.Faulty <= a.TestedMiB/16 &&
		faults == (a.Faulty > 0) && a.HeldMiB == 0 && a.Tiles == "" && a.Pairs == 0 && a.Probes == 0
}
