//go:build windows && amd64

package main

import (
	"unsafe"

	"github.com/willnewcombe/vram-live/internal/desktop"
)

// Run on the tray's locked OS thread. UOI_IO checks that this window's
// own desktop receives input. Wait through lock, secure desktop, switches
// and unknown states, then apply the same foreground checks as the worker.
func wakeDesktopClear() bool {
	thread, _, _ := trayKernel.NewProc("GetCurrentThreadId").Call()
	desk, _, _ := trayUser.NewProc("GetThreadDesktop").Call(thread)
	if desk == 0 {
		return false
	}
	const uoiIO = 6
	var active, needed uint32
	ok, _, _ := trayUser.NewProc("GetUserObjectInformationW").Call(desk, uoiIO,
		uintptr(unsafe.Pointer(&active)), unsafe.Sizeof(active), uintptr(unsafe.Pointer(&needed)))
	return ok != 0 && active != 0 && !desktop.GameBusy()
}
