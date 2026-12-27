//go:build windows && amd64

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

type winRect struct{ Left, Top, Right, Bottom int32 }
type paintData struct {
	DC                 uintptr
	Erase              int32
	Bounds             winRect
	Restore, IncUpdate int32
	Reserved           [32]byte
}
type bmpHeader struct {
	Size                                      uint32
	Width, Height                             int32
	Planes, Bits                              uint16
	Flags, Bytes, Xppm, Yppm, Used, Important uint32
	Palette                                   [1]uint32
}
type monitorInfo struct {
	Size         uint32
	Bounds, Work winRect
	Flags        uint32
}
type dashboard struct {
	shell              *trayShell
	window             uintptr
	tab                int
	visible, tracking  bool
	hover, focus, down int
	width, height      int
	scene              panel
	state              displayState
	lastCaption        string
}

var (
	gdi        = trayDLL("gdi32")
	winDraw    = trayUser.NewProc("DrawTextW")
	selectObj  = gdi.NewProc("SelectObject")
	deleteObj  = gdi.NewProc("DeleteObject")
	setText    = gdi.NewProc("SetTextColor")
	setCaption = trayUser.NewProc("SetWindowTextW")
	setDwm     = trayDLL("dwmapi").NewProc("DwmSetWindowAttribute")
	setDPI     = trayUser.NewProc("SetProcessDpiAwarenessContext")
	probeDPI   = trayUser.NewProc("GetDpiForWindow")
	adjustDPI  = trayUser.NewProc("AdjustWindowRectExForDpi")
)

const (
	windowStyle      = 0x00c00000 | 0x00080000 | 0x00020000 // caption, system menu, minimise button
	dashboardMessage = 0x8000 + 24
	shellClass       = "VRAMLiveTrayV38Window"
)

func dpiMode() {
	if setDPI.Find() == nil {
		setDPI.Call(^uintptr(3))
	} // per-monitor v2
}

func (d *dashboard) init(t *trayShell, inst uintptr) error {
	d.shell = t
	d.tab = tabOverview
	icon, _, _ := trayUser.NewProc("LoadIconW").Call(inst, 101)
	arrow, _, _ := trayUser.NewProc("LoadCursorW").Call(0, 32512)
	wc := trayClass{Instance: inst, Proc: syscall.NewCallback(d.proc), Name: trayString("VRAMLivePanel38"), Icon: icon, SmallIcon: icon, Cursor: arrow}
	wc.Size = uint32(unsafe.Sizeof(wc))
	atom, _, e := trayUser.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		return fmt.Errorf("dashboard class: %w", e)
	}
	caption := trayString(appTitle)
	h, _, e := trayUser.NewProc("CreateWindowExW").Call(0, atom, uintptr(unsafe.Pointer(caption)), windowStyle, 0, 0, 10, 10, 0, 0, inst, 0)
	if h == 0 {
		return fmt.Errorf("dashboard: %w", e)
	}
	d.window = h
	if setDwm.Find() == nil {
		for k, v := range map[uintptr]uint32{20: 1, 33: 2, 34: 0x493425, 35: 0x20120c, 36: 0xfcf5f0} {
			setDwm.Call(h, k, uintptr(unsafe.Pointer(&v)), 4)
		}
	}
	return nil
}

func (d *dashboard) prepareShow() bool {
	if d.shell.closing || d.window == 0 {
		return false
	}
	if !d.visible {
		var pt trayPoint
		trayUser.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt)))
		mon, _, _ := trayUser.NewProc("MonitorFromPoint").Call(uintptr(uint32(pt.X))|(uintptr(uint32(pt.Y))<<32), 2)
		info := monitorInfo{}
		info.Size = uint32(unsafe.Sizeof(info))
		ok, _, _ := trayUser.NewProc("GetMonitorInfoW").Call(mon, uintptr(unsafe.Pointer(&info)))
		if ok == 0 {
			trayUser.NewProc("SystemParametersInfoW").Call(0x30, 0, uintptr(unsafe.Pointer(&info.Work)), 0)
		}
		work := info.Work
		if work.Right <= work.Left || work.Bottom <= work.Top {
			work = winRect{0, 0, 1024, 768}
		}
		// Put the hidden window on the desired display before asking for DPI.
		set := trayUser.NewProc("SetWindowPos")
		set.Call(d.window, 0, uintptr(work.Left+10), uintptr(work.Top+10), 0, 0, 0x15)
		dpi, _, _ := probeDPI.Call(d.window)
		if dpi == 0 {
			dpi = 96
		}
		w, h := fitWindow(work, dpi)
		set.Call(d.window, 0, uintptr(int(work.Right)-w-16), uintptr(int(work.Bottom)-h-16), uintptr(w), uintptr(h), 0x14)
		d.visible = true
	}
	d.update(d.shell.view.Display)
	return true
}

