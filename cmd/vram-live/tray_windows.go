//go:build windows && amd64

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/willnewcombe/vram-live/internal/desktop"
)

type trayView struct {
	Wake                time.Time
	Display             displayState
	Colour, Tip, Notice string
	Items               []trayItem
}

// Win64 layout, including the GUID and balloon icon fields on Windows 11.
type trayNotify struct {
	Size             uint32
	Window           uintptr
	ID, Flags, Msg   uint32
	Icon             uintptr
	Tip              [128]uint16
	State, StateMask uint32
	Body             [256]uint16
	Version          uint32
	Title            [64]uint16
	InfoFlags        uint32
	GUID             [16]byte
	Balloon          uintptr
}
type trayClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	MenuName, Name                     *uint16
	SmallIcon                          uintptr
}
type trayPoint struct{ X, Y int32 }
type trayMessage struct {
	Window  uintptr
	ID      uint32
	W, L    uintptr
	Time    uint32
	Point   trayPoint
	Private uint32
}

func trayDLL(name string) *syscall.LazyDLL {
	return syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", name+".dll"))
}

var (
	trayKernel     = trayDLL("kernel32")
	trayUser       = trayDLL("user32")
	trayNotifyIcon = trayDLL("shell32").NewProc("Shell_NotifyIconW")
	trayDefault    = trayUser.NewProc("DefWindowProcW")
	trayDestroy    = trayUser.NewProc("DestroyWindow")
	trayPost       = trayUser.NewProc("PostMessageW")
)

const trayCallback = 0x8000 + 7

func trayString(s string) *uint16 {
	v, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", " "))
	return v
}
func trayCopy(dst []uint16, s string) {
	u := utf16.Encode([]rune(strings.ReplaceAll(s, "\x00", " ")))
	if len(u) >= len(dst) {
		u = u[:len(dst)-1]
		if len(u) > 0 && u[len(u)-1] >= 0xd800 && u[len(u)-1] <= 0xdbff {
			u = u[:len(u)-1]
		}
	}
	copy(dst, u)
}

// Render at double size. A white outline and different glyphs keep states
// distinguishable on both light and dark taskbars and without colour.
func trayMakeIcon(instance uintptr, colour string) uintptr {
	bg := map[string]uint32{"teal": 0x007668, "red": 0xbb242e, "gray": 0x526172, "amber": 0xa95b00, "blue": 0x1958bf}[colour]
	var mask [128]byte
	var rgba [1024]uint32
	for i := range rgba {
		x, y := i%32-16, i/32-16
		r := x*x + y*y
		if r > 225 {
			mask[i/8] |= 0x80 >> (i % 8)
			continue
		}
		ink := false
		switch colour {
		case "red":
			ink = x*x <= 49 && y*y <= 49 && ((x-y)*(x-y) <= 6 || (x+y)*(x+y) <= 6)
		case "amber":
			ink = x*x <= 4 && (y >= -2 && y <= 9 || y >= -9 && y <= -6)
		case "teal":
			// Hollow ring: allocation held, never an all-clear tick.
			ink = r <= 69 && r >= 18
		case "gray":
			ink = x*x >= 4 && x*x <= 36 && y*y <= 49
		default:
			ink = y*y <= 4 && (x*x <= 4 || (x+8)*(x+8) <= 4 || (x-8)*(x-8) <= 4)
		}
		rgba[i] = 0xff000000 | bg
		if ink || r >= 190 {
			rgba[i] = 0xffffffff
		}
	}
	h, _, _ := trayUser.NewProc("CreateIcon").Call(instance, 32, 32, 1, 32, uintptr(unsafe.Pointer(&mask[0])), uintptr(unsafe.Pointer(&rgba[0])))
	return h
}

// LastWakeTime (POWER_INFORMATION_LEVEL 14) is a ULONGLONG in 100 ns
// units. It changes on resume even if a broadcast never reached the tray.
var powerInformation = trayDLL("powrprof").NewProc("CallNtPowerInformation")

