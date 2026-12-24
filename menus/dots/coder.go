package dots

import "math"

// bitCoder is a binary arithmetic coder, both ways: bit codes b, or reads it.
type bitCoder struct {
	dec       bool
	x1, x2, x uint32
	buf       []byte
	pos       int
}

func newEnc() *bitCoder { return &bitCoder{x2: math.MaxUint32} }
func newDec(b []byte) *bitCoder {
	r := &bitCoder{dec: true, x2: math.MaxUint32, buf: b}
	for range 4 {
		r.x = r.x<<8 | uint32(r.next())
	}
	return r
}

// next: zeros after the end (end leaves them out).
func (r *bitCoder) next() byte {
	if r.pos < len(r.buf) {
		r.pos++
		return r.buf[r.pos-1]
	}
	return 0
}

// bit: p is the chance of a 1.
func (r *bitCoder) bit(p float64, b int) int {
	q := uint64(min(65535-32, max(32, p*65536)))
	m := r.x1 + uint32(uint64(r.x2-r.x1)*q>>16)
	if r.dec {
		b = 0
		if r.x <= m {
			b = 1
		}
	}
	if b == 1 {
		r.x2 = m
	} else {
		r.x1 = m + 1
	}
	for (r.x1^r.x2)>>24 == 0 {
		if r.dec {
			r.x = r.x<<8 | uint32(r.next())
		} else {
			r.buf = append(r.buf, byte(r.x2>>24))
		}
		r.x1 <<= 8
		r.x2 = r.x2<<8 | 255
	}
	return b
}

// end: the fewest bytes that fall inside.
func (r *bitCoder) end() []byte {
	for n := 0; n <= 4; n++ {
		low := uint64(1)<<(32-8*n) - 1
		if v := (uint64(r.x1) + low) &^ low; v <= uint64(r.x2) {
			for i := range n {
				r.buf = append(r.buf, byte(v>>(24-8*i)))
			}
			break
		}
	}
	for len(r.buf) > 0 && r.buf[len(r.buf)-1] == 0 {
		r.buf = r.buf[:len(r.buf)-1]
	}
	return r.buf
}

// chance is an adaptive one: p of a 1, n how much it has seen.
type chance struct{ p, n float64 }

const (
	lights = 4  // the light about a point, by its spread
	places = 11 // what stands beside it
)

// guesser is what both sides have learnt of the picture so far, and the
// first guess of a point from the points before it.
type guesser struct {
	*wound
	b     []int
	ctx   [places][324]chance
	mix   [12][lights + places]float64
	last  [33][24]chance
	memo  *memo
	first float64             // the guess, unmended
	in    [lights]float64     // the light as the mix sees it
	mend  func(k int) float64 // a better guess
	told  func(k, v int)      // what came
}

func newGuesser(b []int) *guesser {
	g := &guesser{wound: spiral()}
	g.afresh(b)
	return g
}

// afresh forgets all that was learnt, for the points b.
func (g *guesser) afresh(b []int) {
	g.b, g.memo, g.mend, g.told = b, nil, nil, nil
	clear(g.ctx[:])
	for k := range g.mix {
		for i := range g.mix[k] {
			g.mix[k][i] = .06
			if i < lights {
				g.mix[k][i] = .13
			}
		}
	}
	for i := range g.last {
		for j := range g.last[i] {
			g.last[i][j] = chance{sq((float64(j) - 11.5) / 2), 6}
		}
	}
}

// near is a point beside: where, how far (squared), its threshold, itself.
type near struct{ dx, dy, d, t, v float64 }

// lightOf is the light that makes the points ps come out as they did under
// their thresholds, the nearer the more, held to from; slope: it may change
// across.
func lightOf(ps []near, far, s float64, slope bool, from float64) float64 {
	var a, v, w, dx, dy, t, e, c [182]float64 // tells writes by twos
	n := 0
	for i := range ps {
		p := &ps[i]
		if p.d > 4*far { // exp(-4) < .02
			continue
		}
		if x := exp(-p.d / far); x >= .02 {
			v[n], w[n], dx[n], dy[n], t[n] = p.v, x, p.dx, p.dy, p.t
			n++
		}
	}
	const hold, flat = 1.5, 60.
	l, gx, gy := from, 0., 0.
	for range 5 {
		g, h := mul(from-l, hold), hold
		if !slope {
			for i, t := range t[:n] {
				a[i] = l - t
			}
			if n > 0 {
				tells(&e[0], &c[0], &a[0], &v[0], &w[0], &s, &tellsBy[0][0], n)
			}
			for i, e := range e[:n] {
				g += e
				h += c[i]
			}
			l += within(g/h, .3)
		} else { // three unknowns at once
			ax, ay, hx, hy, hxy, lx, ly := -mul(gx, flat), -mul(gy, flat), flat, flat, 0., 0., 0.
			for i, t := range t[:n] {
				a[i] = l + mul(gx, dx[i]) + mul(gy, dy[i]) - t
			}
			if n > 0 {
				tells(&e[0], &c[0], &a[0], &v[0], &w[0], &s, &tellsBy[0][0], n)
			}
			for i, e := range e[:n] {
				c, dx, dy := c[i], dx[i], dy[i]
				g += e
				h += c
				ax += mul(e, dx)
				ay += mul(e, dy)
				x, y := mul(c, dx), mul(c, dy)
				hx += mul(x, dx)
				hy += mul(y, dy)
				hxy += mul(x, dy)
				lx += x
				ly += y
			}
			m1, m2, m3 := mul(hx, hy)-mul(hxy, hxy), mul(lx, hy)-mul(hxy, ly), mul(lx, hxy)-mul(hx, ly)
			n1, n2, n3 := mul(ax, hy)-mul(hxy, ay), mul(ax, hxy)-mul(hx, ay), mul(lx, ay)-mul(ax, ly)
			d := mul(h, m1) - mul(lx, m2) + mul(ly, m3)
			l += within((mul(g, m1)-mul(lx, n1)+mul(ly, n2))/d, .3)
			gx += within((mul(h, n1)-mul(g, m2)+mul(ly, n3))/d, .1)
			gy += within((-mul(h, n2)-mul(lx, n3)+mul(g, m3))/d, .1)
		}
		l = max(-.25, min(1.25, l))
	}
	return l
}

