package dots

import (
	_ "embed"
	"encoding/binary"
	"math"
	"sync"
)

// The net guesses the next point from the ones before it, turned the way the
// spiral goes, from the light farther off, and from what guesser thought. It
// goes on learning from the points already read: writer and reader do the
// same steps from the same net.
//
// The net learnt from faces of FairFace (K. Kärkkäinen, J. Joo, 2021,
// https://github.com/joojs/fairface, CC BY 4.0).
//
// net.bin never changes: a link given away is read by the net it was written
// with. Another net is another way to write (another smiley).
const (
	farGrid = 32
	farN    = 18
	inputs  = 13 + 2*fromN + farN
	h1, h2  = 96, 24

	liveMix         = .008
	liveNet float32 = .0015
)

// net.bin: a byte a weight, its row's largest beside; the rest float32.
//
//go:embed net.bin
var netFile []byte

type net struct {
	in   [inputs][h1]float32
	b1   [h1]float32
	mid  [h1][h2]float32
	rows [h2][h1]float32 // mid, turned over
	b2   [h2]float32
	out  [h2]float32
	b3   float32
}

var taught = sync.OnceValue(func() *net {
	w, z := &net{}, netFile
	num := func() float32 {
		v := math.Float32frombits(binary.LittleEndian.Uint32(z))
		z = z[4:]
		return v
	}
	for j := range h1 {
		m := num()
		for i := range inputs {
			w.in[i][j] = float32(float32(int8(z[i]))*m) / 127
		}
		z = z[inputs:]
	}
	for j := range h2 {
		m := num()
		for i := range h1 {
			w.rows[j][i] = float32(float32(int8(z[i]))*m) / 127
			w.mid[i][j] = w.rows[j][i]
		}
		z = z[h1:]
	}
	for _, a := range [][]float32{w.b1[:], w.b2[:], w.out[:]} {
		for i := range a {
			a[i] = num()
		}
	}
	w.b3 = num()
	return w
})

type state struct {
	x [inputs]float32
	a [h1]float32
	b [h2]float32
	// the inputs that are not 0, and which
	on []int32
	xs []float32
}

// every is 0, 1, 2…: all the rows.
var every = func() (o [h1]int32) {
	for i := range o {
		o[i] = int32(i)
	}
	return
}()

func (w *net) guess(s *state, base float32) float32 {
	s.on, s.xs = s.on[:0], s.xs[:0]
	for i, x := range &s.x {
		if x != 0 {
			s.on, s.xs = append(s.on, int32(i)), append(s.xs, x)
		}
	}
	s.a = w.b1
	sum96(&s.a[0], &w.in[0][0], &s.on[0], &s.xs[0], len(s.on))
	for j, v := range &s.a {
		s.a[j] = max(v, mul32(v, .1))
	}
	s.b = w.b2
	sum24(&s.b[0], &w.mid[0][0], &every[0], &s.a[0], h1)
	z := base
	for j, v := range &s.b {
		s.b[j] = max(v, mul32(v, .1))
		z += mul32(s.b[j], w.out[j])
	}
	return z + w.b3
}

// step learns from the miss e of the guess just made.
func (w *net) step(s *state, e float32) {
	rate := liveNet
	w.b3 -= mul32(rate, e)
	var f [h2]float32
	for j, v := range &s.b {
		f[j] = mul32(e, w.out[j])
		if v < 0 {
			f[j] = mul32(f[j], .1)
		}
		w.out[j] -= mul32(rate, mul32(e, v))
		w.b2[j] -= mul32(rate, f[j])
	}
	var back [h1]float32
	sum96(&back[0], &w.rows[0][0], &every[0], &f[0], h2)
	sub96(&w.rows[0][0], &every[0], &f[0], &s.a[0], &rate, h2)
	sub24(&w.mid[0][0], &every[0], &s.a[0], &f[0], &rate, h1)
	for j, v := range &back {
		if s.a[j] < 0 {
			back[j] = mul32(v, .1)
		}
		w.b1[j] -= mul32(rate, back[j])
	}
	sub96(&w.in[0][0], &s.on[0], &s.xs[0], &back[0], &rate, len(s.on))
}

// farView is the light of the part already read, in a rough grid.
type farView struct {
	sum, n [farGrid * farGrid]float32
	upTo   int
	s, c   float64 // how the spiral is turned
	plan   *farPlan
}

func (f *farView) put(x, y float64, v int) {
	c := max(0, min(farGrid-1, int((y+mid+.5)*farGrid/side)))*farGrid + max(0, min(farGrid-1, int((x+mid+.5)*farGrid/side)))
	f.sum[c] += float32(v)
	f.n[c]++
}

// spot is a place farView looks at: the first of 3 by 3 cells about it and
// what each counts.
type spot struct {
	i, j int32
	g    [9]float32
}

const spots = 14 // to a point

// farPlan are all the points' spots for one way the spiral lies: the writer
// goes over them again and again (nil: worked out each time).
type farPlan struct {
	at   []spot
	upTo int
}

func spotAt(x, y float64) (o spot) {
	gx, gy := float64((x+mid+.5)*farGrid/side)-.5, float64((y+mid+.5)*farGrid/side)-.5
	i0, j0 := int(math.Floor(gx+.5))-1, int(math.Floor(gy+.5))-1
	o.i, o.j = int32(i0), int32(j0)
	for c := range o.g {
		dx, dy := float64(i0+c%3)-gx, float64(j0+c/3)-gy
		o.g[c] = float32(exp(-(mul(dx, dx) + mul(dy, dy)) / .7))
	}
	return
}

