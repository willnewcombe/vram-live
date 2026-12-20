package main

import (
	"fmt"
	"math"
	"strings"
)

// Layout uses 96-DPI device-independent pixels. A small display list keeps
// the renderer, keyboard targets and pointer hit tests on the same geometry.
const (
	panelWidth  = 524
	panelHeight = 610
	tabOverview = 101
	tabControls = 102
	tileHover   = 1000

	ink    = 0xf0f5fc
	muted  = 0x9eafc6
	dim    = 0x7489a4
	mint   = 0x54e5c2
	blue   = 0x72b8ff
	amber  = 0xffc66b
	coral  = 0xff8386
	canvas = 0x0c1220
	card   = 0x141f30
	stroke = 0x253449
	soft   = 0x1f2e43
	left   = 0
	centre = 1
	right  = 2
	wrap   = 4
)

type rect struct{ X, Y, W, H int }

func (r rect) contains(x, y int) bool { return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H }

type shape struct {
	rect
	Radius, Colour int
}
type label struct {
	rect
	Size, Weight, Colour, Align int
	Text                        string
}
type action struct {
	rect
	ID int
}
type panel struct {
	Shapes       []shape
	Labels       []label
	Actions      []action
	focus, hover int
	hasMap       bool
}

func (p *panel) box(x, y, w, h, r, c int) { p.Shapes = append(p.Shapes, shape{rect{x, y, w, h}, r, c}) }
func (p *panel) text(x, y, w, h, sz, weight, c, align int, t string) {
	p.Labels = append(p.Labels, label{rect{x, y, w, h}, sz, weight, c, align, t})
}
func (p *panel) dot(x, y, diam, c int) { p.box(x, y, diam, diam, diam/2, c) }
func (p *panel) hit(x, y int) int {
	if p.hasMap && x >= 38 && x < 38+14*32 && y >= 368 && y < 368+16*4 {
		return tileHover + ((y-368)/16)*32 + (x-38)/14
	}
	for _, a := range p.Actions {
		if a.contains(x, y) {
			return a.ID
		}
	}
	return 0
}
func (p *panel) next(id int, backwards bool) int {
	n := len(p.Actions)
	if n == 0 {
		return 0
	}
	for i, a := range p.Actions {
		if a.ID == id {
			if backwards {
				return p.Actions[(i+n-1)%n].ID
			}
			return p.Actions[(i+1)%n].ID
		}
	}
	if backwards {
		return p.Actions[n-1].ID
	}
	return p.Actions[0].ID
}
func (p *panel) target(id, x, y, w, h int) {
	p.Actions = append(p.Actions, action{rect{x, y, w, h}, id})
	if id == p.focus {
		p.box(x-3, y-3, w+6, h+6, 12, ink)
		p.box(x-1, y-1, w+2, h+2, 10, canvas)
	}
}
func (p *panel) button(id, x, y, w int, name string, on, primary bool) {
	fg, bg := ink, soft
	if !on {
		fg, bg = dim, 0x152031
	} else {
		p.target(id, x, y, w, 41)
		if primary {
			fg, bg = 0x08231f, mint
			if id == p.hover {
				bg = 0x80f6da
			}
		} else if id == p.hover {
			bg = 0x304864
		}
	}
	p.box(x, y, w, 41, 9, bg)
	p.text(x+3, y, w-6, 41, 14, 600, fg, centre, name)
}

