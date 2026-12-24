package dots

import (
	"math"
	"slices"
	"sort"
)

// eye tells how much of the photo's detail is left in the points as they are
// seen: blurred, compared window by window. A point changed touches some
// hundred pixels, and only their windows are counted again.
type eye struct {
	dots                       [][]pixel
	pixel, truth, level, shift []float64
	win                        []window
	delta                      []change
	kernel                     []pixel
	touched, windows           []int
	marked, active             []bool
}
type pixel struct {
	at    int32
	share float32
}

func (p pixel) by() (at int, weight float64) { return int(p.at), float64(p.share) }

type window struct{ mean, variance, cov, weight, target, den float64 }
type change struct{ mean, square, cross float64 }

const (
	pixels = side * side
	least  = .000225
)

func seen(v float64) float64 { return math.Pow(clamp(v), 1/gamma) }

func smooth(l []float64, s float64) []float64 {
	r := int(3*s + 1)
	g, all := make([]float64, 2*r+1), 0.
	for i := range g {
		g[i] = math.Exp(-float64((i-r)*(i-r)) / (2 * s * s))
		all += g[i]
	}
	cl := func(v int) int { return max(0, min(side-1, v)) }
	t, o := make([]float64, pixels), make([]float64, pixels)
	for i := range l {
		for j, w := range g {
			t[i] += w / all * l[i/side*side+cl(i%side+j-r)]
		}
	}
	for i := range l {
		for j, w := range g {
			o[i] += w / all * t[cl(i/side+j-r)*side+i%side]
		}
	}
	return o
}

// outside: the pixel is not in the circle.
func outside(x, y int) bool {
	dx, dy := float64(x)-mid, float64(y)-mid
	return dx*dx+dy*dy > side*side/4
}

// dots are the pixels in the circle each point is seen on, lying the way t,
// and its share of them; all of them in all's room.
func (w *wound) dots(t int, all []pixel) ([][]pixel, []pixel) {
	o, norm := make([][]pixel, many), make([]float64, pixels)
	all = slices.Grow(all, many*100)
	for i := range o {
		x, y := placed(w.x[i], w.y[i], t)
		x, y = x+mid, y+mid
		from := len(all)
		for j := max(0, int(y)-4); j <= min(side-1, int(y)+5); j++ {
			for k := max(0, int(x)-4); k <= min(side-1, int(x)+5); k++ {
				if outside(k, j) {
					continue
				}
				dx, dy := float64(k)-x, float64(j)-y
				g := math.Exp(-(dx*dx + dy*dy) / 2.88)
				all = append(all, pixel{int32(j*side + k), float32(g)})
				norm[j*side+k] += g
			}
		}
		o[i] = all[from:len(all):len(all)]
	}
	for i, p := range all {
		all[i].share = float32(float64(p.share) / norm[p.at])
	}
	return o, all
}

// newEye looks at the points b, lying the way t, against the light l; every
// window counts by its worth.
func (w *wound) newEye(l []float64, b []int, t int, worth []float64, m *memo) *eye {
	e := &eye{pixel: make([]float64, pixels), truth: smooth(l, 1.2), level: make([]float64, pixels), shift: make([]float64, pixels), win: make([]window, pixels), delta: make([]change, pixels), marked: make([]bool, pixels), active: make([]bool, pixels)}
	if m.dots == nil {
		m.dots, m.pixels = w.dots(t, m.pixels[:0])
	}
	e.dots = m.dots
	seenAt := make([]float64, pixels)
	for i, ps := range e.dots {
		for _, p := range ps {
			at, g := p.by()
			seenAt[at] += g
			e.level[at] += g * float64(b[i])
		}
	}
	for i, v := range e.truth {
		e.truth[i] = seen(v)
		e.pixel[i] = e.truth[i]
		if seenAt[i] > 0 {
			e.pixel[i] = seen(e.level[i])
		}
	}
	var g [7]float64
	all := 0.
	for i := range g {
		g[i] = math.Exp(-float64((i-3)*(i-3)) / 4.5)
		all += g[i]
	}
	for i, v := range g {
		for j, u := range g {
			e.kernel = append(e.kernel, pixel{int32((i-3)*side + j - 3), float32(v / all * u / all)})
		}
	}
	all = 0
	for y := 3; y < side-3; y++ {
		for x := 3; x < side-3; x++ {
			i := y*side + x
			a := &e.win[i]
			for _, p := range e.kernel {
				at, g := p.by()
				t, v := e.truth[i+at], e.pixel[i+at]
				a.target += g * t
				a.mean += g * v
				a.den += g * t * t
				a.variance += g * v * v
				a.cov += g * t * v
			}
			a.den -= a.target * a.target
			a.variance -= a.mean * a.mean
			a.cov -= a.mean * a.target
			dx, dy := float64(x-side/2)/side, float64(y-side/2)/side
			a.weight = (math.Sqrt(max(0., a.den)) + .01) * math.Exp(-(dx*dx+dy*dy)/(2*.3*.3)) * worth[i]
			all += a.weight
			a.den += least
		}
	}
	for i := range e.win {
		e.win[i].weight /= all
	}
	return e
}

