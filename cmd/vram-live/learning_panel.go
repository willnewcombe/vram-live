package main

import (
	"fmt"
	"strings"

	"github.com/willnewcombe/vram-live/internal/worker"
)

// A tile is one retained allocation, in discovery order. There may be gaps
// between groups. Display only a relative selection number, never an address.
func (p *panel) learningMap(a worker.Stats) {
	p.text(39, 333, 205, 24, 16, 600, ink, left, "Selected buffers")
	p.hasMap, p.tileCount = true, len(a.Tiles)
	caption := fmt.Sprintf("%d buffers  ×  16 MiB", len(a.Tiles))
	if i := p.hover - tileHover; i >= 0 && i < len(a.Tiles) {
		name := "Reserve"
		if a.Tiles[i] == 'm' {
			name = "Suspect"
		}
		caption = fmt.Sprintf("Selection %d  ·  %s", i+1, name)
	}
	p.text(255, 333, 229, 24, 13, 400, muted, right, caption)
	for i, b := range a.Tiles {
		c := 0x3b506a
		if b == 'm' {
			c = blue
		}
		p.tile(i, c, p.hover == tileHover+i)
	}
	p.box(40, 449, 9, 9, 2, blue)
	p.text(55, 441, 113, 24, 13, 400, muted, left, fmt.Sprintf("Suspect  %d", strings.Count(a.Tiles, "m")))
	p.box(170, 449, 9, 9, 2, 0x526880)
	p.text(185, 441, 120, 24, 13, 400, muted, left, fmt.Sprintf("Reserve  %d", strings.Count(a.Tiles, ".")))
	p.text(310, 441, 174, 24, 13, 400, muted, right, worker.CountLabel(a.Clusters, "group"))
}

func (p *panel) learningControls(d displayState) {
	a := d.Stats
	p.text(21, 66, 338, 32, 19, 600, ink, left, "Learn & hold")
	p.text(349, 66, 154, 32, 13, 500, blue, right, "This session only")
	p.box(20, 105, 484, 77, 12, card)
	values := []string{"N/A", "N/A", "N/A"}
	if a.Total > 0 && a.HeldMiB > 0 {
		values = []string{fmt.Sprintf("%d / %d", a.Primary, a.Total), fmt.Sprint(a.Faulty), fmt.Sprint(a.Clusters)}
	}
	for i, t := range []string{"Regions matched", "Suspect buffers", "Fault groups"} {
		x := 38 + i*160
		p.text(x, 114, 141, 22, 13, 500, muted, left, t)
		p.text(x, 134, 141, 36, 21, 600, ink, left, values[i])
	}
	p.text(22, 185, 484, 28, 13, 400, muted, left, "Each region is 1 MiB. Buffer numbers apply only to this scan.")
	p.box(20, 229, 484, 201, 12, card)
	p.wakeSwitch(d, 239, "Only an active hold restarts learning after sleep.")
	p.text(38, 286, 448, 24, 13, 400, muted, left, "If a scan stops or you pause it, start again manually.")
	p.box(38, 319, 448, 1, 0, stroke)
	title, help := "Back to the default scan", "Return to default releases memory and pauses. Choose Resume scan when ready. Your Windows sign-in setting stays unchanged."
	if a.Model != "RTX 3090 Ti" {
		title, help = "Prefer a one-off test?", "Scan only releases any hold and pauses. Resume to test without holding memory. Reopen VRAM Live to restore automatic learning."
	}
	p.text(38, 333, 444, 23, 15, 600, ink, left, title)
	p.text(38, 360, 444, 60, 14, 400, muted, wrap, help)
	p.button(returnDefaultID, 20, 461, 236, returnLabel(a.Model), d.CanReturn, false)
	p.button(3, 268, 461, 236, "Open results folder", true, false)
	p.button(5, 20, 514, 236, "Status guide", true, false)
	p.button(99, 268, 514, 236, "Exit & release memory", true, false)
	p.stopLimits(d)
}