func (p *panel) ring(x, y, accent int, number, unit string, progress int) {
	// Dashed perimeter communicates sweep count, never a health score.
	for j := 0; j < 68; j++ {
		theta := 2 * math.Pi * float64(j) / 68
		c := accent
		if j >= progress {
			c = 0x324559
		}
		for radius := 44; radius <= 48; radius += 2 {
			xx := x + int(math.Round(float64(radius)*math.Sin(theta)))
			yy := y - int(math.Round(float64(radius)*math.Cos(theta)))
			p.dot(xx-1, yy-1, 3, c)
		}
	}
	if number == "" {
		p.text(x-42, y-20, 84, 40, 30, 600, accent, centre, "· · ·")
	} else {
		p.text(x-40, y-32, 80, 39, 29, 600, ink, centre, number)
		p.text(x-40, y+5, 80, 20, 12, 500, muted, centre, unit)
	}
}
func makePanel(d displayState, controls bool, focus, hover int) panel {
	p := panel{focus: focus, hover: hover}
	p.box(0, 0, panelWidth, panelHeight, 0, canvas)
	p.box(20, 52, 484, 1, 0, stroke)
	for i, title := range []string{"Overview", "Controls"} {
		id, x := tabOverview+i, 20+106*i
		p.target(id, x, 9, 96, 38)
		fc := muted
		if id == p.hover {
			p.box(x, 9, 96, 38, 10, soft)
		}
		if (i == 1) == controls {
			p.box(x+4, 50, 88, 3, 1, mint)
			fc = ink
		}
		p.text(x, 9, 96, 38, 15, 600, fc, centre, title)
	}
	p.text(242, 10, 261, 35, 13, 500, muted, right, "GeForce RTX 3090 Ti    /    24 GB")
	if controls {
		p.controls(d)
	} else {
		p.overview(d)
	}
	return p
}
func (p *panel) overview(d displayState) {
	a := d.Stats
	st, body, number, unit := d.hero()
	accent := map[string]int{"teal": mint, "red": coral, "amber": amber, "blue": blue, "gray": muted}[st.colour]
	tint := map[string]int{"teal": 0x112d31, "red": 0x321e28, "amber": 0x2a2526, "blue": 0x132941, "gray": card}[st.colour]
	p.box(20, 70, 484, 141, 16, tint)
	p.dot(41, 91, 8, accent)
	p.text(56, 84, 299, 22, 12, 700, accent, left, st.eyebrow)
	p.text(40, 107, 327, 36, 24, 600, ink, left, st.heading)
	p.text(41, 147, 321, 56, 14, 400, 0xcbd7e7, wrap, body)
	progress := 68
	if d.Status.code == "scan" && a.Sweep > 0 {
		progress = a.Sweep
	}
	if d.Status.code == "failed" {
		number, unit = "!", "Stopped"
	}
	if d.paused() || d.Status.code == "sleep" {
		number, unit = "II", "Offline"
	}
	p.ring(434, 140, accent, number, unit, progress)

	temp := func(t int) string {
		if t <= 0 {
			return "N/A"
		}
		return fmt.Sprintf("%d °C", t)
	}
	free := "N/A"
	if a.FreeMiB > 0 {
		free = fmt.Sprintf("%.1f GiB", float64(a.FreeMiB)/1024)
	}
	for i, item := range []struct{ name, value string }{{"GPU core", temp(a.CoreC)}, {"Memory temp", temp(a.MemoryC)}, {"Free VRAM", free}} {
		x := 20 + i*165
		p.box(x, 223, 154, 85, 12, card)
		p.text(x+16, 234, 130, 21, 13, 500, muted, left, item.name)
		c := ink
		if item.value == "N/A" {
			c = dim
		}
		p.text(x+15, 256, 132, 36, 23, 600, c, left, item.value)
	}
	if d.Samples > 1 {
		for j := max(0, d.Samples-22); j < d.Samples; j++ {
			h := max(2, min(32, (d.History[j]-25)*32/55))
			p.box(161-2*(d.Samples-j), 290-h, 1, h, 0, 0x42c9b0)
		}
	}
	p.box(20, 321, 484, 161, 14, card)
	p.text(39, 333, 205, 24, 16, 600, ink, left, "Held buffers")
	hasMap := a.HeldMiB > 0 && len(a.Tiles) == heldBlocks
	caption := "No active map"
	if hasMap {
		caption = "128 buffers  ×  16 MiB"
		p.hasMap = true
		if i := p.hover - tileHover; i >= 0 && i < heldBlocks {
			role := map[byte]string{'m': "Main pattern", 's': "Second pattern", 'x': "Extra error", '.': "Reserved"}
			caption = fmt.Sprintf("Buffer %d  ·  %s", a.First+i, role[a.Tiles[i]])
		}
	}
	p.text(255, 333, 229, 24, 13, 400, muted, right, caption)
	for i := 0; i < heldBlocks; i++ {
		c := 0x1e2b3f
		if hasMap {
			switch a.Tiles[i] {
			case 'm':
				c = mint
			case 's':
				c = blue
			case 'x':
				c = amber
			default:
				c = 0x3b506a
			}
		}
		x, y := 39+14*(i%32), 369+16*(i/32)
		if hasMap && p.hover == tileHover+i {
			p.box(x-1, y-1, 13, 15, 3, ink)
			p.box(x+1, y+1, 9, 11, 2, c)
		} else {
			p.box(x, y, 11, 13, 3, c)
		}
	}
	if hasMap {
		for i, group := range []struct {
			name   string
			colour int
		}{{"Main", mint}, {"Second", blue}, {"Extra", amber}, {"Reserve", 0x526880}} {
			x := 40 + i*115
			p.box(x, 449, 9, 9, 2, group.colour)
			p.text(x+15, 441, 95, 24, 13, 400, muted, left, fmt.Sprintf("%s  %d", group.name, strings.Count(a.Tiles, []string{"m", "s", "x", "."}[i])))
		}
	} else {
		message := "Discovery will fill in the map."
		if d.Status.code == "failed" || d.paused() || d.Status.code == "sleep" {
			message = "No buffers are being monitored."
		}
		p.text(40, 440, 440, 24, 13, 400, muted, left, message)
	}
	status := "No reading yet"
	if a.LastProbe != "" {
		status = "Last probe   " + a.LastProbe
	}
	if d.Status.code == "failed" {
		status = "Check the results folder"
		if d.Report {
			status = "Review the session report"
		}
	}
	p.text(22, 491, 254, 27, 13, 500, muted, left, status)
	p.text(269, 491, 233, 27, 13, 500, muted, right, countLabel(a.Pairs, "full check")+"    /    "+countLabel(a.Probes, "probe"))
	pause := "Pause & release"
	if a.HeldMiB == 0 {
		pause = "Pause"
	}
	if d.paused() {
		pause = "Resume scan"
	}
	p.button(1, 20, 530, 154, pause, d.CanPause, d.paused())
	p.button(2, 185, 530, 154, "Rescan when idle", d.CanRescan, d.Status.code == "failed")
	p.button(8, 350, 530, 154, "View report", d.Report, !d.paused() && d.Status.code != "failed")
	p.text(18, 575, 488, 30, 12, 400, muted, centre, "Experimental   ·   Physical pages can move. Stop if you see glitches.")
}
func countLabel(n int, label string) string {
	if n != 1 {
		label += "s"
	}
	return fmt.Sprintf("%d %s", n, label)
}
func (p *panel) controls(d displayState) {
	a := d.Stats
	p.text(21, 66, 450, 32, 19, 600, ink, left, "Session")
	p.box(20, 105, 484, 77, 12, card)
	values := []string{"N/A", "N/A", "N/A"}
	if a.Total > 0 {
		values = []string{fmt.Sprintf("%d / %d", a.Primary, a.Total), fmt.Sprint(a.Secondary), fmt.Sprint(a.Unexpected)}
	}
	for i, t := range []string{"Main matched", "Second seen", "Extra peak"} {
		x := 38 + i*160
		p.text(x, 114, 141, 22, 13, 500, muted, left, t)
		p.text(x, 134, 141, 36, 21, 600, ink, left, values[i])
	}
	p.text(22, 185, 484, 28, 13, 400, muted, left, "Counts use 1 MiB regions. Extra shows the peak inside this hold.")
	p.text(22, 225, 414, 29, 19, 600, ink, left, "Automation")
	p.box(20, 266, 484, 114, 12, card)
	p.text(38, 273, 355, 25, 15, 600, ink, left, "Start at Windows sign-in")
	p.text(38, 298, 367, 19, 13, 400, muted, left, "Turn off before moving or deleting the app.")
	p.target(4, 414, 277, 73, 37)
	bg, fg, s := soft, muted, "Off"
	if d.SignIn {
		bg, fg, s = mint, 0x0d2733, "On"
	}
	if p.hover == 4 && !d.SignIn {
		bg = 0x304864
	}
	p.box(414, 277, 73, 37, 10, bg)
	p.text(414, 277, 73, 37, 14, 600, fg, centre, s)
	p.box(38, 322, 448, 1, 0, stroke)
	p.text(38, 328, 354, 23, 15, 600, ink, left, "Rescan after wake")
	p.text(38, 350, 405, 21, 13, 400, muted, left, "Waits for an idle GPU. A manual pause persists.")
	wake := "Auto"
	if d.paused() {
		wake = "Paused"
	}
	p.text(395, 327, 87, 23, 14, 600, muted, right, wake)

	p.text(21, 395, 455, 29, 19, 600, ink, left, "Tools")
	p.text(22, 425, 475, 24, 13, 400, muted, left, "The optional test reuses this hold. Close games and OCCT first.")
	p.button(6, 20, 461, 236, "Run 60-minute check", d.CanCheck, false)
	p.button(3, 268, 461, 236, "Open results folder", true, false)
	p.button(5, 20, 514, 236, "Status guide", true, false)
	p.button(99, 268, 514, 236, "Exit & release memory", true, false)
	p.text(18, 566, 488, 32, 13, 400, muted, centre, "Closing this window keeps VRAM Live running in the tray.")
}