// kept is the share of the detail there now.
func (e *eye) kept() (d float64) {
	for _, a := range e.win {
		if a.weight > 0 {
			d += a.weight * (2*a.cov + least) / (a.den + a.variance)
		}
	}
	return
}

// try is what the detail gains if the points i and j (-1: none) change;
// commit: they do.
func (e *eye) try(b []int, i, j int, commit bool) float64 {
	for _, id := range [2]int{i, j} {
		if id < 0 {
			continue
		}
		d := float64(1 - 2*b[id])
		for _, p := range e.dots[id] {
			at, g := p.by()
			if !e.marked[at] {
				e.marked[at] = true
				e.touched = append(e.touched, at)
			}
			e.shift[at] += g * d
		}
	}
	for _, k := range e.touched {
		l := e.level[k] + e.shift[k]
		x := k % side
		old, v := e.pixel[k], seen(l)
		for _, p := range e.kernel {
			at, g := p.by()
			a := k + at
			if a < 0 || a >= pixels || e.win[a].weight == 0 {
				continue
			}
			if dx := a%side - x; dx > 3 || dx < -3 {
				continue
			}
			if !e.active[a] {
				e.active[a] = true
				e.windows = append(e.windows, a)
			}
			d := &e.delta[a]
			h := g * (v - old)
			d.mean += h
			d.square += h * (v + old)
			d.cross += h * e.truth[k]
		}
		if commit {
			e.level[k], e.pixel[k] = l, v
		}
		e.marked[k], e.shift[k] = false, 0
	}
	score := 0.
	for _, k := range e.windows {
		a, d := &e.win[k], e.delta[k]
		cov := a.cov + d.cross - a.target*d.mean
		variance := a.variance + d.square - d.mean*(2*a.mean+d.mean)
		score += a.weight * ((2*cov+least)/(a.den+variance) - (2*a.cov+least)/(a.den+a.variance))
		if commit {
			a.mean += d.mean
			a.variance, a.cov = variance, cov
		}
		e.active[k], e.delta[k] = false, change{}
	}
	e.windows, e.touched = e.windows[:0], e.touched[:0]
	if commit {
		b[i] ^= 1
		if j >= 0 {
			b[j] ^= 1
		}
	}
	return score
}

// sweep changes the points, alone or with a near one the other way, whose
// bits saved (gain, at the price of a bit) are worth more than the detail
// lost; the detail d never goes below floor.
func (e *eye) sweep(w *wound, b []int, gain []float64, price, d, floor float64) {
	var ids []int
	for i, v := range gain {
		if v > -.3 {
			ids = append(ids, i)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return gain[ids[i]] > gain[ids[j]] })
	taken := make([]bool, many)
	for _, i := range ids {
		if taken[i] {
			continue
		}
		loss := e.try(b, i, -1, false)
		best, partner := loss+price*gain[i], -1
		for _, o := range w.ties[i] {
			j := int(o.k)
			if o.far() > 6.5 || taken[j] || b[j] == b[i] || gain[i]+gain[j] < -.6 {
				continue
			}
			l := e.try(b, i, j, false)
			if v := l + price*(gain[i]+gain[j]); v > best {
				best, partner, loss = v, j, l
			}
		}
		if best <= 0 || loss < 0 && d+loss < floor {
			continue
		}
		e.try(b, i, partner, true)
		d += loss
		for _, k := range [2]int{i, partner} {
			if k < 0 {
				continue
			}
			taken[k] = true
			for _, o := range w.ties[k] {
				if o.far() < 5 {
					taken[o.k] = true
				}
			}
		}
	}
}