// A wake never invokes the interactive show path. Positioning uses
// SWP_NOACTIVATE throughout, even for a hidden dashboard's first appearance.
func (d *dashboard) showOnWake() {
	d.tab, d.focus, d.hover, d.down = tabOverview, 0, 0, 0
	// A visible window may still be behind another app. Raise it once
	// without changing its position, activating it or making it topmost.
	wasVisible := d.visible
	if !d.prepareShow() {
		return
	}
	const flags = 0x0001 | 0x0002 | 0x0010 | 0x0040 | 0x0200 // NOSIZE | NOMOVE | NOACTIVATE | SHOWWINDOW | NOOWNERZORDER
	ok, _, _ := trayUser.NewProc("SetWindowPos").Call(d.window, 0, 0, 0, 0, 0, flags)
	if ok == 0 {
		d.visible = wasVisible
	}
}

func (d *dashboard) show() {
	d.shell.wakePanel.cancel()
	if !d.prepareShow() {
		return
	}
	trayUser.NewProc("ShowWindow").Call(d.window, 5)
	trayUser.NewProc("SetForegroundWindow").Call(d.window)
	trayUser.NewProc("SetFocus").Call(d.window)
}

// Only a direct selection from the tray shows the panel. All other guide
// navigation updates the existing window in place, without a modal dialog.
func (d *dashboard) showGuide() {
	d.tab, d.focus, d.hover, d.down = tabGuide, 0, 0, 0
	d.show()
}

// Only invoked by the user selecting Updates from the tray. Changes to
// background download status only redraw an already visible dashboard.
func (d *dashboard) showUpdates() {
	d.tab, d.focus, d.hover, d.down = tabUpdates, 0, 0, 0
	d.show()
}

