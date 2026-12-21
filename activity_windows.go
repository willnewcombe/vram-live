//go:build windows && amd64

package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

var (
	activityState      = trayDLL("shell32").NewProc("SHQueryUserNotificationState")
	activityForeground = trayUser.NewProc("GetForegroundWindow")
	activityDesktop    = trayUser.NewProc("GetDesktopWindow")
	activityShell      = trayUser.NewProc("GetShellWindow")
	activityClass      = trayUser.NewProc("GetClassNameW")
	activityDPI        = trayUser.NewProc("SetThreadDpiAwarenessContext")
	activityMonitor    = trayUser.NewProc("MonitorFromWindow")
	activityInfo       = trayUser.NewProc("GetMonitorInfoW")
	activityClient     = trayUser.NewProc("GetClientRect")
	activityToScreen   = trayUser.NewProc("ClientToScreen")
	activityInput      = trayUser.NewProc("GetLastInputInfo")
	activityTicks      = trayKernel.NewProc("GetTickCount64")
)

// gameBusy only samples the shell and foreground window. Never activate a
// window, enumerate processes, read titles or persist anything from here.
// A background or windowed game can escape detection. Keep the GPU checks.
func gameBusy() bool {
	for _, p := range [...]*syscall.LazyProc{activityState, activityForeground,
		activityDesktop, activityShell, activityClass, activityDPI, activityMonitor,
		activityInfo, activityClient, activityToScreen} {
		if p.Find() != nil {
			return true
		}
	}
	var state uint32
	hr, _, _ := activityState.Call(uintptr(unsafe.Pointer(&state)))
	if hr != 0 || shellBusy(state) {
		return true
	}
	window, _, _ := activityForeground.Call()
	if window == 0 {
		return true // activation, desktop switch or lock transition
	}
	busy := foregroundBusy(window)
	again, _, _ := activityForeground.Call()
	return busy || again != window
}

func foregroundBusy(window uintptr) bool {
	desktop, _, _ := activityDesktop.Call()
	shell, _, _ := activityShell.Call()
	if window == desktop || window == shell {
		return false
	}
	// Explorer sometimes hosts the desktop in a separate WorkerW window.
	var class [256]uint16
	n, _, _ := activityClass.Call(window, uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)))
	if n == 0 {
		return true
	}
	switch syscall.UTF16ToString(class[:]) {
	case "Progman", "WorkerW":
		return false
	}

	// The background worker does not inherit the tray's DPI awareness.
	// Use a single physical coordinate space even with mixed monitor scales.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	prior, _, _ := activityDPI.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2
	if prior == 0 {
		return true
	}
	defer activityDPI.Call(prior)
	monitor, _, _ := activityMonitor.Call(window, 0)
	if monitor == 0 {
		return true
	}
	var info monitorInfo
	info.Size = uint32(unsafe.Sizeof(info))
	ok, _, _ := activityInfo.Call(monitor, uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return true
	}
	var client winRect
	ok, _, _ = activityClient.Call(window, uintptr(unsafe.Pointer(&client)))
	if ok == 0 {
		return true
	}
	a, b := trayPoint{client.Left, client.Top}, trayPoint{client.Right, client.Bottom}
	for _, point := range []*trayPoint{&a, &b} {
		ok, _, _ = activityToScreen.Call(window, uintptr(unsafe.Pointer(point)))
		if ok == 0 {
			return true
		}
	}
	return screenBusy(activityRect{min(a.X, b.X), a.Y, max(a.X, b.X), b.Y}, activityRect(info.Bounds))
}

// Query only how recently this session received input. No hooks or key data.
func desktopIdle() bool {
	if activityInput.Find() != nil || activityTicks.Find() != nil {
		return false
	}
	var input struct{ Size, Time uint32 }
	input.Size = uint32(unsafe.Sizeof(input))
	ok, _, _ := activityInput.Call(uintptr(unsafe.Pointer(&input)))
	if ok == 0 {
		return false
	}
	now, _, _ := activityTicks.Call()
	return idleForMinute(uint64(now), input.Time)
}