func (w *wound) put(l []float64) []int {
	v := make([]int, many)
	for k := range v {
		if l[k] > w.thr[k] {
			v[k] = 1
		}
	}
	return v
}

// choose puts the points for the light l and, as they are written, changes
// those that save more than strength k lets the eye see; both: how much a
// point must also agree with the light on both its sides, for the ones after
// it are guessed by it. m is for this light alone.
func (w *wound) choose(l []float64, k float64, know func(b []int) *guesser, both float64, m *memo) []int {
	const s2 = 4 * 1.2 * 1.2
	v := w.put(l)
	e := make([]float64, many)
	for i := range e {
		e[i] = float64(v[i]) - l[i]
	}
	for _, part := range [...]float64{.3, .6, 1, 1, 1} {
		k := k * part
		c := slices.Clone(v)
		o := know(c)
		o.memo = m
		o.code(newEnc(), func(i int, p float64) {
			s := e[i] / (math.Pi * s2)
			for _, t := range w.ties[i] {
				s += math.Exp(-t.far()/s2) / (math.Pi * s2) * e[t.k]
			}
			d := 1 - 2*float64(c[i])
			worse := 2*d*s + 1/(math.Pi*s2)
			save := math.Log2(p / (1 - p))
			if both > 0 {
				g := m.both(w, i, c, l[i])
				save += both * within((g-w.thr[i])/.07*1.44, 8)
			}
			if c[i] == 1 {
				save = -save
			}
			x, y := w.x[i]/side, w.y[i]/side
			if save*k > worse*(.45+.55*math.Exp(-(x*x+y*y)/(2*.27*.27))) {
				c[i] = 1 - c[i]
				e[i] += d
			}
		})
		v = c
	}
	return v
}

// rate writes the points b and tells of each how many bits less there would
// be were it the other way: its own, and by the net those of the points it
// tells of.
func rate(b []int, t int, m *memo) (z []byte, gain []float64) {
	o := m.live(b, t)
	if m.gain == nil {
		m.gain = make([]float64, many)
	}
	gain = m.gain
	clear(gain)
	o.mend = func(i int) float64 {
		q := o.guess(i)
		gain[i] = float64(1-2*b[i]) * within(math.Log2(q/(1-q)), 11)
		if math.Abs(o.x) >= 9 {
			return q
		}
		var f [h2]float32
		for j, v := range &o.s.b {
			f[j] = o.w.out[j]
			if v < 0 {
				f[j] *= .1
			}
		}
		var grad [h1]float32
		sum96(&grad[0], &o.w.rows[0][0], &every[0], &f[0], h2)
		for k, v := range &o.s.a {
			if v < 0 {
				grad[k] *= .1
			}
		}
		var by [2 * fromN]float32 // what white, and black, at each point does
		dots96(&by[0], &o.w.in[13][0], &grad[0], len(by))
		for h, n := range &o.back[i] {
			if n < 0 {
				continue
			}
			u := float32(o.thr[n])
			turn := float64(1-2*b[n]) * o.a * float64((.3+u)*by[2*h]-(1.3-u)*by[2*h+1])
			gain[n] += (turn*(float64(b[i])-q) - .5*q*(1-q)*turn*turn) / math.Ln2
		}
		return q
	}
	r := newEnc()
	o.code(r, nil)
	return r.end(), gain
}

// waves is the price of a bit from sweep to sweep: up, further up, and back
// below, so that points given up for nothing come back.
var waves = func() (o []float64) {
	for i := range 11 {
		c := 14 + 6*float64(i)
		o = append(o, c, c*1.6, c*2.6, c*.7)
	}
	return append(o, 100, 150, 220, 0)
}()

// search looks for the fewest bytes with at least so much detail kept.
func (w *wound) search(b []int, light []float64, e *eye, target float64, t int, m *memo, stop func() bool) (z []byte) {
	for _, price := range waves {
		if stop() {
			return nil
		}
		y, g := rate(b, t, m)
		d := e.kept()
		if d >= target && (z == nil || len(y) < len(z)) {
			z = y
		}
		if price == 0 {
			break
		}
		for i := range b {
			v := m.both(w, i, b, light[i])
			g[i] = .45*g[i] + .55*float64(1-2*b[i])*within((v-w.thr[i])/(.07*math.Ln2), 8)
		}
		e.sweep(w, b, g, price*1e-6, d, target)
	}
	return z
}
