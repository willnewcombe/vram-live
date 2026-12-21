//go:build linux && simulation

package desktop

func GameBusy() bool { return false }
func Idle() bool     { return true }
