//go:build simulation

package startup

import "testing"

func TestWakeValueUsesOnlySettings(t *testing.T) {
	if wakeField != "ShowOnWake" || !preferenceField(wakeField) || knownSlot(wakeField) {
		t.Fatal("wake preference is not independent from sign-in")
	}
	for _, slot := range append([]string{freshSlot, "Unrelated"}, oldSlots[:]...) {
		if preferenceField(slot) {
			t.Fatal("unexpected settings key", slot)
		}
	}
}
