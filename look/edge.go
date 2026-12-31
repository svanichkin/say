package look

import (
	"encoding/json"
	"image/color"
	"math"
)

// The shapes a person's picture is cut to (Face.Form).
const (
	FormSquare   = "square"
	FormWide     = "wide" // a rectangle by the golden ratio
	FormTall     = "tall" // the same held upright
	FormOval     = "oval"
	FormOvalTall = "ovalTall"
	FormTriangle = "triangle"
	FormHexagon  = "hexagon"
	FormStar     = "star"   // Points and Deep its own
	FormFlower   = "flower" // as many petals as Points, as Deep
	FormHeart    = "heart"
)

// Forms are all of them, as they are offered.
var Forms = []string{FormSquare, FormWide, FormTall, FormOval, FormOvalTall, FormTriangle, FormHexagon, FormStar, FormFlower, FormHeart}

// The ways an edge goes into transparency (Face.Curve): evenly across its
// width; slowly at the edge, quickly inside; quickly at the edge, slowly
// inside; crumbled into squares; a newspaper's dots, smaller to the edge;
// stripes, thinner to the edge; torn as paper.
const (
	CurveLinear = iota
	CurveExp
	CurveExpInverse
	CurvePixels
	CurveDots
	CurveStripes
	CurveTorn
	curves
)

// Grained tells an effect made of grains (Face.Grain); Scattered, of grains
// at random (Face.Scatter).
func Grained(curve int) bool   { return curve >= CurvePixels }
func Scattered(curve int) bool { return curve == CurvePixels || curve == CurveTorn }

// Rounds tells a form whose corners Face.Round rounds; Pointed, one of
// Face.Points and Face.Deep.
func Rounds(form string) bool {
	switch form {
	case FormOval, FormOvalTall, FormFlower, FormHeart:
		return false
	}
	return true
}

func Pointed(form string) bool { return form == FormStar || form == FormFlower }

// The ways the edge and the neon move (Face.Move), as fast as Face.Motion,
// as strongly as Face.Force: a band running down across the face, the edge
// further in and the neon brighter in it; rows jerked aside now and then,
// inside the form.
const (
	MoveBand   = "band"
	MoveGlitch = "glitch"
)

// Moves are all of them, as they are offered.
var Moves = []string{MoveBand, MoveGlitch}

// Edge is what a picture's mask is made of: its form and its edge's fading.
// It travels with a picture, so one drawn and kept is drawn again when any
// of it changes. The zero one: a rectangle, its edges sharp.
type Edge struct {
	Form    string `json:"form,omitempty"`
	Points  int    `json:"points,omitempty"`
	Deep    int    `json:"deep,omitempty"`
	Fade    int    `json:"fade,omitempty"` // 0 to 100 of the way from the edge to the middle
	Curve   int    `json:"curve,omitempty"`
	Grain   int    `json:"grain,omitempty"`
	Scatter int    `json:"scatter,omitempty"`
	Move    string `json:"move,omitempty"`  // how it moves (MoveBand, MoveGlitch; "": still)
	Force   int    `json:"force,omitempty"` // how strongly, 0 to 100 (50: as it always did)
}

// PictureEdge is the edge chosen (none until a shape is). What does not
// show in it is left out: a slider of another form or effect changes nothing.
func PictureEdge() Edge { return FaceNow().Edge() }

// Edge is PictureEdge of f.
func (f Face) Edge() Edge {
	if !f.Chosen {
		return Edge{}
	}
	e := Edge{Form: f.Form, Fade: f.Fade}
	if f.Motion > 0 {
		e.Move, e.Force = f.Move, f.Force
	}
	if Pointed(f.Form) {
		e.Points, e.Deep = f.Points, f.Deep
	}
	if f.Fade > 0 {
		e.Curve = f.Curve
		if Grained(f.Curve) {
			e.Grain = f.Grain
		}
		if Scattered(f.Curve) {
			e.Scatter = f.Scatter
		}
	}
	return e
}

// On tells whether a picture needs the mask: its rectangle's round corners
// alone are cut by who draws it.
func (e Edge) On() bool {
	return e.Fade > 0 || e.Shaped()
}

// Shaped tells whether the form is no rectangle: a frame goes round it.
func (e Edge) Shaped() bool {
	switch e.Form {
	case "", FormSquare, FormWide, FormTall:
		return false
	}
	return true
}

// Bare is the form alone, its edge sharp: what a frame goes round.
func (e Edge) Bare() Edge { return Edge{Form: e.Form, Points: e.Points, Deep: e.Deep} }

