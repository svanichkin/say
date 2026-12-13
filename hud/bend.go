package hud

import (
	"math"
	"sort"
)

// Radius is the radius of corners round of 100 round on a picture w x h: at
// 100 half its shorter side.
func Radius(w, h float64, round int) float64 { return min(w, h) / 2 * float64(round) / 100 }

// bend is a pane's rectangle with its corners rounded to r, and how a frame
// laid out along the straight sides goes round it: a side's stretch, 0..1
// along it, is the contour's from the middle of one corner to the middle of
// the next, and what stands out of the side stands out of the contour.
type bend struct {
	x, y, w, h, r float64
	ring          *ring // a form's outline in place of the rounded corners (nil: none)
}

// frame bends f, laid out round the rectangle with no corner cuts.
func (b bend) frame(f *Frame) {
	f.Inner, f.Outer = b.contour(f.Inner), b.contour(f.Outer)
	for _, group := range [][][]Pt{f.Plates, f.Rails, f.Cuts, f.Teeth} {
		for i, ps := range group {
			group[i] = b.path(b.side(ps...), append(ps[:len(ps):len(ps)], ps[0]))
		}
	}
	f.Nodes = nil
	for i, ps := range f.Traces {
		ps = b.path(b.side(ps...), ps)
		f.Traces[i] = ps
		f.Nodes = append(f.Nodes, ps[0], ps[len(ps)-1])
	}
}

// contour bends a line that goes all round, each piece along its own side.
func (b bend) contour(ps []Pt) []Pt {
	var out []Pt
	for i, p := range ps {
		q := ps[(i+1)%len(ps)]
		if p == q { // a corner not cut
			continue
		}
		piece := b.path(b.side(p, q), []Pt{p, q})
		out = append(out, piece[:len(piece)-1]...) // its end begins the next
	}
	return out
}

// path bends a line along side s, its pieces short enough to look curved.
func (b bend) path(s side, ps []Pt) []Pt {
	step := max(2, math.Sqrt(b.r)) // off the arc by an eighth of a pixel
	out := []Pt{b.at(s, ps[0])}
	for i := 1; i < len(ps); i++ {
		p, q := ps[i-1], ps[i]
		n := max(1, math.Ceil(math.Hypot(q[0]-p[0], q[1]-p[1])/step))
		for k := 1.0; k <= n; k++ {
			out = append(out, b.at(s, Pt{p[0] + (q[0]-p[0])*k/n, p[1] + (q[1]-p[1])*k/n}))
		}
	}
	return out
}

// side is the side a shape stands on: the one its middle is furthest out of.
func (b bend) side(ps ...Pt) side {
	var m Pt
	for _, p := range ps {
		m[0] += p[0] / float64(len(ps))
		m[1] += p[1] / float64(len(ps))
	}
	out := [4]float64{top: b.y - m[1], right: m[0] - b.x - b.w, bottom: m[1] - b.y - b.h, left: b.x - m[0]}
	best := top
	for s, d := range out {
		if d > out[best] {
			best = side(s)
		}
	}
	return best
}

// at is where a point of side s goes.
func (b bend) at(s side, p Pt) Pt {
	// Along the side, and out of it.
	length, along, out := b.w, p[0]-b.x, b.y-p[1]
	switch s {
	case bottom:
		out = p[1] - b.y - b.h
	case left:
		length, along, out = b.h, p[1]-b.y, b.x-p[0]
	case right:
		length, along, out = b.h, p[1]-b.y, p[0]-b.x-b.w
	}
	if b.ring != nil {
		q := b.ring.at(s, along/length, out)
		return Pt{b.x + q[0], b.y + q[1]}
	}
	// The same on the contour: half a corner, the straight, half a corner.
	half, straight := math.Pi/4*b.r, length-2*b.r
	on := max(0, min(1, along/length)) * (straight + 2*half)
	switch {
	case on < half:
		sin, cos := math.Sincos((half - on) / b.r)
		along, out = b.r-(b.r+out)*sin, (b.r+out)*cos-b.r
	case on > half+straight:
		sin, cos := math.Sincos((on - half - straight) / b.r)
		along, out = length-b.r+(b.r+out)*sin, (b.r+out)*cos-b.r
	default:
		along = b.r + on - half
	}
	switch s {
	case top:
		return Pt{b.x + along, b.y - out}
	case bottom:
		return Pt{b.x + along, b.y + b.h + out}
	case left:
		return Pt{b.x - out, b.y + along}
	}
	return Pt{b.x + b.w + out, b.y + along}
}

