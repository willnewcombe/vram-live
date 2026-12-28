package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/willnewcombe/vram-live/internal/worker"
)

// Layout uses 96-DPI device-independent pixels. A small display list keeps
// the renderer, keyboard targets and pointer hit tests on the same geometry.
const (
	panelWidth   = 524
	panelHeight  = 610
	tabOverview  = 101
	tabControls  = 102
	tabGuide     = 103
	tabUpdates   = 104
	guideBack    = 105
	toggleWakeID = 19
	tileHover    = 1000
	mapX         = 38
	mapY         = 368
	mapColumns   = 32
	mapPitchX    = 14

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
	tileCount    int
}

func (p *panel) box(x, y, w, h, r, c int) { p.Shapes = append(p.Shapes, shape{rect{x, y, w, h}, r, c}) }
func (p *panel) text(x, y, w, h, sz, weight, c, align int, t string) {
	p.Labels = append(p.Labels, label{rect{x, y, w, h}, sz, weight, c, align, t})
}
func (p *panel) dot(x, y, diam, c int) { p.box(x, y, diam, diam, diam/2, c) }

// Five rows fit the expanded hold in the same card. Ordinary holds and
// learned selections keep their original spacing and pointer targets.
func (p *panel) mapPitchY() int {
	if p.tileCount > worker.HeldBlocks {
		return 13
	}
	return 16
}

