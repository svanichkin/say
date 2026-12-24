package dots

// memo keeps the light about every point for as long as the points around it
// stay: the writer's search codes nearly the same picture again and again.
type memo struct {
	far    farPlan
	l      *live     // one for all the times
	dots   [][]pixel // newEye's: the pixels each point is seen on
	pixels []pixel   // all of them
	gain   []float64 // rate's
	before [many]struct {
		key [2]uint64
		v   [4]float64
	}
	all [many]struct {
		key [2]uint64
		v   float64
	}
}

const sided = 23. // how far (squared) both looks

// keyOf: the points around, a bit each; the top bit tells it is filled in.
func keyOf(ps []near) (k [2]uint64) {
	for i, p := range ps {
		if p.v != 0 {
			k[i>>6] |= 1 << (i & 63)
		}
	}
	k[1] |= 1 << 63
	return
}

// lights is the light about point x from the points before it: broad, nearer,
// near, and with a slope.
func (m *memo) lights(x int, ps []near) (broad, middle, close, tilt float64) {
	var key [2]uint64
	if m != nil {
		key = keyOf(ps)
		if o := &m.before[x]; o.key == key {
			return o.v[0], o.v[1], o.v[2], o.v[3]
		}
	}
	broad = lightOf(ps, 14, .12, false, .6)
	middle = lightOf(ps, 6, .08, false, broad)
	close = lightOf(ps, 2.5, .07, false, middle)
	tilt = lightOf(ps, 8, .08, true, middle)
	if m != nil {
		m.before[x].key, m.before[x].v = key, [4]float64{broad, middle, close, tilt}
	}
	return
}

func newMemo() *memo { return &memo{far: farPlan{at: make([]spot, many*spots)}} }

// afresh forgets it all, for another way or light; the room stays.
func (m *memo) afresh() {
	clear(m.before[:])
	clear(m.all[:])
	m.far.upTo, m.dots = 0, nil
}

// both is the light about point i from the points on both its sides.
func (m *memo) both(w *wound, i int, b []int, from float64) float64 {
	var key [2]uint64
	n := 0
	for j := range w.ties[i] {
		if t := &w.ties[i][j]; t.far() < sided {
			key[n>>6] |= uint64(b[t.k]) << (n & 63)
			n++
		}
	}
	key[1] |= 1 << 63
	o := &m.all[i]
	if o.key != key {
		var buf [180]near
		ps := buf[:0]
		for _, t := range w.ties[i] {
			if d := t.far(); d < sided {
				dx, dy := t.by()
				ps = append(ps, near{dx, dy, d, w.thr[t.k], float64(b[t.k])})
			}
		}
		o.key, o.v = key, lightOf(ps, 3, .07, false, from)
	}
	return o.v
}

// live is newLive with what m keeps, good till the next one; m is for one
// way t.
func (m *memo) live(b []int, t int) *live {
	if m.l == nil {
		m.l = newLive(b, t)
	} else {
		m.l.afresh(b, t)
	}
	o := m.l
	o.memo, o.far.plan = m, &m.far
	return o
}