// Key is the edge as text ("": none, On false), EdgeOf the edge of it: for
// who draws outside Go.
func (e Edge) Key() string {
	if !e.On() {
		return ""
	}
	data, _ := json.Marshal(e)
	return string(data)
}

func EdgeOf(key string) (e Edge) {
	_ = json.Unmarshal([]byte(key), &e)
	return e
}

// outline is an edge on a picture w by h, its corners round of 100 round:
// what its form needs, worked out once for all its pixels.
type outline struct {
	Edge
	w, h, half float64 // half: half the shorter side
	long       float64 // half the longer: the same for every form in its square (FaceIn), so what is measured by it does not change with the form
	round      int
	// A star of n points (a triangle and a hexagon are its shallowest): one
	// half of one point, the rest folded onto it.
	n           int
	tip, notch  [2]float64 // that half's line, shrunk by the corners' radius
	corner      float64
	cx, cy      float64
	grain, fade float64
	at          float64 // where the edge's Move is (0: still)
}

func (e Edge) outline(w, h float64, round int, at float64) *outline {
	o := &outline{Edge: e, w: w, h: h, half: min(w, h) / 2, long: max(w, h) / 2, round: round, cx: w / 2, cy: h / 2}
	if e.Move != "" {
		o.at = at
	}
	o.grain = max(1, o.long*(0.02+0.28*float64(e.Grain)/100))
	o.fade = o.half * float64(e.Fade) / 100
	switch e.Form {
	case FormTriangle:
		o.star(3, 0)
	case FormHexagon:
		o.star(6, 0)
	case FormStar:
		o.star(max(3, e.Points), e.Deep)
	}
	return o
}

// star lays out n points as large as the picture holds, deep of 100 from
// the plain polygon to thin rays.
func (o *outline) star(n, deep int) {
	o.n = n
	a := math.Pi / float64(n)
	in := math.Cos(a) * (1 - 0.8*float64(deep)/100) // the notches' distance, a tip's being 1
	nx, ny := in*math.Sin(a), in*math.Cos(a)
	// How far the line from a tip to a notch is from the middle: the corners
	// at their roundest are that circle.
	apothem := nx / math.Hypot(nx, 1-ny)
	if deep == 0 {
		apothem = in
	}
	corner := apothem * float64(o.round) / 100
	k := 1 - float64(o.round)/100
	// Its box, the tips' and the corners' round them, fitted to the picture.
	left, top, bottom := 0.0, 0.0, 0.0
	for i := range n {
		s, c := math.Sincos(2 * a * float64(i))
		left, top, bottom = max(left, k*math.Abs(s)), max(top, k*c), max(bottom, -k*c)
	}
	size := min(o.w/(2*(left+corner)), o.h/(top+bottom+2*corner))
	o.cy = (o.h-(top+bottom+2*corner)*size)/2 + (top+corner)*size
	o.corner = corner * size
	o.tip, o.notch = [2]float64{0, k * size}, [2]float64{nx * k * size, ny * k * size}
}

// depth is how far (x, y) is inside the form (negative: outside).
func (o *outline) depth(x, y float64) float64 {
	x, y = x-o.cx, o.cy-y // from the middle, up
	if o.n > 0 {
		// Turned and mirrored onto the half point beside the top.
		a := math.Pi / float64(o.n)
		t := math.Abs(math.Remainder(math.Atan2(x, y), 2*a))
		r := math.Hypot(x, y)
		px, py := r*math.Sin(t), r*math.Cos(t)
		ex, ey := o.notch[0]-o.tip[0], o.notch[1]-o.tip[1]
		qx, qy := px-o.tip[0], py-o.tip[1]
		l := ex*ex + ey*ey
		if l == 0 {
			return o.corner - r
		}
		on := min(max(0, (qx*ex+qy*ey)/l), 1)
		d := math.Hypot(qx-on*ex, qy-on*ey)
		if qx*ey-qy*ex > 0 { // the middle's side of the line
			d = -d
		}
		return o.corner - d
	}
	switch o.Form {
	case FormOval, FormOvalTall:
		a, b := o.w/2, o.h/2
		k0, k1 := math.Hypot(x/a, y/b), math.Hypot(x/(a*a), y/(b*b))
		if k1 == 0 {
			return o.half
		}
		return k0 * (1 - k0) / k1
	case FormFlower:
		n, deep := float64(max(3, o.Points)), 0.5*float64(o.Deep)/100
		t := math.Atan2(x, y)
		r := o.half * (1 - deep*(1-math.Cos(n*t))/2)
		slope := o.half * deep * n * math.Sin(n*t) / 2 / r
		return (r - math.Hypot(x, y)) / math.Sqrt(1+slope*slope)
	case FormHeart:
		const wide, tall = 1.2072, 1.1036 // the unit heart's box
		k := min(o.w/wide, o.h/tall)
		x, y = math.Abs(x)/k, y/k+tall/2
		if x+y > 1 {
			return k * (math.Sqrt2/4 - math.Hypot(x-0.25, y-0.75))
		}
		m := max(x+y, 0) / 2
		d := min(math.Hypot(x, y-1), math.Hypot(x-m, y-m))
		if x > y {
			d = -d
		}
		return k * d
	}
	return RoundedDepth(x+o.cx, o.cy-y, o.w, o.h, o.half*float64(o.round)/100)
}

