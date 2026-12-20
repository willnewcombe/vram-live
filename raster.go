package main

import "math"

// Top-down 32-bit BGRX pixels. Rounded corners use subpixel edge coverage.
// Draw the static layer into one bitmap before GDI adds ClearType labels.
func (p *panel) background(w, h int) []uint32 {
	dst := make([]uint32, w*h)
	scale := float64(w) / panelWidth
	for _, b := range p.Shapes {
		x0, y0 := b.X*w/panelWidth, b.Y*h/panelHeight
		x1, y1 := (b.X+b.W)*w/panelWidth, (b.Y+b.H)*h/panelHeight
		x0, y0 = max(0, x0), max(0, y0)
		x1, y1 = min(w, x1), min(h, y1)
		if x1 <= x0 || y1 <= y0 {
			continue
		}
		radius := min(scale*float64(b.Radius), float64(min(x1-x0, y1-y0))*0.5)
		edge := int(math.Ceil(radius))
		on := uint32(b.Colour)
		for y := y0; y < y1; y++ {
			line := dst[y*w+x0 : y*w+x1]
			dy := radius - 0.5 - float64(min(y-y0, y1-1-y))
			if dy <= 0 {
				for i := range line {
					line[i] = on
				}
				continue
			}
			for i := edge; i < len(line)-edge; i++ {
				line[i] = on
			}
			for i := 0; i < edge; i++ {
				dx := max(0.0, radius-0.5-float64(i))
				opacity := min(1.0, max(0.0, radius+0.5-math.Sqrt(dx*dx+dy*dy)))
				amount := uint32(opacity*256 + 0.5)
				other := len(line) - i - 1
				line[i] = blend(line[i], on, amount)
				if i != other {
					line[other] = blend(line[other], on, amount)
				}
			}
		}
	}
	return dst
}
func blend(a, b, t uint32) uint32 {
	const rb = 0xff00ff
	const g = 0x00ff00
	return ((((a&rb)*(256-t) + (b&rb)*t) >> 8) & rb) | ((((a&g)*(256-t) + (b&g)*t) >> 8) & g)
}