func (d *dashboard) hide() {
	d.shell.wakePanel.cancel()
	if d.tab == tabGuide || d.tab == tabUpdates {
		d.tab = tabOverview
	}
	d.visible = false
	d.down, d.hover, d.focus = 0, 0, 0
	trayUser.NewProc("ShowWindow").Call(d.window, 0)
}
func (d *dashboard) update(s displayState) {
	if !d.visible {
		return
	}
	// Download and Cancel share a command ID. Clear keyboard focus if
	// the action changes, so a second Enter cannot undo the first.
	if d.tab == tabUpdates && d.focus == installUpdatesID && d.state.Updates.Ready != s.Updates.Ready {
		d.focus = tabUpdates
	}
	s.ShowBands = d.state.ShowBands && s.canShowBands() && s.Stats.Session == d.state.Stats.Session
	d.state = s
	caption := appTitle + "   ·   " + s.caption()
	if caption != d.lastCaption {
		d.lastCaption = caption
		setCaption.Call(d.window, uintptr(unsafe.Pointer(trayString(caption))))
	}
	d.refresh()
}
func (d *dashboard) refresh() {
	if !d.visible {
		return
	}
	d.scene = makePanel(d.state, d.tab, d.focus, d.hover)
	trayUser.NewProc("InvalidateRect").Call(d.window, 0, 0)
}
func (d *dashboard) paint(h uintptr) {
	var ps paintData
	dc, _, _ := trayUser.NewProc("BeginPaint").Call(h, uintptr(unsafe.Pointer(&ps)))
	if dc == 0 {
		return
	}
	defer trayUser.NewProc("EndPaint").Call(h, uintptr(unsafe.Pointer(&ps)))
	w, ht := d.width, d.height
	if !d.visible || w < 1 || ht < 1 || w > 8192 || ht > 8192 {
		return
	}
	mem, _, _ := gdi.NewProc("CreateCompatibleDC").Call(dc)
	if mem == 0 {
		return
	}
	defer gdi.NewProc("DeleteDC").Call(mem)
	bmp, _, _ := gdi.NewProc("CreateCompatibleBitmap").Call(dc, uintptr(w), uintptr(ht))
	if bmp == 0 {
		return
	}
	defer deleteObj.Call(bmp)
	old, _, _ := selectObj.Call(mem, bmp)
	defer selectObj.Call(mem, old)
	buf := d.scene.background(w, ht)
	bi := bmpHeader{Size: 40, Width: int32(w), Height: -int32(ht), Planes: 1, Bits: 32}
	gdi.NewProc("SetDIBitsToDevice").Call(mem, 0, 0, uintptr(w), uintptr(ht), 0, 0, 0, uintptr(ht), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&bi)), 0)
	gdi.NewProc("SetBkMode").Call(mem, 1)
	fonts := map[[2]int]uintptr{}
	face := trayString("Segoe UI")
	create := gdi.NewProc("CreateFontW")
	for _, l := range d.scene.Labels {
		sz := (l.Size*w + panelWidth/2) / panelWidth
		key := [2]int{sz, l.Weight}
		f := fonts[key]
		if f == 0 {
			f, _, _ = create.Call(uintptr(-sz), 0, 0, 0, uintptr(l.Weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(face)))
			fonts[key] = f
		}
		prev, _, _ := selectObj.Call(mem, f)
		c := l.Colour
		setText.Call(mem, uintptr(((c>>16)&255)|(c&0xff00)|((c&255)<<16)))
		r := winRect{int32(l.X * w / panelWidth), int32(l.Y * ht / panelHeight), int32((l.X + l.W) * w / panelWidth), int32((l.Y + l.H) * ht / panelHeight)}
		flags := uintptr(0x0800 | 0x8000) // DT_NOPREFIX | DT_END_ELLIPSIS
		if l.Align == wrap {
			flags |= 0x10
		} else {
			flags |= 0x24 | uintptr(l.Align)
		}
		text := trayString(l.Text)
		winDraw.Call(mem, uintptr(unsafe.Pointer(text)), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
		selectObj.Call(mem, prev)
	}
	for _, f := range fonts {
		if f != 0 {
			deleteObj.Call(f)
		}
	}
	gdi.NewProc("BitBlt").Call(dc, 0, 0, uintptr(w), uintptr(ht), mem, 0, 0, 0x00cc0020)
}
func (d *dashboard) at(l uintptr) int {
	if d.width < 1 || d.height < 1 {
		return 0
	}
	x, y := int(int16(l)), int(int16(l>>16))
	if x < 0 || y < 0 {
		return 0
	}
	return d.scene.hit(x*panelWidth/d.width, y*panelHeight/d.height)
}
func (d *dashboard) invoke(id int) {
	if id == 0 || !d.visible || d.shell.closing {
		return
	}
	for _, action := range d.scene.Actions {
		if action.ID == id {
			switch id {
			case tabOverview, tabControls, tabGuide, tabUpdates, 5, guideBack:
				d.tab = targetTab(id)
				d.hover = 0
				if d.focus != 0 {
					d.focus = d.tab
				}
				d.refresh()
			case temperatureViewID:
				if d.state.canShowBands() {
					d.state.ShowBands = !d.state.ShowBands
					d.hover = 0
					d.refresh()
				}
			case learnID, returnDefaultID:
				d.tab, d.focus, d.hover = tabOverview, 0, 0
				d.shell.event("command", id)
				d.refresh()
			case 99:
				if ok, _, _ := trayPost.Call(d.shell.hwnd, 0x10, 0, 0); ok != 0 {
					d.shell.userExit = true
				}
			default:
				d.shell.event("command", id)
			}
			return
		}
	}
}

