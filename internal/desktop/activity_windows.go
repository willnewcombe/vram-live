//go:build windows && amd64

package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

type winPoint struct{ X, Y int32 }
type monitorInfo struct {
	Size         uint32
	Bounds, Work activityRect
	Flags        uint32
}

func systemDLL(name string) *syscall.LazyDLL {
	return syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", name+".dll"))
}

var (
	user32             = systemDLL("user32")
	activityState      = systemDLL("shell32").NewProc("SHQueryUserNotificationState")
	activityForeground = user32.NewProc("GetForegroundWindow")
	activityDesktop    = user32.NewProc("GetDesktopWindow")
	activityShell      = user32.NewProc("GetShellWindow")
	activityClass      = user32.NewProc("GetClassNameW")
	activityDPI        = user32.NewProc("SetThreadDpiAwarenessContext")
	activityMonitor    = user32.NewProc("MonitorFromWindow")
	activityInfo       = user32.NewProc("GetMonitorInfoW")
	activityClient     = user32.NewProc("GetClientRect")
	activityToScreen   = user32.NewProc("ClientToScreen")
	activityInput      = user32.NewProc("GetLastInputInfo")
	activityTicks      = systemDLL("kernel32").NewProc("GetTickCount64")
)

// Activity only samples the shell and foreground window. Never activate a
// window, enumerate processes, read titles or persist anything from here.
// A background or windowed game can escape detection. Keep the GPU checks.
func Activity() Reason {
	for _, p := range [...]*syscall.LazyProc{activityState, activityForeground,
		activityDesktop, activityShell, activityClass, activityDPI, activityMonitor,
		activityInfo, activityClient, activityToScreen} {
		if p.Find() != nil {
			return Unknown
		}
	}
	var state uint32
	hr, _, _ := activityState.Call(uintptr(unsafe.Pointer(&state)))
	if hr != 0 {
		return Unknown
	}
	if reason := shellActivity(state); reason != Clear {
		return reason
	}
	window, _, _ := activityForeground.Call()
	if window == 0 {
		return Unavailable // activation, desktop switch or lock transition
	}
	reason := foregroundActivity(window)
	again, _, _ := activityForeground.Call()
	if again != window {
		return Switch
	}
	return reason
}

func foregroundActivity(window uintptr) Reason {
	desktop, _, _ := activityDesktop.Call()
	shell, _, _ := activityShell.Call()
	if window == desktop || window == shell {
		return Clear
	}
	// Explorer sometimes hosts the desktop in a separate WorkerW window.
	var class [256]uint16
	n, _, _ := activityClass.Call(window, uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)))
	if n == 0 {
		return Unknown
	}
	switch syscall.UTF16ToString(class[:]) {
	case "Progman", "WorkerW":
		return Clear
	}

	// The background worker does not inherit the tray's DPI awareness.
	// Use a single physical coordinate space even with mixed monitor scales.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	prior, _, _ := activityDPI.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2
	if prior == 0 {
		return Unknown
	}
	defer activityDPI.Call(prior)
	monitor, _, _ := activityMonitor.Call(window, 0)
	if monitor == 0 {
		return Unknown
	}
	var info monitorInfo
	info.Size = uint32(unsafe.Sizeof(info))
	ok, _, _ := activityInfo.Call(monitor, uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return Unknown
	}
	var client activityRect
	ok, _, _ = activityClient.Call(window, uintptr(unsafe.Pointer(&client)))
	if ok == 0 {
		return Unknown
	}
	a, b := winPoint{client.Left, client.Top}, winPoint{client.Right, client.Bottom}
	for _, point := range []*winPoint{&a, &b} {
		ok, _, _ = activityToScreen.Call(window, uintptr(unsafe.Pointer(point)))
		if ok == 0 {
			return Unknown
		}
	}
	return screenActivity(activityRect{min(a.X, b.X), a.Y, max(a.X, b.X), b.Y}, info.Bounds)
}

// Idle reports whether this session has received no input for at least a minute.
// It reads only the last input time, without hooks or key data.
func Idle() bool {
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