func (t *trayShell) wakeChanged() bool {
	if powerInformation.Find() != nil {
		return false
	}
	var stamp uint64
	rc, _, _ := powerInformation.Call(14, 0, 0, uintptr(unsafe.Pointer(&stamp)), unsafe.Sizeof(stamp))
	return t.power.sample(stamp, uint32(rc) == 0)
}

type trayShell struct {
	userExit, ending                       bool
	dash                                   dashboard
	power                                  wakeClock
	wakePanel                              wakeDashboard
	hwnd                                   uintptr
	callback                               func(string, int) trayView
	view                                   trayView
	icons                                  map[string]uintptr
	restart                                uint32
	installed, v4, started, closing, popup bool
	lastTip, lastColour                    string
}

func (t *trayShell) send(op uintptr, n *trayNotify) bool {
	n.Size = uint32(unsafe.Sizeof(*n))
	n.Window = t.hwnd
	n.ID = 1
	ok, _, _ := trayNotifyIcon.Call(op, uintptr(unsafe.Pointer(n)))
	return ok != 0
}
func (t *trayShell) refresh() {
	colour := t.view.Colour
	if t.icons[colour] == 0 {
		colour = "gray"
	}
	tip := t.view.Tip
	if tip == "" {
		tip = "VRAM Live"
	}
	if !t.installed || tip != t.lastTip || colour != t.lastColour {
		n := trayNotify{Flags: 1 | 2 | 4 | 0x80, Icon: t.icons[colour], Msg: trayCallback}
		trayCopy(n.Tip[:], tip)
		if t.installed && !t.send(1, &n) {
			t.installed = false
		}
		if !t.installed {
			// Explorer can be unavailable at login or during a restart.
			// Retry on the next timer tick without starting another worker.
			// A delayed ADD may already have inserted the icon.
			if !t.send(0, &n) && !t.send(1, &n) {
				return
			}
			t.installed = true
			t.v4 = t.send(4, &trayNotify{Version: 4})
		}
		t.lastTip, t.lastColour = tip, colour
	}
	if t.view.Notice != "" {
		note := trayNotify{Flags: 0x10 | 0x40, InfoFlags: 1}
		if t.view.Notice == previewText {
			note.InfoFlags = 1
		} else if colour == "red" {
			note.InfoFlags = 3
		} else if colour == "amber" {
			note.InfoFlags = 2
		}
		// Notify silently and respect Windows quiet time. No activation callback.
		note.InfoFlags |= 0x10 | 0x80 // NIIF_NOSOUND | NIIF_RESPECT_QUIET_TIME
		trayCopy(note.Title[:], "VRAM Live")
		trayCopy(note.Body[:], t.view.Notice)
		t.send(1, &note)
		t.view.Notice = ""
	}
}

func (t *trayShell) finish() {
	if t.closing {
		return
	}
	t.closing = true
	if t.dash.window != 0 {
		t.dash.visible = false
		trayDestroy.Call(t.dash.window)
		t.dash.window = 0
	}
	trayUser.NewProc("KillTimer").Call(t.hwnd, 1)
	if t.installed {
		t.send(2, &trayNotify{})
		t.installed = false
	}
	if t.started {
		reason := 0
		if t.userExit {
			reason = 99
		}
		t.callback("stop", reason)
	}
}
func (t *trayShell) event(kind string, id int) {
	if t.closing || !t.started || (t.ending && kind == "command" && id == restartUpdatesID) {
		return
	}
	v := t.callback(kind, id)
	if v.Colour == "quit" {
		trayDestroy.Call(t.hwnd)
		return
	}
	if v.Notice == "" && !t.installed {
		v.Notice = t.view.Notice
	}
	t.view = v
	t.wakePanel.observe(v.Wake, v.Display)
	if t.ending || kind == "command" {
		t.wakePanel.cancel()
	}
	t.refresh()
	// The chart switch belongs to the dashboard, not the worker.
	v.Display.ShowBands = t.dash.state.ShowBands && v.Display.canShowBands() && t.dash.state.Stats.Session == v.Display.Stats.Session
	if t.dash.visible && t.dash.state != v.Display {
		t.dash.update(v.Display)
	}
	if kind == "tick" && !t.popup && !t.closing && t.wakePanel.poll(wakeDesktopClear) {
		t.dash.showOnWake()
	}
}