// Form is a picture's form (look.Edge): where its outline is on one w by h,
// its corners round of 100 round, at an angle from the middle, clockwise from
// the top, out pixels outside it.
type Form interface {
	Ring(w, h float64, round int) func(angle, out float64) (x, y float64)
}

// ring is a form's outline measured: how far along it each of its angles is.
type ring struct {
	of      func(angle, out float64) (x, y float64)
	along   [ringSteps + 1]float64 // from the top, clockwise
	corners [4]float64             // the rectangle's corners, along it: clockwise from the top left one (below 0)
}

const ringSteps = 720

func ringOf(form Form, w, h float64, round int) *ring {
	r := &ring{of: form.Ring(w, h, round)}
	x0, y0 := r.of(0, 0)
	_, low := r.of(math.Pi, 0)
	px, py := x0, y0
	for i := 1; i <= ringSteps; i++ {
		x, y := r.of(2*math.Pi*float64(i)/ringSteps, 0)
		r.along[i] = r.along[i-1] + math.Hypot(x-px, y-py)
		px, py = x, y
	}
	cx, cy := x0, (y0+low)/2
	for i, c := range [4]Pt{{0, 0}, {w, 0}, {w, h}, {0, h}} {
		a := math.Atan2(c[0]-cx, cy-c[1])
		if a < 0 {
			a += 2 * math.Pi
		}
		k := a / (2 * math.Pi) * ringSteps
		n := min(int(k), ringSteps-1)
		r.corners[i] = r.along[n] + (r.along[n+1]-r.along[n])*(k-float64(n))
	}
	r.corners[0] -= r.along[ringSteps]
	return r
}

// at is the point on of the way (0 to 1) along side s of the rectangle, out
// of the form as far as it is out of the side.
func (r *ring) at(s side, on, out float64) Pt {
	on = max(0, min(1, on))
	all := r.along[ringSteps]
	var from, to float64
	switch s {
	case top:
		from, to = r.corners[0], r.corners[1]
	case right:
		from, to = r.corners[1], r.corners[2]
	case bottom: // from the left
		from, to = r.corners[3], r.corners[2]
	default: // from the top
		from, to = r.corners[0]+all, r.corners[3]
	}
	d := math.Mod(from+(to-from)*on+all, all)
	n := min(max(1, sort.SearchFloat64s(r.along[:], d)), ringSteps)
	k := float64(n)
	if step := r.along[n] - r.along[n-1]; step > 0 {
		k -= (r.along[n] - d) / step
	}
	x, y := r.of(2*math.Pi*k/ringSteps, out)
	return Pt{x, y}
}

// cutOff is what the rectangle x, y, w, h loses to its frame's inner line:
// at each corner, from the corner itself along the line.
func cutOff(inner []Pt, x, y, w, h float64) [][]Pt {
	var out [][]Pt
	for _, c := range [4]Pt{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}} {
		near := func(i int) bool {
			p := inner[(i+len(inner))%len(inner)]
			return math.Abs(p[0]-c[0]) < w/2 && math.Abs(p[1]-c[1]) < h/2
		}
		ps := []Pt{c}
		for i := range inner {
			if near(i) && !near(i-1) { // the line comes to the corner
				for k := i; near(k) && k < i+len(inner); k++ {
					ps = append(ps, inner[k%len(inner)])
				}
				break
			}
		}
		if len(ps) > 2 {
			out = append(out, ps)
		}
	}
	return out
}
