package gui

import (
	"testing"

	"github.com/svanichkin/say/hud"
)

// The waves' tile has a line of each set, or one where they cross, in every
// column, dark between them, and repeats without a seam; inside a frame the
// ground is black.
func TestWaves(t *testing.T) {
	for _, cw := range []int{16, 24, 28} {
		w, h, grey := waveTile(cw)
		for x := range w {
			lit := 0 // the lines crossed down the column, round the tile
			for y := range h {
				if grey[y*w+x] > 0 && grey[(y+h-1)%h*w+x] == 0 {
					lit++
				}
			}
			if lit < 1 || lit > 2 {
				t.Fatalf("cells %d wide, column %d: %d waves", cw, x, lit)
			}
		}
		for y := range h { // the waves cross the tile's side half way up: the same on both sides of it, upside down
			if a, b := int(grey[y*w]), int(grey[(h-1-y+h/2+1)%h*w+w-1]); a > 0 && b == 0 && grey[(h-1-y+h/2)%h*w+w-1] == 0 {
				t.Fatalf("cells %d wide, row %d: a seam", cw, y)
			}
		}
	}
	gr := hud.Grid{CW: 16, CH: 32}
	f := hud.FrameOf(gr, hud.Rect{Row: 4, Col: 8, Cols: 40, Rows: 20}, false, "", hud.Generate(1, false), 100)
	ground := waveGround(1000, 900, 16, []hud.Frame{f})
	in, out := 0, 0
	for y := 128; y < 128+640; y++ {
		for x := 128; x < 128+640; x++ {
			if dx, dy := x-448, y-448; dx*dx+dy*dy < 320*320 {
				in += int(ground[y*1000+x])
			} else if dx*dx+dy*dy > 345*345 {
				out += int(ground[y*1000+x])
			}
		}
	}
	if in != 0 || out == 0 {
		t.Fatalf("inside the circle %d, at its corners %d", in, out)
	}
}