func (t *trayShell) menu() {
	if t.popup || t.closing {
		return
	}
	t.wakePanel.cancel()
	t.popup = true
	defer func() { t.popup = false }()
	m, _, _ := trayUser.NewProc("CreatePopupMenu").Call()
	if m == 0 {
		return
	}
	defer trayUser.NewProc("DestroyMenu").Call(m)
	add := trayUser.NewProc("AppendMenuW")
	for _, it := range t.view.Items {
		if it.Text == "" {
			add.Call(m, 0x800, 0, 0)
			continue
		}
		var flags uintptr
		if it.Disabled {
			flags |= 3
		}
		if it.Checked {
			flags |= 8
		}
		label := trayString(strings.ReplaceAll(it.Text, "&", "&&"))
		add.Call(m, flags, uintptr(it.ID), uintptr(unsafe.Pointer(label)))
	}
	var pt trayPoint
	trayUser.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt)))
	trayUser.NewProc("SetForegroundWindow").Call(t.hwnd)
	id, _, _ := trayUser.NewProc("TrackPopupMenu").Call(m, 0x100|0x80|2, uintptr(pt.X), uintptr(pt.Y), 0, t.hwnd, 0)
	if t.closing {
		return
	}
	trayPost.Call(t.hwnd, 0, 0, 0)
	if t.v4 {
		t.send(3, &trayNotify{})
	}
	if id == 99 {
		t.userExit = true
		trayDestroy.Call(t.hwnd)
	} else if id == dashboardID {
		t.dash.show()
	} else if id == tabUpdates {
		t.dash.showUpdates()
	} else if id == 5 {
		t.dash.showGuide()
	} else if id != 0 {
		t.event("command", int(id))
	}
}

func (t *trayShell) proc(h, msg, w, l uintptr) uintptr {
	switch uint32(msg) {
	case 0x0002: // WM_DESTROY
		t.finish()
		trayUser.NewProc("PostQuitMessage").Call(0)
		return 0
	case 0x0011: // WM_QUERYENDSESSION
		// Cancel a pending restart before the next WM_TIMER can apply it.
		t.ending = true
		t.event("shutdown-pending", 0)
		return 1
	case 0x0016: // WM_ENDSESSION
		t.ending = w != 0
		if w != 0 {
			trayDestroy.Call(h)
		}
		return 0
	case 0x0113: // WM_TIMER
		if w == 1 {
			if t.wakeChanged() {
				t.event("wake-stamp", 0)
			}
			t.event("tick", 0)
		}
		return 0
	case 0x0218: // WM_POWERBROADCAST, delivered to hidden top-level windows
		switch w {
		case 4:
			t.event("sleep", 0)
		case 6, 7, 18:
			if t.wakeChanged() {
				t.event("wake-stamp", 0)
			} else if w == 7 {
				t.event("wake-user", 0)
			} else if t.power.known {
				// The timer may already have processed this wake generation.
				t.event("wake", 0)
			} else {
				t.event("wake-auto", 0)
			}
		}
		return 1
	case dashboardMessage:
		if t.started && !desktop.GameBusy() {
			t.dash.show()
		}
		return 0
	case trayCallback:
		code := uint16(l)
		switch {
		case t.v4 && code == 0x7b, !t.v4 && code == 0x205:
			t.menu()
		case openFromTray(t.v4, code):
			t.dash.show()
		}
		return 0
	}
	if t.restart != 0 && uint32(msg) == t.restart && t.started && !t.closing {
		t.installed = false
		t.refresh()
		return 0
	}
	result, _, _ := trayDefault.Call(h, msg, w, l)
	return result
}

