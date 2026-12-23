package paint

import (
	"image"
	"image/color"
	"math"
)

// What is behind everything, the Mac's two patterns (desk/apple/Menu.swift):
// behind the pages' list at the left a net of level waves (BackdropWaves);
// behind the page at the right and a call, porcelain with upright waves in
// pairs (ThreadBackdrop). Each a tile, to repeat; k: pixels a point.

// Porcelain is what the page's pattern is on, light and dark.
var Porcelain, PorcelainDark = color.RGBA{0xdc, 0xe1, 0xe0, 0xff}, color.RGBA{0x21, 0x21, 0x21, 0xff}

// Mix is colour a with b over it, so much of it.
func Mix(a, b color.RGBA, part float64) color.RGBA {
	mix := func(p, l uint8) uint8 { return uint8(math.Round(float64(p) + (float64(l)-float64(p))*part)) }
	return color.RGBA{mix(a.R, b.R), mix(a.G, b.G), mix(a.B, b.B), 255}
}

// hairline is how much of a pixel a line covers whose middle is off pixels
// away: the Mac's line, half a point (a pixel of its screens), so at 100%
// fainter by half and not twice as thick.
func hairline(off, k float64) float64 {
	width := k / 2
	return max(0, min(1, width, (width+1)/2-math.Abs(off)))
}

// Waves are two sets of level waves in opposite phase, one half a step lower.
func Waves(page, line color.RGBA, k float64) *image.RGBA {
	const step, high, long = 8, 5, 80
	w, h := int(math.Round(long*k)), int(math.Round(step*k))
	tile := image.NewRGBA(image.Rect(0, 0, w, h))
	turn := 2 * math.Pi / float64(w)
	for x := range w {
		sin, cos := math.Sincos((float64(x) + 0.5) * turn)
		across := math.Hypot(1, high*k*cos*turn) // the line is slanted: its width down the column
		for y := range h {
			ink := 0.0
			for _, at := range [2]float64{high * k * sin, float64(h)/2 - high*k*sin} {
				ink = max(ink, hairline(math.Remainder(float64(y)+0.5-at, float64(h))/across, k))
			}
			tile.SetRGBA(x, y, Mix(page, line, 0.065*ink))
		}
	}
	return tile
}

// Thread are upright waves in pairs bulging towards each other.
func Thread(dark bool, k float64) *image.RGBA {
	const step, high, cell = 21, 3.5 * 15 / 22, 7.5 * 1.618034
	page, line, part := Porcelain, color.RGBA{A: 255}, 0.22
	if dark {
		page, line, part = PorcelainDark, color.RGBA{255, 255, 255, 255}, 0.10
	}
	w, h := int(math.Round(step*k)), int(math.Round(2*cell*k))
	tile := image.NewRGBA(image.Rect(0, 0, w, h))
	turn := 2 * math.Pi / float64(h)
	for y := range h {
		sin, cos := math.Sincos((float64(y) + 0.5) * turn)
		across := math.Hypot(1, high*k*cos*turn)
		for x := range w {
			ink := 0.0
			for _, at := range [2]float64{high * k * sin, float64(w)/2 - high*k*sin} {
				ink = max(ink, hairline(math.Remainder(float64(x)+0.5-at, float64(w))/across, k))
			}
			tile.SetRGBA(x, y, Mix(page, line, part*ink))
		}
	}
	return tile
}

// NotYet is a button that cannot be pressed yet, NotYetInk its words: darker
// than what is behind the pages (lighter in the dark), never see-through.
func NotYet(dark bool) color.RGBA {
	if dark {
		return color.RGBA{0x4c, 0x4c, 0x50, 0xff}
	}
	return color.RGBA{0xb9, 0xbd, 0xbc, 0xff}
}

func NotYetInk(dark bool) color.RGBA {
	if dark {
		return color.RGBA{0xb8, 0xb8, 0xbd, 0xff}
	}
	return color.RGBA{0x4a, 0x4d, 0x4c, 0xff}
}
