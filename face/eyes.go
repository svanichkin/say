package face

import (
	"math"
)

// Say's own eye finder: a tiny net (about 25 thousand weights) trained on
// Open Images' eyes, turned and spoilt as a call's camera spoils them
// (~/Datasets/say-eyes/train.py). It looks at the whole frame, every frame:
// no face is needed, nor the frame before, so turns, tilts and quick moves
// do not lose it. Its answer: a 32×32 map of how likely an eye's centre is
// in each cell, and the eye's size there.

// An EyeNet finds eyes.
type EyeNet struct{ m *model }

// LoadEyeNet reads a net exported by train.py.
func LoadEyeNet(data []byte) (*EyeNet, error) {
	m, err := loadModel(data)
	if err != nil {
		return nil, err
	}
	return &EyeNet{m}, nil
}

// An Eye is one found: its box in the frame's pixels, and how sure.
type Eye struct {
	X0, Y0, X1, Y1 float64
	Score          float64
}

const (
	eyeIn   = 128 // the net's input
	eyeOut  = 32  // its map
	eyeCell = eyeIn / eyeOut
)

// Find gives the eyes in a frame of w×h pixels (RGB, 3 bytes each) scored
// at least threshold (0..1).
func (n *EyeNet) Find(rgb []byte, w, h int, threshold float64) []Eye {
	if w <= 0 || h <= 0 || len(rgb) < 3*w*h {
		return nil
	}
	if n.m.shapes[n.m.input][1] != eyeIn {
		return n.findWhole(rgb, w, h, threshold)
	}
	// the frame fitted into the square, its middle, grey round it
	scale := float64(eyeIn) / float64(max(w, h))
	ox, oy := (eyeIn-float64(w)*scale)/2, (eyeIn-float64(h)*scale)/2
	in := make([]float32, eyeIn*eyeIn*3)
	for y := 0; y < eyeIn; y++ {
		sy := (float64(y) + 0.5 - oy) / scale
		for x := 0; x < eyeIn; x++ {
			sx := (float64(x) + 0.5 - ox) / scale
			q := in[3*(y*eyeIn+x):]
			if sx < 0 || sy < 0 || sx >= float64(w) || sy >= float64(h) {
				continue // 0: mid grey
			}
			// the mean of the frame's pixels under this one (a 352-wide
			// frame shrinks almost 3 times)
			x0, y0 := int(sx), int(sy)
			x1, y1 := min(w, int(sx+1/scale)), min(h, int(sy+1/scale))
			var r, g, b, k int
			for yy := y0; yy < max(y1, y0+1); yy++ {
				for xx := x0; xx < max(x1, x0+1); xx++ {
					p := rgb[3*(yy*w+xx):]
					r, g, b, k = r+int(p[0]), g+int(p[1]), b+int(p[2]), k+1
				}
			}
			q[0] = float32(r)/float32(k)/127.5 - 1
			q[1] = float32(g)/float32(k)/127.5 - 1
			q[2] = float32(b)/float32(k)/127.5 - 1
		}
	}
	outs, err := n.m.run(in)
	if err != nil || len(outs) != 1 || len(outs[0]) != eyeOut*eyeOut*3 {
		return nil
	}
	o := outs[0]
	heat := func(x, y int) float64 {
		if x < 0 || y < 0 || x >= eyeOut || y >= eyeOut {
			return 0
		}
		return 1 / (1 + math.Exp(-float64(o[3*(y*eyeOut+x)])))
	}
	var eyes []Eye
	for y := 0; y < eyeOut; y++ {
		for x := 0; x < eyeOut; x++ {
			s := heat(x, y)
			if s < threshold {
				continue
			}
			peak := true // the highest of its neighbours
			for dy := -1; dy <= 1 && peak; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if (dx != 0 || dy != 0) && heat(x+dx, y+dy) > s {
						peak = false
						break
					}
				}
			}
			if !peak {
				continue
			}
			i := 3 * (y*eyeOut + x)
			bw, bh := math.Exp(float64(o[i+1])), math.Exp(float64(o[i+2]))
			cx, cy := (float64(x)+0.5)*eyeCell, (float64(y)+0.5)*eyeCell
			back := func(px, py float64) (float64, float64) { return (px - ox) / scale, (py - oy) / scale }
			x0, y0 := back(cx-bw/2, cy-bh/2)
			x1, y1 := back(cx+bw/2, cy+bh/2)
			eyes = append(eyes, Eye{x0, y0, x1, y1, s})
		}
	}
	return eyes
}

// findWhole is Find for a net that takes the frame at its own size (the
// sides rounded up to 32, the rest mid grey); a cell of its answer is 4x4
// pixels: the heat, log of the width and height and, in the later nets, the
// middle inside the cell (0..1).
func (n *EyeNet) findWhole(rgb []byte, w, h int, threshold float64) []Eye {
	W, H := (w+31)/32*32, (h+31)/32*32
	in := make([]float32, 3*W*H)
	for y := 0; y < h; y++ {
		for x := 0; x < 3*w; x++ {
			in[3*y*W+x] = float32(rgb[3*y*w+x])/127.5 - 1
		}
	}
	outs, err := n.m.runAt(in, []int{1, H, W, 3})
	ow, oh := W/4, H/4
	if err != nil || len(outs) != 1 || (len(outs[0]) != 3*ow*oh && len(outs[0]) != 5*ow*oh) {
		return nil
	}
	o, c := outs[0], len(outs[0])/(ow*oh)
	least := float32(math.Log(threshold / (1 - threshold)))
	var eyes []Eye
	for y := 0; y < oh; y++ {
		for x := 0; x < ow; x++ {
			s := o[c*(y*ow+x)]
			if s < least || 4*x+2 >= w || 4*y+2 >= h {
				continue
			}
			peak := true
			for v := max(0, y-1); v <= min(oh-1, y+1); v++ {
				for u := max(0, x-1); u <= min(ow-1, x+1); u++ {
					if o[c*(v*ow+u)] > s {
						peak = false
					}
				}
			}
			if !peak {
				continue
			}
			bw, bh := math.Exp(float64(o[c*(y*ow+x)+1])), math.Exp(float64(o[c*(y*ow+x)+2]))
			cx, cy := float64(4*x+2), float64(4*y+2)
			if c == 5 {
				cx, cy = 4*(float64(x)+float64(o[c*(y*ow+x)+3])), 4*(float64(y)+float64(o[c*(y*ow+x)+4]))
			}
			eyes = append(eyes, Eye{cx - bw/2, cy - bh/2, cx + bw/2, cy + bh/2, 1 / (1 + math.Exp(-float64(s)))})
		}
	}
	return eyes
}
