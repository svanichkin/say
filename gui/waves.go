package gui

import (
	"math"

	"github.com/svanichkin/say/hud"
)

// Behind everything, outside the frames, the window has a faint guilloche, as
// a banknote's and as the phone's own lists have behind them (the app's
// BackdropWaves): two sets of level waves in opposite phase, one half a step
// lower, woven into a net of scales, anchored to the window. Inside a frame
// (to its outer line) the background is black: a text window has its dots
// (dots.go).

// waveGrey is the waves' grey, a line a pixel wide. The waves of a set are
// waveStep points apart, waveLong long, and swing waveHigh to each side (a
// cell is 8 points wide).
const (
	waveGrey = 34
	waveStep = 8
	waveLong = 80
	waveHigh = 5
)

// waveTile is one tile of the waves for cells cw wide, w x h, to repeat: the
// grey of each pixel.
func waveTile(cw int) (w, h int, grey []uint8) {
	pt := float64(cw) / 8
	w, h = int(math.Round(waveLong*pt)), int(math.Round(waveStep*pt))
	grey = make([]uint8, w*h)
	turn := 2 * math.Pi / float64(w)
	for x := range w {
		sin, cos := math.Sincos((float64(x) + 0.5) * turn)
		off := waveHigh * pt * sin
		across := math.Hypot(1, waveHigh*pt*cos*turn) // the line is slanted: its width down the column
		for y := range h {
			for _, at := range [2]float64{off, float64(h)/2 - off} {
				d := math.Abs(math.Remainder(float64(y)+0.5-at, float64(h)))
				if k := 1 - d/across; k > 0 {
					grey[y*w+x] = max(grey[y*w+x], uint8(math.Round(waveGrey*k)))
				}
			}
		}
	}
	return w, h, grey
}

// waveGround is the background of a window w x h, a grey a pixel: the waves,
// black inside the frames.
func waveGround(w, h, cw int, frames []hud.Frame) []uint8 {
	tw, th, tile := waveTile(cw)
	out := make([]uint8, w*h)
	for y := range h {
		row := tile[y%th*tw:][:tw]
		for x := 0; x < w; x += tw {
			copy(out[y*w+x:(y+1)*w], row)
		}
	}
	for _, f := range frames {
		b := polyBounds(f.Outer).Inset(-1)
		mask := polygonMask(f.Outer, b)
		for y := max(0, b.Min.Y); y < min(h, b.Max.Y); y++ {
			for x := max(0, b.Min.X); x < min(w, b.Max.X); x++ {
				m := int(mask.Pix[(y-b.Min.Y)*mask.Stride+x-b.Min.X])
				out[y*w+x] = uint8(int(out[y*w+x]) * (255 - m) / 255)
			}
		}
	}
	return out
}
