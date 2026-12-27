package desktop

import "testing"

func TestActivityShell(t *testing.T) {
	for _, state := range []uint32{0, 1, 2, 3, 4, 8} {
		if shellActivity(state) == Clear {
			t.Errorf("state %d should defer", state)
		}
	}
	for _, state := range []uint32{5, 6, 7} {
		if shellActivity(state) != Clear {
			t.Errorf("state %d should proceed to the foreground check", state)
		}
	}
}

func TestActivityScreen(t *testing.T) {
	main := activityRect{0, 0, 1920, 1080}
	side := activityRect{-2560, -400, 0, 1040}
	for _, tc := range []struct {
		name            string
		client, monitor activityRect
		busy            bool
	}{
		{"borderless", main, main, true},
		{"negative origin", side, side, true},
		{"spanning", activityRect{-2560, -400, 1920, 1080}, main, true},
		{"one pixel gap", activityRect{1, 1, 1919, 1079}, main, true},
		{"bottom taskbar", activityRect{0, 0, 1920, 1040}, main, false},
		{"left taskbar", activityRect{-2512, -400, 0, 1040}, side, false},
		{"top taskbar", activityRect{0, 40, 1920, 1080}, main, false},
		{"shifted", activityRect{10, 0, 1930, 1080}, main, false},
		{"windowed", activityRect{50, 50, 1024, 768}, main, false},
		{"missing monitor", main, activityRect{}, true},
		{"transition", activityRect{}, main, true},
		{"invalid dimensions", activityRect{0, 400, 20, 1}, main, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if busy := screenActivity(tc.client, tc.monitor) != Clear; busy != tc.busy {
				t.Errorf("busy = %v, want %v", busy, tc.busy)
			}
		})
	}
}

func TestActivityIdleTime(t *testing.T) {
	const wrap = 1 << 32
	for _, tc := range []struct {
		now  uint64
		last uint32
		idle bool
	}{
		{59_999, 0, false},
		{70_000, 10_001, false},
		{70_000, 10_000, true},
		{70_000, 70_001, false},
		{1, wrap - 75_000, false}, // impossible before first wrap
		{wrap + 1, wrap - 59_998, false},
		{wrap + 1, wrap - 59_999, true},
		{wrap + 1, 2, false},
	} {
		if got := idleForMinute(tc.now, tc.last); got != tc.idle {
			t.Errorf("now %d, last %d, idle = %v, want %v", tc.now, tc.last, got, tc.idle)
		}
	}
}

func TestActivityCategories(t *testing.T) {
	for state, expected := range []Reason{Unknown, Unavailable, Busy, FullScreen, Presentation, Clear, Clear, Clear, Unknown} {
		got := shellActivity(uint32(state))
		if got != expected || got.ValidBlock() != (got != Clear) {
			t.Fatal(state, got)
		}
	}
	screen := activityRect{0, 0, 1280, 720}
	if screenActivity(screen, screen) != FullScreen || screenActivity(activityRect{}, screen) != Unknown ||
		!Switch.ValidBlock() || Reason("untrusted label").ValidBlock() {
		t.Fatal("incorrect or non-allowlisted reason")
	}
}