func cut(v float64, k int) int { return max(0, min(k-1, int((v+3)/6*float64(k)))) }

// code writes or reads every point; pick may put another point than the one
// there, knowing its guess.
func (g *guesser) code(r *bitCoder, pick func(k int, p float64)) {
	b := g.b
	for x := range b {
		t := g.thr[x]
		var buf [180]near
		ps := buf[:0]
		up, dn, like := 2, 2, 2
		bu, bd, bl := 9., 9., 9.
		some := 0
		for _, o := range g.ties[x] {
			if int(o.k) >= x {
				continue
			}
			dx, dy := o.by()
			d := mul(dx, dx) + mul(dy, dy)
			v, q := b[o.k], g.thr[o.k]
			ps = append(ps, near{dx, dy, d, q, float64(v)})
			if d > 18.5 {
				continue
			}
			some |= 1 << v
			f := mul(.012, d)
			if c := math.Abs(q-t) + f; c < bl {
				bl, like = c, v
			}
			if c := q - t + f; q >= t && c < bu {
				bu, up = c, v
			}
			if c := t - q + f; q < t && c < bd {
				bd, dn = c, v
			}
		}
		look := func(i, j int) int { // i along, j turns in
			c := i + 6
			if j > 0 {
				c = 6 + (j-1)*13 + i + 6
			}
			if o := g.back[x][c]; o >= 0 {
				return b[o]
			}
			return 0
		}
		broad, middle, close, tilt := g.memo.lights(x, ps)
		in := [lights + places]float64{(broad - t) / .12, (middle - t) / .1, (close - t) / .12, (tilt - t) / .1}
		for i := range in[:lights] {
			in[i] = within(in[i]*.9, 7)
		}
		c4 := look(-1, 0) | look(0, 1)<<1 | look(-1, 1)<<2 | look(1, 1)<<3
		c6 := c4 | look(-2, 0)<<4 | look(0, 2)<<5
		ud := up*3 + dn
		lv := func(v float64) int { return max(0, min(11, int((v+.1)/1.2*12))) }
		tb := int(t * 11.99)
		c := [places]int{c4, c6, lv(middle)*12 + tb, lv(close)*12 + tb, ud*3 + like, cut(in[1], 24), cut(in[3], 24)*4 + some, cut(in[2], 16)*16 + cut(in[1], 16), cut(in[3], 12)*27 + ud*3 + like, c4*8 + cut(in[3], 8), cut(in[0], 12)*12 + cut(in[3], 12)}
		set := 0
		if some != 3 {
			set = 1 + some&1
		}
		set = set*4 + min(3, int(math.Abs(middle-broad)*20))
		var ms [places]*chance
		z := 0.
		for i, k := range c {
			m := &g.ctx[i][k]
			if m.n == 0 {
				m.p, m.n = sq(in[3]*.8), 1
			}
			ms[i] = m
			in[lights+i] = st(m.p) * min(1, .35+m.n/12)
		}
		for i, v := range in {
			z += mul(g.mix[set][i], v)
		}
		p := sq(z)
		h := max(0, min(31.99, (within(z, 8)+8)*2))
		hi := int(h)
		f := h - float64(hi)
		k := set / 4 * 8
		if like < 2 {
			k += 1 + like
		}
		a0, a1 := &g.last[hi][k], &g.last[hi+1][k]
		if a0.n == 6 {
			a0.p, a0.n = sq(float64(hi)/2-8), 6.01
		}
		if a1.n == 6 {
			a1.p, a1.n = sq(float64(hi+1)/2-8), 6.01
		}
		g.first = mul(.6, p) + mul(.4, mul(a0.p, 1-f)+mul(a1.p, f))
		copy(g.in[:], in[:lights])
		q := g.first
		if g.mend != nil {
			q = g.mend(x)
		}
		if pick != nil {
			pick(x, q)
		}
		b[x] = r.bit(q, b[x])
		v := float64(b[x])
		if g.told != nil {
			g.told(x, b[x])
		}
		a0.p += (v - a0.p) * (1 - f) / (a0.n + 1.3)
		a1.p += (v - a1.p) * f / (a1.n + 1.3)
		a0.n, a1.n = min(a0.n+1-f, 120), min(a1.n+f, 120)
		for i, x := range in {
			g.mix[set][i] += mul(mul(.004, v-p), x)
		}
		for _, m := range ms {
			m.p += (v - m.p) / (m.n + 1.3)
			m.n = min(m.n+1, 255)
		}
	}
}
