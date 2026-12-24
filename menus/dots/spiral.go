package dots

import (
	"math"
	"sync"
	"weak"
)

// The points lie on a spiral from the middle to the edge: a turn is as far
// from the next as a point from the next on its turn.
const (
	side  = 160                         // the circle, across
	many  = (side*side*355/113 + 2) / 4 // its points
	mid   = float64(side)/2 - .5        // the middle, in the picture's pixels
	turns = 8                           // ways the spiral may lie: the lightest is taken
	fromN = 85                          // the points before that a guess looks at
)

type tie struct {
	k      int32
	dx, dy float32
}

func (t *tie) by() (dx, dy float64) { return float64(t.dx), float64(t.dy) }

// far is how far it is, squared.
func (t *tie) far() float64 { dx, dy := t.by(); return mul(dx, dx) + mul(dy, dy) }

type wound struct {
	x, y [many]float64
	thr  [many]float64 // blue noise: a point is white where the light is over it
	back [many][fromN]int32
	frac [many][3]float32
	ties [many][]tie  // all near, before and after
	at   [many]square // where each is seen (grid.go)
}

// spiral is made when it is asked for, and not kept once nobody needs it: it
// is some 40 MB.
func spiral() *wound {
	made.Lock()
	defer made.Unlock()
	w := made.w.Value()
	if w == nil {
		w = wind()
		made.w = weak.Make(w)
	}
	return w
}

var made struct {
	sync.Mutex
	w weak.Pointer[wound]
}

func turnOf(k int) float64 { return math.Sqrt(mul(2*twoPi, float64(k)+.5)) }

func wind() *wound {
	w := &wound{}
	const cells = 31 // 7 pixels each
	var in [cells * cells][]int32
	cell := func(v float64) int { return int(math.Floor(v/7)) + cells/2 }
	for k := range w.x {
		f := turnOf(k)
		r := f / twoPi
		s, c := sincos(f)
		w.x[k], w.y[k] = mul(r, c), mul(r, s)
		i := cell(w.x[k])*cells + cell(w.y[k])
		in[i] = append(in[i], int32(k))
	}
	all := make([]tie, 0, many*fromN*2)
	for k := range w.x {
		cx, cy := cell(w.x[k]), cell(w.y[k])
		from := len(all)
		for i := -1; i <= 1; i++ {
			for j := -1; j <= 1; j++ {
				for _, o := range in[(cx+i)*cells+cy+j] {
					// so many bits that dx² is exact
					t := tie{o, float32(w.x[o] - w.x[k]), float32(w.y[o] - w.y[k])}
					if int(o) != k && t.far() <= 49 {
						all = append(all, t)
					}
				}
			}
		}
		w.ties[k] = all[from:len(all):len(all)]
		f, c := turnOf(k), 0
		w.back[k][fromN-1] = -1 // the net has a place more than there are points
		for j := 0; j <= 6; j++ {
			at := -100.
			if g := f - mul(twoPi, float64(j)); g > 0 {
				at = mul(g, g)/(2*twoPi) - .5
			}
			b := int(math.Floor(at + .5))
			if j >= 1 && j <= 3 {
				w.frac[k][j-1] = float32(at - float64(b))
			}
			for a := -6; a <= 6 && (j > 0 || a < 0); a++ {
				w.back[k][c] = -1
				if o := b + a; o >= 0 && o < k {
					w.back[k][c] = int32(o)
				}
				c++
			}
		}
	}
	w.blue()
	w.squares()
	return w
}

// blue makes the thresholds: blue noise on the very points (void and
// cluster): the fullest place's point taken away, the emptiest's put.
func (w *wound) blue() {
	const block = 64
	pull := make([][]float64, many)
	full := make([]float64, many) // near the edge there is less around: made even
	for k, ts := range w.ties[:] {
		pull[k] = make([]float64, len(ts))
		full[k] = 1
		for i, t := range ts {
			pull[k][i] = exp(-t.far() / 4.5)
			full[k] += pull[k][i]
		}
	}
	on, e := make([]bool, many), make([]float64, many)
	// the best of every block, on and off, looked for again once it changed
	const blocks = (many + block - 1) / block
	type best struct {
		at  [2]int
		v   [2]float64
		old bool
	}
	var bs [blocks]best
	for i := range bs {
		bs[i].old = true
	}
	flip := func(k int) {
		s := 1.
		if on[k] {
			s = -1
		}
		on[k] = !on[k]
		e[k] += s
		bs[k/block].old = true
		for i, t := range w.ties[k] {
			e[t.k] += mul(s, pull[k][i])
			bs[t.k/block].old = true
		}
	}
	find := func(of bool) int {
		c, v, side := -1, 0., 0
		if of {
			side = 1
		}
		for i := range bs {
			b := &bs[i]
			if b.old {
				b.at, b.old = [2]int{-1, -1}, false
				for k := i * block; k < min(many, (i+1)*block); k++ {
					if x := e[k] / full[k]; on[k] {
						if b.at[1] < 0 || x > b.v[1] {
							b.at[1], b.v[1] = k, x
						}
					} else if b.at[0] < 0 || x < b.v[0] {
						b.at[0], b.v[0] = k, x
					}
				}
			}
			if b.at[side] >= 0 && (c < 0 || of && b.v[1] > v || !of && b.v[0] < v) {
				c, v = b.at[side], b.v[side]
			}
		}
		return c
	}
	seed := uint32(1)
	const first = many / 10
	for n := 0; n < first; {
		seed = seed*1664525 + 1013904223
		if k := int(seed>>8) % many; !on[k] {
			flip(k)
			n++
		}
	}
	for range 5000 {
		c := find(true)
		flip(c)
		v := find(false)
		flip(v)
		if v == c {
			break
		}
	}
	on0, e0 := append([]bool(nil), on...), append([]float64(nil), e...)
	for r := first - 1; r >= 0; r-- {
		c := find(true)
		flip(c)
		w.thr[c] = (float64(r) + .5) / many
	}
	copy(on, on0)
	copy(e, e0)
	for i := range bs {
		bs[i].old = true
	}
	for r := first; r < many; r++ {
		c := find(false)
		flip(c)
		w.thr[c] = (float64(r) + .5) / many
	}
}

// turned is the sine and cosine of how far the spiral is turned the way t
// (0..turns-1): so many quarters, and for the later half mirrored.
func turned(t int) (s, c float64) { return sincos(twoPi * float64(t%4) / 4) }

// placed: a place on the spiral, from the middle, to its place on the photo.
func placed(x, y float64, t int) (float64, float64) {
	s, c := turned(t)
	x, y = mul(x, c)-mul(y, s), mul(x, s)+mul(y, c)
	if t >= 4 {
		x = -x
	}
	return x, y
}
