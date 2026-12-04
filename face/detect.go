package face

import (
	"math"
	"sort"
	"sync"
)

// A Face is one found in a frame, in the frame's pixels.
type Face struct {
	X, Y, W, H float64 // its box
	// Eyes: the subject's right eye (on the left of the picture), then the
	// left one.
	Eyes  [2][2]float64
	Score float64 // 0..1
}

const (
	size      = 128 // the model's input, square
	threshold = 0.5 // a face from this score on
	merge     = 0.3 // boxes overlapping this much are one face
)

var (
	once    sync.Once
	net     *model
	netErr  error
	anchors [][2]float64 // centres, 0..1
)

func load() {
	net, netErr = loadModel(modelData)
	// BlazeFace short range's anchors: a 16×16 grid with 2 a cell, an 8×8
	// grid with 6 a cell, each a unit box at the cell's centre.
	for _, g := range []struct{ n, per int }{{16, 2}, {8, 6}} {
		for y := 0; y < g.n; y++ {
			for x := 0; x < g.n; x++ {
				for k := 0; k < g.per; k++ {
					anchors = append(anchors, [2]float64{(float64(x) + 0.5) / float64(g.n), (float64(y) + 0.5) / float64(g.n)})
				}
			}
		}
	}
}

// Find finds the likeliest face in a frame of w×h pixels, RGB, 3 bytes
// each; false: none.
func Find(rgb []byte, w, h int) (Face, bool) {
	f := findAll(rgb, w, h, false)
	if len(f) == 0 {
		return Face{}, false
	}
	return f[0], true
}

// FindYCC finds every face in a camera's frame of w×h pixels, YCbCr 4:4:4
// (full range, BT.601), 3 bytes each, the likeliest first.
func FindYCC(ycc []byte, w, h int) []Face { return findAll(ycc, w, h, true) }

func findAll(pix []byte, w, h int, ycc bool) []Face {
	once.Do(load)
	if netErr != nil || w <= 0 || h <= 0 || len(pix) < 3*w*h {
		return nil
	}
	in, scale, ox, oy := fit(pix, w, h, ycc)
	outs, err := net.run(in)
	if err != nil || len(outs) != 2 {
		return nil
	}
	reg, cls := outs[0], outs[1]
	// The candidates over the threshold, decoded (in 0..1 of the square).
	type cand struct {
		box   [4]float64 // centre x, y, w, h
		eyes  [4]float64
		score float64
	}
	var cands []cand
	for i, a := range anchors {
		s := 1 / (1 + math.Exp(-math.Max(-100, math.Min(100, float64(cls[i])))))
		if s < threshold {
			continue
		}
		r := reg[16*i:]
		c := cand{score: s}
		c.box = [4]float64{float64(r[0])/size + a[0], float64(r[1])/size + a[1], float64(r[2]) / size, float64(r[3]) / size}
		for k := 0; k < 2; k++ {
			c.eyes[2*k] = float64(r[4+2*k])/size + a[0]
			c.eyes[2*k+1] = float64(r[5+2*k])/size + a[1]
		}
		cands = append(cands, c)
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].score > cands[j].score })
	px := func(x, y float64) (float64, float64) { return (x*size - ox) / scale, (y*size - oy) / scale }
	var found []Face
	for len(cands) > 0 {
		// The best one, and those overlapping it averaged in by score; the
		// rest are other faces.
		best := cands[0]
		var acc cand
		total := 0.0
		var rest []cand
		for k, c := range cands {
			if k > 0 && iou(c.box, best.box) < merge {
				rest = append(rest, c)
				continue
			}
			for k := range acc.box {
				acc.box[k] += c.box[k] * c.score
			}
			for k := range acc.eyes {
				acc.eyes[k] += c.eyes[k] * c.score
			}
			total += c.score
		}
		cands = rest
		for k := range acc.box {
			acc.box[k] /= total
		}
		for k := range acc.eyes {
			acc.eyes[k] /= total
		}
		// Back into the frame's pixels.
		f := Face{Score: best.score}
		f.X, f.Y = px(acc.box[0]-acc.box[2]/2, acc.box[1]-acc.box[3]/2)
		f.W, f.H = acc.box[2]*size/scale, acc.box[3]*size/scale
		for k := 0; k < 2; k++ {
			f.Eyes[k][0], f.Eyes[k][1] = px(acc.eyes[2*k], acc.eyes[2*k+1])
		}
		found = append(found, f)
	}
	return found
}

// fit is the frame fitted into the model's square, its middle, each of its
// pixels the mean of the frame's under it, black round it; to -1..1.
func fit(pix []byte, w, h int, ycc bool) (in []float32, scale, ox, oy float64) {
	scale = float64(size) / float64(max(w, h))
	ox, oy = (size-float64(w)*scale)/2, (size-float64(h)*scale)/2
	in = make([]float32, size*size*3)
	for i := range in {
		in[i] = -1
	}
	span := func(k int, o float64, n int) (int, int) { // the frame's pixels under the square's k-th
		a := int(math.Round((float64(k) - o) / scale))
		b := max(a+1, int(math.Round((float64(k)+1-o)/scale)))
		return max(0, a), min(n, b)
	}
	for y := range size {
		y0, y1 := span(y, oy, h)
		for x := range size {
			x0, x1 := span(x, ox, w)
			k := (x1 - x0) * (y1 - y0)
			if x1 <= x0 || y1 <= y0 {
				continue
			}
			var c [3]int
			for yy := y0; yy < y1; yy++ {
				row := pix[3*(yy*w+x0) : 3*(yy*w+x1)]
				for i := 0; i+2 < len(row); i += 3 {
					c[0], c[1], c[2] = c[0]+int(row[i]), c[1]+int(row[i+1]), c[2]+int(row[i+2])
				}
			}
			a, b, d := float32(c[0])/float32(k), float32(c[1])/float32(k), float32(c[2])/float32(k)
			if ycc {
				b, d = b-128, d-128
				a, b, d = a+1.402*d, a-0.344136*b-0.714136*d, a+1.772*b
				a, b, d = min(255, max(0, a)), min(255, max(0, b)), min(255, max(0, d))
			}
			q := in[3*(y*size+x):]
			q[0], q[1], q[2] = a/127.5-1, b/127.5-1, d/127.5-1
		}
	}
	return in, scale, ox, oy
}

// iou is how much two boxes (centre x, y, w, h) overlap: the intersection
// over the union.
func iou(a, b [4]float64) float64 {
	ix := math.Max(0, math.Min(a[0]+a[2]/2, b[0]+b[2]/2)-math.Max(a[0]-a[2]/2, b[0]-b[2]/2))
	iy := math.Max(0, math.Min(a[1]+a[3]/2, b[1]+b[3]/2)-math.Max(a[1]-a[3]/2, b[1]-b[3]/2))
	in := ix * iy
	u := a[2]*a[3] + b[2]*b[3] - in
	if u <= 0 {
		return 0
	}
	return in / u
}
