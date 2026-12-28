//go:build simulation

package worker

import (
	"crypto/sha256"
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// Golden output from v3.11.0-beta.3 (1c3343c3), using its learnPlan(ds)
// alongside derivePlan(ds). Pin the original and optional RTX 3090 Ti
// plans, including refusals and the exact order of selected buffers.
// Inputs include edge faults, distant groups, weak evidence and the
// secondary +54 and later +66/+67 offsets. No real sessions are needed.
func TestLegacyParity(t *testing.T) {
	r := rand.New(rand.NewSource(312))
	f := sha256.New()
	blank := patternSample(1304)
	for i := 0; i < 4096; i++ {
		n := 1024 + r.Intn(281)
		ds := append([]*block(nil), blank[:n]...)
		first := r.Intn(n)
		faults := []int{0, 3, 6, 9, 12, 54}
		switch i % 8 {
		case 0:
			faults = nil
		case 1:
			faults = []int{0}
		case 2:
			faults = append(faults, 66, 67)
		case 3:
			faults = append(faults, -70, 76)
		case 4:
			faults = append(faults, 89, 128, 185, 227)
		case 5:
			faults = append(faults, 53, 55, 56, r.Intn(157)-90)
		}
		for _, delta := range faults {
			j := (first + delta + n) % n
			ds[j] = patternBlock(j, 7, 1, everyFourth)
		}
		if i%8 == 6 {
			ds[first] = patternBlock(first, 1, 1, 3)
		}
		if i%8 == 7 {
			ds[first].checks--
		}
		// Keep the original golden hash. Compare today's decisions with
		// the same selector constrained to the old 128-buffer budget.
		d, err := derivePlanWithin(ds, HeldBlocks)
		now, changed := derivePlan(ds)
		tooWide := err != nil && strings.Contains(err.Error(), "Only 128 fit in 2 GiB")
		if !tooWide && (now != d || fmt.Sprint(changed) != fmt.Sprint(err)) {
			t.Fatalf("case %d changed without a width refusal: %v %v", i, now, changed)
		}
		if tooWide && changed == nil && (now.count() <= HeldBlocks || now.count() > MaxOriginalBlocks || !now.shifted()) {
			t.Fatalf("invalid expansion in case %d: %v", i, now)
		}
		p, err2 := learnPlan(ds, holdModel)
		fmt.Fprintln(f, i, d, err, "|", p.indices, p.clusters, p.regions, err2)
	}
	const original = "95b6a2628104a69c8429505a8f6d9896c0fb67ab96a015f6481bff2c8ab906cd"
	if got := fmt.Sprintf("%x", f.Sum(nil)); got != original {
		t.Fatalf("3090 Ti decisions differ from 3.11 beta 3: %s", got)
	}
}
