package face

import "math"

// BlazeFace's pupil: a net of about 4 thousand weights taught by BlazeFace
// (~/Datasets/say-eyes/distill), which looks at the whole frame fitted into
// its square (128×128, or 352×352: the camera's own pixels) and finds the
// face as a whole, its eyes with it. Its answer: two maps, the finer for the
// smaller faces and the coarser for the larger, a cell of 17 values: the
// score, the middle's way from the cell in eighths of the side, the log of
// the size twice, and the ways of 6 points from the middle in the face's
// sizes, the eyes first.

// A Pupil finds a face.
type Pupil struct{ m *model }

// LoadPupil reads a net exported by distill/export.py.
func LoadPupil(data []byte) (*Pupil, error) {
	m, err := loadModel(data)
	if err != nil {
		return nil, err
	}
	return &Pupil{m}, nil
}

// Find is face.Find for the pupil, for faces scored at least threshold.
func (n *Pupil) Find(rgb []byte, w, h int, threshold float64) (Face, bool) {
	side := n.m.shapes[n.m.input][1]
	if w <= 0 || h <= 0 || len(rgb) < 3*w*h || threshold <= 0 || threshold >= 1 {
		return Face{}, false
	}
	// the frame fitted into the square by the means of its pixels, its
	// middle, black round it
	scale := float64(side) / float64(max(w, h))
	ox, oy := (float64(side)-float64(w)*scale)/2, (float64(side)-float64(h)*scale)/2
	in := make([]float32, side*side*3)
	for i := range in {
		in[i] = -1
	}
	for y := range side {
		sy0, sy1 := (float64(y)-oy)/scale, (float64(y)+1-oy)/scale
		y0, y1 := max(0, int(math.Round(sy0))), min(h, int(math.Round(sy1)))
		if y1 <= y0 {
			continue
		}
		for x := range side {
			sx0, sx1 := (float64(x)-ox)/scale, (float64(x)+1-ox)/scale
			x0, x1 := max(0, int(math.Round(sx0))), min(w, int(math.Round(sx1)))
			if x1 <= x0 {
				continue
			}
			var r, g, b, k int
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					p := rgb[3*(yy*w+xx):]
					r, g, b, k = r+int(p[0]), g+int(p[1]), b+int(p[2]), k+1
				}
			}
			q := in[3*(y*side+x):]
			q[0] = float32(r)/float32(k)/127.5 - 1
			q[1] = float32(g)/float32(k)/127.5 - 1
			q[2] = float32(b)/float32(k)/127.5 - 1
		}
	}
	outs, err := n.m.run(in)
	if err != nil || len(outs) != 2 {
		return Face{}, false
	}
	type cand struct {
		score, x, y, size, ex0, ey0, ex1, ey1 float64
		out                                   int
	}
	var cands []cand
	best := -1
	least := float32(math.Log(threshold / (1 - threshold)))
	for k := range outs {
		g := int(math.Round(math.Sqrt(float64(len(outs[k]) / 17))))
		if len(outs[k]) != 17*g*g {
			return Face{}, false
		}
		for y := range g {
			for x := range g {
				v := outs[k][17*(y*g+x):]
				if v[0] < least {
					continue
				}
				cx, cy := (float64(x)+0.5)/float64(g), (float64(y)+0.5)/float64(g)
				c := cand{score: 1 / (1 + math.Exp(-float64(v[0]))), size: math.Exp(min(1, float64(v[3]))), out: k}
				c.x, c.y = cx+float64(v[1])/8, cy+float64(v[2])/8
				c.ex0, c.ey0 = c.x+float64(v[5])*c.size, c.y+float64(v[6])*c.size
				c.ex1, c.ey1 = c.x+float64(v[7])*c.size, c.y+float64(v[8])*c.size
				cands = append(cands, c)
				if best < 0 || c.score > cands[best].score {
					best = len(cands) - 1
				}
			}
		}
	}
	if best < 0 {
		return Face{}, false
	}
	// the best one and those of the same face, of its map and from half of its
	// score on, averaged by score
	t := cands[best]
	var a cand
	for _, c := range cands {
		if c.out != t.out || c.score < 0.5*t.score || math.Hypot(c.x-t.x, c.y-t.y) >= 0.4*t.size {
			continue
		}
		a.score += c.score
		a.x, a.y, a.size = a.x+c.x*c.score, a.y+c.y*c.score, a.size+c.size*c.score
		a.ex0, a.ey0 = a.ex0+c.ex0*c.score, a.ey0+c.ey0*c.score
		a.ex1, a.ey1 = a.ex1+c.ex1*c.score, a.ey1+c.ey1*c.score
	}
	px := func(x, y float64) (float64, float64) {
		return (x/a.score*float64(side) - ox) / scale, (y/a.score*float64(side) - oy) / scale
	}
	f := Face{Score: t.score}
	f.W = a.size / a.score * float64(side) / scale
	f.H = f.W
	f.X, f.Y = px(a.x, a.y)
	f.X, f.Y = f.X-f.W/2, f.Y-f.H/2
	f.Eyes[0][0], f.Eyes[0][1] = px(a.ex0, a.ey0)
	f.Eyes[1][0], f.Eyes[1][1] = px(a.ex1, a.ey1)
	return f, true
}