// at: the light about a spot, -.8 to .8, nearer 0 where little is known.
func (f *farView) at(p *spot) float32 {
	var s, n float32
	for c, g := range &p.g {
		i, j := int(p.i)+c%3, int(p.j)+c/3
		if i < 0 || j < 0 || i >= farGrid || j >= farGrid {
			continue
		}
		s += mul32(g, f.sum[j*farGrid+i])
		n += mul32(g, f.n[j*farGrid+i])
	}
	const per = float32(side*side) / (farGrid * farGrid)
	return 1.6 * ((s - mul32(.5, n)) / (n + mul32(.3, per)))
}

// look gives the spots about point k: inwards, across, and the other side of
// the face; px, py is the point as the photo has it.
func (f *farView) look(x, y, px, py float64) (o [spots]spot) {
	r := math.Sqrt(mul(x, x)+mul(y, y)) + 1e-9
	ix, iy := -x/r, -y/r // inwards
	tx, ty := iy, -ix    // along
	c := 0
	for _, d := range [...]float64{9, 15, 24} {
		for _, a := range [...]float64{-.7, 0, .7} {
			o[c] = spotAt(x+mul(ix, d)+mul(tx, d*a), y+mul(iy, d)+mul(ty, d*a))
			c++
		}
	}
	// back and on along the turn, a little inside
	o[9] = spotAt(x+mul(ix, 5)+mul(tx, 14), y+mul(iy, 5)+mul(ty, 14))
	o[10] = spotAt(x+mul(ix, 5)-mul(tx, 14), y+mul(iy, 5)-mul(ty, 14))
	// in the photo's own directions
	s := func(x, y float64) spot {
		return spotAt(mul(x, f.c)+mul(y, f.s), mul(y, f.c)-mul(x, f.s))
	}
	o[11], o[12], o[13] = s(-px, py), s(-px*.85, py*.85), s(px*.8, py*.8)
	return
}

// see gives the inputs for point k.
func (f *farView) see(w *wound, k int, b []int, o []float32) {
	for ; f.upTo < k; f.upTo++ {
		f.put(w.x[f.upTo], w.y[f.upTo], b[f.upTo])
	}
	x, y := w.x[k], w.y[k]
	px, py := mul(x, f.c)-mul(y, f.s), mul(x, f.s)+mul(y, f.c)
	var own [spots]spot
	ps := own[:]
	if p := f.plan; p == nil {
		own = f.look(x, y, px, py)
	} else {
		ps = p.at[k*spots : (k+1)*spots]
		if p.upTo == k {
			own = f.look(x, y, px, py)
			copy(ps, own[:])
			p.upTo++
		}
	}
	set := func(c int, v float32) {
		o[c] = float32(int(max(-127, min(127, mul32(v, 127))))) / 100
	}
	for c := range ps {
		set(c, f.at(&ps[c]))
	}
	set(14, float32(px/(side/2)))
	set(15, float32(py/(side/2)))
	set(16, float32(math.Abs(px/(side/2))))
	set(17, float32(py*py/(side/2)/(side/2)))
}

// live is the net at work on one picture.
type live struct {
	*guesser
	w    net
	s    state
	far  farView
	a, c float64
	x, y float64
	q    float64
}

// newLive guesses the points b, lying the way t.
func newLive(b []int, t int) *live {
	o := &live{guesser: &guesser{wound: spiral()}}
	o.afresh(b, t)
	return o
}

// afresh is newLive in the same place.
func (o *live) afresh(b []int, t int) {
	o.guesser.afresh(b)
	o.w, o.a, o.c = *taught(), .95, .05
	o.far = farView{}
	o.far.s, o.far.c = turned(t)
	o.mend = o.guess
	o.told = func(_, v int) { o.learn(v) }
}

func (o *live) guess(k int) float64 {
	base := float32(st(o.first))
	o.look(k, base)
	o.x, o.y = within(float64(o.w.guess(&o.s, base)), 9), st(o.first)
	o.q = sq(mul(o.a, o.x) + mul(o.c, o.y))
	return o.q
}

func (o *live) learn(v int) {
	e := float64(v) - o.q
	o.a += mul(mul(liveMix, e), o.x)
	o.c += mul(mul(liveMix, e), o.y)
	if math.Abs(e) > .01 {
		o.w.step(&o.s, float32(-e))
	}
}

// look fills in what the net sees at point k.
func (o *live) look(k int, base float32) {
	x, t := &o.s.x, float32(o.thr[k])
	in := [lights]float32{float32(o.in[0]), float32(o.in[1]), float32(o.in[2]), float32(o.in[3])}
	x[0] = mul32(base, .3)
	for j, a := range in {
		x[1+j] = mul32(a, .3)
	}
	copy(x[5:8], o.frac[k][:])
	u := mul32(t, 2) - 1
	x[8], x[9], x[10] = u, u*u, float32(math.Sqrt(float64(k)/many))
	x[11], x[12] = mul32(float32(math.Abs(float64(in[0]-in[2]))), .3), mul32(float32(math.Abs(float64(in[1]-in[2]))), .3)
	for h, n := range &o.back[k] {
		c := 13 + 2*h
		x[c], x[c+1] = 0, 0
		if n >= 0 {
			if q := float32(o.thr[n]); o.b[n] == 1 {
				x[c] = .3 + q
			} else {
				x[c+1] = 1.3 - q
			}
		}
	}
	o.far.see(o.wound, k, o.b, x[13+2*fromN:])
}
