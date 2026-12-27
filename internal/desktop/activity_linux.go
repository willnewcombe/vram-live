//go:build linux && simulation

package desktop

import "os"

// A temporary marker lets the simulated worker observe a foreground change
// across the same pipe and shutdown path as the Windows worker.
func Activity() Reason {
	if path := os.Getenv("VRAM_SIMULATED_DESKTOP"); path != "" {
		if _, err := os.Stat(path); err == nil {
			return FullScreen
		}
	}
	return Clear
}

func Idle() bool { return true }