func (p *panel) hit(x, y int) int {
	if p.hasMap && x >= mapX && x < mapX+mapPitchX*mapColumns && y >= mapY {
		if i := ((y-mapY)/p.mapPitchY())*mapColumns + (x-mapX)/mapPitchX; i < p.tileCount {
			return tileHover + i
		}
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
	// The scan arc tracks overall progress, never a health score.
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
func targetTab(id int) int {
	switch id {
	case tabGuide, 5:
		return tabGuide
	case tabControls:
		return tabControls
	case tabUpdates:
		return tabUpdates
	default:
		return tabOverview
	}
}

func adjacentTab(tab int, backwards bool) int {
	if backwards {
		if tab == tabOverview {
			return tabUpdates
		}
		return tab - 1
	}
	if tab == tabUpdates {
		return tabOverview
	}
	return tab + 1
}

func makePanel(d displayState, tab, focus, hover int) panel {
	p := panel{focus: focus, hover: hover}
	p.box(0, 0, panelWidth, panelHeight, 0, canvas)
	p.box(20, 52, 484, 1, 0, stroke)
	highlight := mint
	if d.scanOnly() {
		highlight = blue
	}
	x := 20
	for i, item := range [...]struct {
		title string
		width int
	}{{"Overview", 78}, {"Controls", 72}, {"Status guide", 98}, {"Updates", 80}} {
		id, width := tabOverview+i, item.width
		p.target(id, x, 9, width, 38)
		fc := muted
		if id == p.hover {
			p.box(x, 9, width, 38, 10, soft)
		}
		if id == tab {
			p.box(x+4, 50, width-8, 3, 1, highlight)
			fc = ink
		}
		p.text(x, 9, width, 38, 14, 600, fc, centre, item.title)
		if id == tabUpdates && tab != id && d.Updates.badge() {
			p.dot(x+width-8, 14, 6, blue)
		}
		x += width + 6
	}
	if d.Status.code == "heat-pause" {
		p.text(x, 10, 504-x, 35, 13, 600, amber, right, "Stop GPU work")
	} else if d.Hot && d.Status.code != "cooling" {
		p.text(x, 10, 504-x, 35, 13, 600, amber, right, "Hot  ·  Stop GPU work")
	} else {
		model := d.Stats.Model
		if model == "" {
			model = "GPU not identified"
		}
		p.text(x, 10, 504-x, 35, 13, 500, muted, right, model)
	}
	switch tab {
	case tabControls:
		p.controls(d)
	case tabGuide:
		p.guide(d)
	case tabUpdates:
		p.updates(d.Updates)
	default:
		p.overview(d)
	}
	return p
}

func statePalette(colour string) (accent, tint int) {
	switch colour {
	case "teal":
		return mint, 0x112d31
	case "red":
		return coral, 0x321e28
	case "amber":
		return amber, 0x2a2526
	case "blue":
		return blue, 0x132941
	default:
		return muted, card
	}
}

func (p *panel) overview(d displayState) {
	a := d.Stats
	st, body, number, unit := d.hero()
	accent, tint := statePalette(st.colour)
	p.box(20, 70, 484, 141, 16, tint)
	p.dot(41, 91, 8, accent)
	p.text(56, 84, 299, 22, 12, 700, accent, left, st.eyebrow)
	p.text(40, 107, 327, 36, 24, 600, ink, left, st.heading)
	p.text(41, 145, 328, 59, 14, 400, 0xcbd7e7, wrap, body)
	progress := 68
	if d.showProgress() {
		progress = d.Progress.percent * 68 / 100
		if d.Status.code == "wait" {
			progress = a.IdleChecks * 68 / worker.IdleReadings
			if !a.Idle.DesktopBusy && a.Idle.LoadPercent >= worker.IdleLoadLimit {
				progress = a.Idle.LoadPercent * 68 / 100
			}
		} else if d.Progress.wake {
			progress = 68 - d.Progress.seconds*68/int(wakeDelay/time.Second)
		}
	}
	p.ring(434, 140, accent, number, unit, progress)
	if d.showProgress() {
		p.progressCard(d)
		p.progressFooter(d)
		if d.scanOnly() {
			p.diagnosticActions(d)
		} else {
			p.holdActions(d)
		}
		return
	}
	if d.scanOnly() {
		p.diagnosticOverview(d)
		return
	}
	p.readings(d, 223)
	p.box(20, 321, 484, 161, 14, card)
	if d.Status.code == "failed" && d.CanLearn && !a.Learning {
		p.text(39, 334, 444, 27, 16, 600, ink, left, "Why the reservation stopped")
		p.text(39, 368, 444, 44, 14, 400, muted, wrap, "The errors did not fit the original pattern and its margins. No memory is held. Keep games closed.")
		p.box(39, 418, 445, 1, 0, stroke)
		p.text(39, 427, 444, 48, 13, 400, muted, wrap, "Open Discovery summary in the report to see the evidence. Learn & hold starts a separate scan from scratch.")
	} else if d.ShowBands && d.canShowBands() {
		p.bandChart(a)
	} else if a.Learning && a.HeldMiB > 0 && len(a.Tiles) > 0 && len(a.Tiles) <= worker.HeldBlocks && a.HeldMiB == len(a.Tiles)*16 {
		p.learningMap(a)
	} else {
		p.holdMap(d)
	}
	p.overviewActions(d)
}

func (p *panel) holdMap(d displayState) {
	a := d.Stats
	title := "Held buffers"
	hasMap := a.OriginalHoldSize() && len(a.Tiles)*16 == a.HeldMiB && d.Status.code != "cooling"
	caption := "No active map"
	if hasMap {
		p.hasMap, p.tileCount = true, len(a.Tiles)
		caption = fmt.Sprintf("%d buffers  ×  16 MiB", p.tileCount)
		if i := p.hover - tileHover; i >= 0 && i < p.tileCount {
			role := map[byte]string{'m': "Main pattern", 's': "Second pattern", 'x': "Extra error", '.': "Reserved"}
			caption = fmt.Sprintf("Buffer %d  ·  %s", a.First+i, role[a.Tiles[i]])
		}
	}
	if d.canShowBands() {
		if hasMap && p.hover >= tileHover && p.hover < tileHover+p.tileCount {
			title = caption
		} else {
			if p.tileCount > worker.HeldBlocks {
				title = fmt.Sprintf("%d held buffers", p.tileCount)
			}
			if a.Total > 0 {
				p.text(184, 333, 165, 24, 13, 500, muted, right, fmt.Sprintf("%d / %d main regions", a.Primary, a.Total))
			}
		}
		p.viewSwitch("Faults by °C")
	} else {
		p.text(255, 333, 229, 24, 13, 400, muted, right, caption)
	}
	p.text(39, 333, 309, 24, 16, 600, ink, left, title)
	for i := 0; i < max(worker.HeldBlocks, p.tileCount); i++ {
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
		p.tile(i, c, hasMap && p.hover == tileHover+i)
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
		message := "The scan will fill in the map."
		switch d.Status.code {
		case "cooling":
			message = "Stop GPU work. Recovery waits for a cool, idle GPU."
		case "failed", "paused", "sleep":
			message = "No buffers are being monitored."
		}
		p.text(40, 440, 440, 24, 13, 400, muted, left, message)
	}
}
func (p *panel) tile(i, colour int, hover bool) {
	pitch := p.mapPitchY()
	x, y := mapX+1+mapPitchX*(i%mapColumns), mapY+1+pitch*(i/mapColumns)
	if hover {
		p.box(x-1, y-1, mapPitchX-1, pitch-1, 3, ink)
		p.box(x+1, y+1, mapPitchX-5, pitch-5, 2, colour)
	} else {
		p.box(x, y, mapPitchX-3, pitch-3, 3, colour)
	}
}

func (p *panel) overviewActions(d displayState) {
	a := d.Stats
	if monitoring(d.Status.code) && a.HeldMiB > 0 && a.Pairs > 0 {
		p.monitoringFooter(d)
		return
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
	if d.Status.code == "paused" {
		name := "Normal scan"
		if a.Learning {
			name = "Learn & hold"
		}
		detail := name + "    ·    2 rounds of 68 sweeps"
		if a.Learning && a.Model != "RTX 3090 Ti" {
			detail = "Learn & hold    ·    Up to two rounds of 68 sweeps"
		}
		p.text(22, 491, 480, 27, 13, 500, muted, left, detail)
	} else if d.Status.code == "heat-pause" {
		p.text(22, 491, 480, 27, 13, 600, amber, left, fmt.Sprintf("Hold releases at %d °C core or %d °C memory if available.", worker.HoldLimitC, worker.MemoryLimitC))
	} else if d.Status.code == "cooling" && d.LastStop != "" {
		p.text(22, 491, 480, 27, 13, 600, coral, left, d.LastStop)
	} else {
		p.text(22, 491, 246, 27, 13, 500, muted, left, status)
		p.text(269, 491, 233, 27, 13, 500, muted, right, worker.CountLabel(a.Pairs, "full check")+"    /    "+worker.CountLabel(a.Probes, "probe"))
	}
	p.holdActions(d)
}
func (p *panel) holdActions(d displayState) {
	a := d.Stats
	pause := "Pause & release"
	if a.HeldMiB == 0 {
		pause = "Pause"
	}
	if d.paused() {
		pause = "Resume scan"
	}
	if d.CanLearn && d.Status.code == "failed" {
		p.button(learnID, 20, 530, 154, "Learn & hold", true, false)
	} else if a.Learning && d.Status.code == "failed" {
		p.button(returnDefaultID, 20, 530, 154, returnLabel(d.Stats.Model), d.CanReturn, false)
	} else {
		p.button(1, 20, 530, 154, pause, d.CanPause, d.paused())
	}
	p.button(2, 185, 530, 154, "Rescan when idle", d.CanRescan, d.Status.code == "failed")
	p.button(8, 350, 530, 154, "View report", d.Report, !d.paused() && d.Status.code != "failed")
	if d.Stats.HeatPaused || d.Status.code == "heat-pause" {
		p.text(18, 575, 488, 30, 12, 600, amber, centre, fmt.Sprintf("Hold releases at %d °C core or %d °C memory if available.", worker.HoldLimitC, worker.MemoryLimitC))
	} else {
		p.text(18, 575, 488, 30, 12, 400, muted, centre, "Experimental   ·   Stability isn’t guaranteed. Stop if you see glitches.")
	}
}

func readingColour(t, warning, limit, normal int) int {
	switch {
	case t >= limit:
		return coral
	case t >= warning:
		return amber
	case t <= 0:
		return dim
	default:
		return normal
	}
}

func (p *panel) readings(d displayState, y int) {
	a := d.Stats
	coreLimit := worker.CoreLimitC
	if monitoring(d.Status.code) {
		coreLimit = worker.HoldLimitC
	}
	temp := func(t int) string {
		if t <= 0 {
			return "N/A"
		}
		return fmt.Sprintf("%d °C", t)
	}
	free, freeColour := "N/A", dim
	if a.FreeMiB > 0 {
		free, freeColour = fmt.Sprintf("%.1f GiB", float64(a.FreeMiB)/1024), ink
	}
	memoryNote := fmt.Sprintf("Limit %d °C", worker.MemoryLimitC)
	if a.MemoryC <= 0 {
		memoryNote = "No sensor reading"
	}
	for i, item := range []struct {
		name, value, note string
		colour            int
	}{
		{"GPU core", temp(a.CoreC), "", readingColour(a.CoreC, worker.CoreWarningC, coreLimit, ink)},
		{"Memory temp", temp(a.MemoryC), memoryNote, readingColour(a.MemoryC, worker.MemoryWarningC, worker.MemoryLimitC, ink)},
		{"Free VRAM", free, "CUDA estimate", freeColour},
	} {
		x := 20 + i*165
		p.box(x, y, 154, 85, 12, card)
		nameWidth := 130
		if i == 0 {
			nameWidth = 62 // Leave room for the peak reading.
		}
		p.text(x+12, y+6, nameWidth, 19, 13, 500, muted, left, item.name)
		p.text(x+12, y+25, 132, 34, 22, 600, item.colour, left, item.value)
		if item.note != "" {
			p.text(x+12, y+59, 132, 20, 12, 400, muted, left, item.note)
		}
	}

	// Consecutive readings may be sampled at different rates during scans
	// and live holds. The peak refers only to the bars currently visible.
	n := max(0, min(d.Samples, len(d.History)))
	if n == 0 {
		p.text(32, y+59, 132, 20, 12, 400, muted, left, fmt.Sprintf("Limit %d °C", coreLimit))
		return
	}
	normal := mint
	if d.scanOnly() {
		normal = blue
	}
	peak := 0
	for j, t := range d.History[:n] {
		peak = max(peak, t)
		h := max(2, min(18, (t-30)*18/(coreLimit-30)))
		p.box(30+3*(len(d.History)-n+j), y+77-h, 2, h, 0, readingColour(t, worker.CoreWarningC, coreLimit, normal))
	}
	p.text(94, y+6, 68, 19, 12, 500, readingColour(peak, worker.CoreWarningC, coreLimit, muted), right, fmt.Sprintf("Peak %d°", peak))
}

func (p *panel) controls(d displayState) {
	if d.scanOnly() {
		p.diagnosticControls(d)
		return
	}
	if d.Stats.Learning {
		p.learningControls(d)
		return
	}
	if d.Stats.Model == "" {
		// Never advertise a startup toggle or optional tests before we
		// have identified a supported GPU, including after preflight fails.
		p.text(21, 66, 480, 32, 19, 600, ink, left, "GPU not identified")
		p.box(20, 105, 484, 100, 12, card)
		p.text(38, 122, 448, 66, 14, 400, ink, wrap, "Available controls depend on your GPU. Check Overview for progress or the reason the app stopped.")
		p.button(3, 20, 228, 236, "Open results folder", true, false)
		p.button(99, 268, 228, 236, "Exit VRAM Live", true, false)
		return
	}
	a := d.Stats
	p.text(21, 66, 105, 32, 19, 600, ink, left, "Session")
	p.text(128, 66, 375, 32, 13, 400, muted, right, "Closing this window keeps VRAM Live in the tray.")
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
	hint := d.StartupHint
	if hint == "" {
		hint = "Your choice carries over to new versions."
	}
	p.text(38, 298, 367, 19, 13, 400, muted, left, hint)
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
	hintWake := "Rescans still run in the tray when this is off."
	if d.paused() {
		hintWake = "A manual pause always stays paused after sleep."
	}
	p.wakeSwitch(d, 328, hintWake)

	p.text(21, 395, 455, 29, 19, 600, ink, left, "Tools")
	if d.CanLearn {
		p.text(22, 425, 475, 24, 13, 400, muted, left, "Learn & hold releases any hold and starts a new experimental scan.")
		p.button(learnID, 20, 461, 236, "Learn & hold", true, false)
		p.button(6, 268, 461, 236, "Run 60-minute check", d.CanCheck, false)
		p.button(3, 20, 514, 236, "Open results folder", true, false)
	} else {
		p.text(22, 425, 475, 24, 13, 400, muted, left, "The optional test reuses this hold. Close games and OCCT first.")
		p.button(6, 20, 461, 236, "Run 60-minute check", d.CanCheck, false)
		p.button(3, 268, 461, 236, "Open results folder", true, false)
		p.button(5, 20, 514, 236, "Status guide", true, false)
	}
	p.button(99, 268, 514, 236, "Exit & release memory", true, false)
	p.stopLimits(d)
}

func (p *panel) stopLimits(d displayState) {
	if d.LastStop != "" {
		p.box(20, 566, 484, 32, 8, 0x321e28)
		p.text(28, 566, 468, 32, 13, 600, coral, centre, "Last stop    "+d.LastStop)
	} else if !monitoring(d.Status.code) {
		p.text(18, 566, 488, 32, 13, 400, muted, centre, fmt.Sprintf("Scan limits    ·    GPU core %d °C    /    Memory %d °C", worker.CoreLimitC, worker.MemoryLimitC))
	} else {
		p.text(18, 566, 488, 32, 13, 400, muted, centre, fmt.Sprintf("Core %d °C pauses live checks    ·    Release at %d °C core or %d °C memory", worker.CoreLimitC, worker.HoldLimitC, worker.MemoryLimitC))
	}
}