func (d *dashboard) proc(h, msg, w, l uintptr) uintptr {
	switch uint32(msg) {
	case 0x10: // WM_CLOSE hides the window. Exit belongs to the tray owner.
		d.hide()
		return 0
	case 0x112:
		if w&0xfff0 == 0xf020 {
			d.hide()
			return 0
		}
	case 0x5:
		d.width, d.height = int(uint16(l)), int(uint16(l>>16))
		d.refresh()
		return 0
	case 0x2e0: // WM_DPICHANGED
		// Use the new scale next time it is shown. Apply the suggested rect
		// immediately when the user drags this surface to another display.
		if d.visible && l != 0 {
			applyDPIBounds(h, l, w&65535)
		}
		return 0
	case 0x0f:
		d.paint(h)
		return 0
	case 0x14:
		return 1
	case 0x200:
		if !d.tracking {
			tr := struct {
				Size, Flags uint32
				Window      uintptr
				HoverTime   uint32
			}{Flags: 2, Window: h}
			tr.Size = uint32(unsafe.Sizeof(tr))
			ok, _, _ := trayUser.NewProc("TrackMouseEvent").Call(uintptr(unsafe.Pointer(&tr)))
			d.tracking = ok != 0
		}
		if id := d.at(l); d.hover != id {
			d.hover = id
			d.refresh()
		}
		cursor := uintptr(32512)
		if d.hover != 0 && d.hover < tileHover {
			cursor = 32649
		}
		hcur, _, _ := trayUser.NewProc("LoadCursorW").Call(0, cursor)
		trayUser.NewProc("SetCursor").Call(hcur)
		return 0
	case 0x2a3:
		d.tracking = false
		d.hover = 0
		d.refresh()
		return 0
	case 0xa1: // WM_NCLBUTTONDOWN
		d.shell.wakePanel.cancel()
	case 0x201:
		d.shell.wakePanel.cancel()
		d.down = d.at(l)
		if d.down >= tileHover {
			d.down = 0
		}
		d.focus = 0
		d.refresh()
		if d.down != 0 {
			trayUser.NewProc("SetCapture").Call(h)
		}
		return 0
	case 0x202:
		id := d.down
		d.down = 0
		if id != 0 {
			trayUser.NewProc("ReleaseCapture").Call()
		}
		if id == d.at(l) {
			d.invoke(id)
		}
		return 0
	case 0x215:
		d.down = 0
		return 0
	case 0x100:
		d.shell.wakePanel.cancel()
		if l&(1<<30) != 0 && w != 9 {
			return 0
		}
		switch w {
		case 27:
			if d.tab == tabGuide || d.tab == tabUpdates {
				d.invoke(tabOverview)
			} else {
				d.hide()
			}
		case 0x70: // F1
			d.focus = tabGuide
			d.invoke(tabGuide)
		case 9:
			key, _, _ := trayUser.NewProc("GetKeyState").Call(16)
			d.focus = d.scene.next(d.focus, key&0x8000 != 0)
			d.refresh()
		case 32, 13:
			d.invoke(d.focus)
		case 0x25, 0x27:
			d.focus = adjacentTab(d.tab, w == 0x25)
			d.invoke(d.focus)
		}
		return 0
	}
	r, _, _ := trayDefault.Call(h, msg, w, l)
	return r
}

// Copy a system-owned RECT supplied by WM_DPICHANGED without retaining it.
func applyDPIBounds(h, src, dpi uintptr) {
	var area winRect
	trayKernel.NewProc("RtlMoveMemory").Call(uintptr(unsafe.Pointer(&area)), src, unsafe.Sizeof(area))
	mon, _, _ := trayUser.NewProc("MonitorFromRect").Call(uintptr(unsafe.Pointer(&area)), 2)
	info := monitorInfo{}
	info.Size = uint32(unsafe.Sizeof(info))
	ok, _, _ := trayUser.NewProc("GetMonitorInfoW").Call(mon, uintptr(unsafe.Pointer(&info)))
	if ok == 0 || dpi == 0 {
		return
	}
	w, ht := fitWindow(info.Work, dpi)
	x := max(int(info.Work.Left), min(int(info.Work.Right)-w, int(area.Left)))
	y := max(int(info.Work.Top), min(int(info.Work.Bottom)-ht, int(area.Top)))
	trayUser.NewProc("SetWindowPos").Call(h, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(ht), 0x14)
}

func fitWindow(work winRect, dpi uintptr) (int, int) {
	frame := winRect{}
	adjustDPI.Call(uintptr(unsafe.Pointer(&frame)), windowStyle, 0, 0, dpi)
	roomW, roomH := int(work.Right-work.Left-32), int(work.Bottom-work.Top-32)
	borderW, borderH := int(frame.Right-frame.Left), int(frame.Bottom-frame.Top)
	width := max(1, min(panelWidth*int(dpi)/96, roomW-borderW, (roomH-borderH)*panelWidth/panelHeight))
	w, h := width+borderW, width*panelHeight/panelWidth+borderH
	return w, h
}