// Ring tells where the form's outline is on a picture w by h: at an angle
// from its middle (clockwise from the top), out pixels outside it.
func (e Edge) Ring(w, h float64, round int) func(angle, out float64) (x, y float64) {
	o := e.outline(w, h, round, 0)
	return func(angle, out float64) (x, y float64) {
		sin, cos := math.Sincos(angle)
		near, far := 0.0, w+h+out
		for range 24 {
			r := (near + far) / 2
			if x, y = o.cx+r*sin, o.cy-r*cos; o.depth(x, y) > -out {
				near = r
			} else {
				far = r
			}
		}
		return x, y
	}
}

// edgeSteps is how many steps of transparency a crumbled or a torn edge has.
const edgeSteps = 4

// alpha is how opaque the picture is at (x, y), 0 to 1: as the edge's Move
// has it now.
func (o *outline) alpha(x, y float64) float64 {
	if o.at == 0 {
		return o.still(x, y)
	}
	if dx := o.jerk(y); dx != 0 { // the row moved aside, cut where it stands: nothing out of the form
		return min(o.still(x, y), o.still(x+dx, y))
	}
	base := max(o.fade, o.half*0.12) * o.force() // how far the edge goes in at most
	if o.Move == MoveBand {
		return o.moved(x, y, base*o.band(y))
	}
	return o.still(x, y)
}

// moved is still's alpha with the edge in by in pixels: the picture as
// much smaller, its edge as wide.
func (o *outline) moved(x, y, in float64) float64 {
	if in <= 0 {
		return o.still(x, y)
	}
	cx, cy := o.cx, o.cy
	k := max(0.05, 1-in/o.half)
	return o.still(cx+(x-cx)/k, cy+(y-cy)/k)
}

// force is how strongly the edge moves: 0 not at all, 1 as it always did,
// 2 twice that.
func (o *outline) force() float64 { return float64(o.Force) / 50 }

// band is how much a band running down the picture is at y, 0 to 1: it
// crosses it in 3 of at, a fifth of its height wide.
func (o *outline) band(y float64) float64 {
	wide := o.h / 5
	t := o.at / 3
	mid := (t-math.Floor(t))*(o.h+2*wide) - wide
	d := math.Abs(y-mid) / wide
	if d >= 1 {
		return 0
	}
	return (1 + math.Cos(math.Pi*d)) / 2
}

// jerk is how far the row at y is moved aside now (Move glitch): a few rows
// at a time, each for a moment; within the form, as all of a Move.
func (o *outline) jerk(y float64) float64 {
	if o.Move != MoveGlitch {
		return 0
	}
	k := o.force()
	slot, row := math.Floor(o.at*4), math.Floor(y/max(1, o.h/14))
	if k == 0 || random(slot, row) < 1-0.09*k { // the stronger, the more rows
		return 0
	}
	return (random(row, slot) - 0.5) * o.half * 0.35 * k
}