func runTray(handle func(string, int) trayView, login bool, prepare func() bool) error {
	dpiMode()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	name := trayString("Local\\VRAMLiveTrayV3")
	mutex, _, err := trayKernel.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(name)))
	if mutex == 0 {
		return fmt.Errorf("VRAM Live single instance check: %w", err)
	}
	caption := trayString("VRAM Live")
	if err == syscall.ERROR_ALREADY_EXISTS {
		// A second launch during recovery must not keep the old instance
		// alive while waiting for a dashboard that has not opened yet.
		syscall.CloseHandle(syscall.Handle(mutex))
		older := false
		if login || desktop.GameBusy() {
			return nil
		}
		cls := trayString(shellClass)
		previous := [...]string{
			"VRAMLiveTrayV3Window", "VRAMLiveTrayV31Window", "VRAMLiveTrayV32Window",
			"VRAMLiveTrayV33Window", "VRAMLiveTrayV34Window", "VRAMLiveTrayV35Window", "VRAMLiveTrayV36Window", "VRAMLiveTrayV37Window",
		}
		find := trayUser.NewProc("FindWindowW")
	locate:
		for i := 0; i < 20; i++ {
			if existing, _, _ := find.Call(uintptr(unsafe.Pointer(cls)), 0); existing != 0 {
				trayPost.Call(existing, dashboardMessage, 0, 0)
				return nil
			}
			for _, name := range previous {
				if old, _, _ := find.Call(uintptr(unsafe.Pointer(trayString(name))), 0); old != 0 {
					older = true
					break locate
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		if !older || desktop.GameBusy() {
			return nil
		}
		text := trayString("Another version is running. When you finish gaming, choose Exit and release memory from its tray icon, then open 3.11 again. Leave your sign-in choice unchanged.")
		trayUser.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(caption)), 0x40)
		return nil
	}
	defer syscall.CloseHandle(syscall.Handle(mutex))
	// An already running instance must never start a second updater. Only
	// the owner of the tray mutex may handle a pending installation.
	if !prepare() {
		return nil
	}
	inst, _, err := trayKernel.NewProc("GetModuleHandleW").Call(0)
	if inst == 0 {
		return fmt.Errorf("VRAM Live module: %w", err)
	}
	t := &trayShell{callback: handle, icons: make(map[string]uintptr)}
	task := trayString("TaskbarCreated")
	id, _, _ := trayUser.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(task)))
	t.restart = uint32(id)
	for _, c := range []string{"blue", "teal", "amber", "red", "gray"} {
		icon := trayMakeIcon(inst, c)
		if icon == 0 {
			return fmt.Errorf("could not create %s tray icon", c)
		}
		defer trayUser.NewProc("DestroyIcon").Call(icon)
		t.icons[c] = icon
	}
	cls := trayClass{Instance: inst, Proc: syscall.NewCallback(t.proc), Name: trayString(shellClass)}
	cls.Size = uint32(unsafe.Sizeof(cls))
	atom, _, err := trayUser.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&cls)))
	if atom == 0 {
		return fmt.Errorf("VRAM Live window class: %w", err)
	}
	defer trayUser.NewProc("UnregisterClassW").Call(atom, inst)
	hwnd, _, err := trayUser.NewProc("CreateWindowExW").Call(0, atom, uintptr(unsafe.Pointer(caption)), 0, 0, 0, 0, 0, 0, 0, inst, 0)
	if hwnd == 0 {
		return fmt.Errorf("VRAM Live window: %w", err)
	}
	t.hwnd = hwnd
	defer func() {
		if !t.closing {
			trayDestroy.Call(hwnd)
		}
	}()
	if err := t.dash.init(t, inst); err != nil {
		return err
	}
	timer, _, err := trayUser.NewProc("SetTimer").Call(hwnd, 1, 1000, 0)
	if timer == 0 {
		return fmt.Errorf("VRAM Live timer: %w", err)
	}
	t.wakeChanged() // prime the generation before scanning
	t.started = true
	t.event("start", 0)
	if !login && !desktop.GameBusy() {
		t.dash.show()
	}
	var m trayMessage
	get := trayUser.NewProc("GetMessageW")
	dispatch := trayUser.NewProc("DispatchMessageW")
	translate := trayUser.NewProc("TranslateMessage")
	for {
		result, _, e := get.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(result) == -1 {
			return fmt.Errorf("VRAM Live message: %w", e)
		}
		if result == 0 {
			return nil
		}
		translate.Call(uintptr(unsafe.Pointer(&m)))
		dispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}
