//go:build linux && simulation

package main

func gameBusy() bool    { return false }
func desktopIdle() bool { return true }