// still is how opaque the picture is at (x, y), the edge where it stands.
func (o *outline) still(x, y float64) float64 {
	if o.fade == 0 {
		return clamp(o.depth(x, y) + 0.5) // a pixel wide: smooth
	}
	g := o.grain
	switch o.Curve {
	case CurvePixels:
		cx, cy := math.Floor(x/g), math.Floor(y/g)
		t := clamp(o.depth((cx+0.5)*g, (cy+0.5)*g) / o.fade)
		h := random(cx, cy)
		// Scattered most where the edge is half gone, not at its ends.
		return math.Round(clamp(t+float64(o.Scatter)/100*(h-0.5)*5*t*(1-t))*edgeSteps) / edgeSteps
	case CurveDots:
		u, v := (x+y)/math.Sqrt2/g, (y-x)/math.Sqrt2/g // a newspaper's, on the slant
		u0, v0 := math.Floor(u)+0.5, math.Floor(v)+0.5
		d := o.depth((u0-v0)*g/math.Sqrt2, (u0+v0)*g/math.Sqrt2)
		t := clamp(d / o.fade)
		if t == 0 {
			return 0
		}
		return clamp((0.75*math.Sqrt(t)-math.Hypot(u-u0, v-v0))*g + 0.5)
	case CurveStripes:
		t := clamp(o.depth(x, y) / o.fade)
		if t == 0 {
			return 0
		}
		s := y / g / 1.5
		return clamp((t/2-math.Abs(s-math.Floor(s)-0.5))*g*1.5 + 0.5)
	case CurveTorn:
		d, s := o.depth(x, y), float64(o.Scatter)/100
		if d <= 0 || d >= o.fade {
			return clamp(d)
		}
		// Layers of paper, each torn a little further in than the one
		// below, its line rougher.
		rough, fine := noise(x/g/2, y/g/2), noise(x/g*2, y/g*2)
		a := 0.0
		for i := range edgeSteps {
			k := s * (0.2 + 0.15*float64(i))
			a += clamp(d - o.fade*(0.4*float64(i)/(edgeSteps-1)+0.6*(rough*(1-k)+fine*k)) + 0.5)
		}
		return a / edgeSteps
	}
	return EdgeAlpha(o.depth(x, y), o.fade, o.Curve)
}

// lit is how bright the neon is at y as the edge's Move has it now.
func (o *outline) lit(y float64) float64 {
	if o.Move != MoveBand {
		return 1 // a glitch's: inside the form alone, the neon as it stands
	}
	k := min(1, o.force()/2) // dark out of the band at force 100; in it no brighter (its bytes would overflow)
	return max(0, 1-1.2*k*(1-o.band(y)))
}

func clamp(v float64) float64 { return min(max(0, v), 1) }

// random is a number from 0 to 1 of a place's own, the same each time: a
// scattered edge does not flicker over a video.
func random(x, y float64) float64 {
	h := uint32(int32(x))*0x9E3779B1 ^ uint32(int32(y))*0x85EBCA77
	h ^= h >> 15
	h *= 0x2C1B3C6D
	h ^= h >> 12
	h *= 0x297A2D39
	h ^= h >> 15
	return float64(h) / (1 << 32)
}

// noise is random smoothed between the whole places, 0 to 1.
func noise(x, y float64) float64 {
	x0, y0 := math.Floor(x), math.Floor(y)
	fx, fy := x-x0, y-y0
	fx, fy = fx*fx*(3-2*fx), fy*fy*(3-2*fy)
	top := random(x0, y0)*(1-fx) + random(x0+1, y0)*fx
	low := random(x0, y0+1)*(1-fx) + random(x0+1, y0+1)*fx
	return top*(1-fy) + low*fy
}

// EdgeAlpha is how opaque a picture is d from its edge (inside it), the edge
// fading over width as curve goes: 0 at the edge, 1 width in and further.
func EdgeAlpha(d, width float64, curve int) float64 {
	if width <= 0 || d >= width {
		return 1
	}
	if d <= 0 {
		return 0
	}
	t := d / width
	const k = 4 // how steep the exponents are
	switch curve {
	case CurveExp:
		return math.Expm1(k*t) / math.Expm1(k)
	case CurveExpInverse:
		return -math.Expm1(-k*t) / -math.Expm1(-k)
	}
	return t
}

// RoundedDepth is how far (x, y) is inside a w by h rectangle whose corners
// are rounded by r (negative: outside), the distance to its nearest edge.
func RoundedDepth(x, y, w, h, r float64) float64 {
	r = min(max(0, r), w/2, h/2)
	qx := math.Abs(x-w/2) - (w/2 - r)
	qy := math.Abs(y-h/2) - (h/2 - r)
	out := math.Hypot(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - r
	return -out
}

// Alpha is how opaque a picture w by h is at (x, y), 0 to 1: for a pixel or
// two; a whole picture's are Each's or Mask's.
func (e Edge) Alpha(x, y, w, h float64, round int) float64 {
	if !e.On() {
		return 1
	}
	return e.outline(w, h, round, 0).alpha(x, y)
}

// Each gives f how opaque each pixel of a picture w by h is, 0 to 255.
func (e Edge) Each(w, h, round int, f func(x, y int, a byte)) { e.each(w, h, round, 0, f) }

func (e Edge) each(w, h, round int, at float64, f func(x, y int, a byte)) {
	o, on := e.outline(float64(w), float64(h), round, at), e.On() || round > 0
	for y := range h {
		for x := range w {
			a := byte(255)
			if on {
				a = byte(255*o.alpha(float64(x)+.5, float64(y)+.5) + .5)
			}
			f(x, y, a)
		}
	}
}

// Mask fills a premultiplied white RGBA mask, one sample per pixel. at is
// where its motion is (0: still).
func (e Edge) Mask(pix []byte, w, h, round int, at float64) {
	e.each(w, h, round, at, func(x, y int, a byte) {
		i := (y*w + x) * 4
		pix[i], pix[i+1], pix[i+2], pix[i+3] = a, a, a, a
	})
}

// Glow fills a premultiplied RGBA picture with the form's outline as a neon
// tube of the hue (degrees): w by h, the form in it margin from each side,
// power of 100 bright and wide; at is where its Move is (0: still, lit
// evenly).
func (e Edge) Glow(pix []byte, w, h, margin, round, hue, power int, at float64) {
	o := e.outline(float64(w-2*margin), float64(h-2*margin), round, 0)
	if e.Move != "" {
		o.at = at
	}
	tube := max(0.8, o.long*0.012)
	spread := max(1, float64(margin)*(0.12+0.23*float64(power)/100))
	bright := 0.35 + 0.65*float64(power)/100
	c := HueColour(hue)
	for y := range h {
		for x := range w {
			fx, fy := float64(x-margin)+.5, float64(y-margin)+.5
			light := bright
			if o.at != 0 {
				light *= o.lit(fy)
			}
			d := math.Abs(o.depth(fx, fy))
			core := clamp(tube - d + 0.5)
			a := max(core, math.Exp(-d/spread)*0.85) * light
			// The glow out at the picture's own edge: none cut straight.
			if margin > 0 {
				a *= clamp(float64(min(x, y, w-1-x, h-1-y)) / float64(margin) * 2)
			}
			i := (y*w + x) * 4
			for k, v := range [3]uint8{c.R, c.G, c.B} {
				pix[i+k] = byte((float64(v)*(1-0.75*core)+255*0.75*core)*a + .5)
			}
			pix[i+3] = byte(255*a + .5)
		}
	}
}

// HueColour is the full colour of a hue in degrees.
func HueColour(hue int) color.RGBA {
	part := func(n float64) uint8 {
		k := math.Mod(n+float64(hue)/60, 6)
		return uint8(255 * (1 - clamp(min(k, 4-k))))
	}
	return color.RGBA{part(5), part(3), part(1), 255}
}

// SplitTurn is the step of SplitColours' hue: six of them, 0 to 300.
const SplitTurn = 60

// splitOrders are which of red, green and blue goes to the left, stays and
// goes to the right, by SplitTurn: each swaps two of the one before.
var splitOrders = [360 / SplitTurn][3]int{{0, 1, 2}, {1, 0, 2}, {1, 2, 0}, {2, 1, 0}, {2, 0, 1}, {0, 2, 1}}

// SplitColours are the three lights a picture comes apart into (Split), by
// hue (the nearest SplitTurn): the one to the left, the one staying, the one
// to the right. Each is red, green or blue whole: a colour shared between
// lights would be mixed with itself moved, and grey. Hue 0: red, green, blue.
func SplitColours(hue int) (c [3][3]float64) {
	for i, k := range splitOrders[(hue+SplitTurn/2)/SplitTurn%len(splitOrders)] {
		c[i][k] = 1
	}
	return c
}

// Split takes a picture (w by h, RGBA, opaque) apart by colour
// (SplitColours): one moved by pixels to the left, one as far to the right,
// as a badly joined television's; at its sides the last pixel goes on.
// Before the picture is cut to its form.
func Split(pix []byte, w, h, by, hue int) {
	if by <= 0 {
		return
	}
	c := SplitColours(hue)
	row := make([]byte, w*4)
	for y := range h {
		line := pix[y*w*4:][:w*4]
		copy(row, line)
		for x := range w {
			l, r := min(x+by, w-1)*4, max(x-by, 0)*4
			for k := range 3 {
				line[x*4+k] = byte(c[0][k]*float64(row[l+k]) + c[1][k]*float64(row[x*4+k]) + c[2][k]*float64(row[r+k]) + .5)
			}
		}
	}
}
