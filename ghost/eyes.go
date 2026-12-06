package ghost

import (
	"image/color"
	"math"
	"math/rand"
	"slices"
	"time"

	"github.com/svanichkin/say/face"
)

// Ghost mode's picture: a black rectangle with nothing on it, level (or turned
// with the eyes: Tilt), over
// the eyes of every face (or the face, or not black: Cover, Fill), drawn into the camera's frame before anything else
// gets it, so open eyes never leave this computer. A frame whose eyes are not
// found is not given on: the last covered one stands in its place, broken up
// by a glitch; before there is any, black.

const (
	eyesLeast     = 0.7                    // a face from this score on
	eyesTrust     = 0.85                   // below it its eyes' points are not trusted: the whole face covered (a face turned)
	eyesApart     = 0.25                   // nor when the eyes are less apart than this of the face's width
	eyesApartMost = 0.7                    // or more
	eyesRollMost  = 35 * math.Pi / 180     // nor when the line through them leans more than this (a head on its side)
	eyesWide      = 0.28                   // the rectangle past the eyes, to the sides, in the face's widths
	eyesTall      = 0.16                   // up and down
	eyesKeep      = 6                      // it covers where these last frames had it: grows at once, shrinks later
	faceWide      = 0.12                   // the face's box is widened by so much of it: to the sides
	faceUp        = 0.35                   // up (the box begins at the brows)
	faceDown      = 0.15                   // down
	stillCell     = 8                      // the cells looked at for movement, pixels
	stillMove     = 0.03                   // a face moved by no more of its width a frame hardly moved
	stillMean     = 4                      // round it the cells' brightness changed by no more than this, on the mean
	stillCellMost = 14                     // anywhere, a cell changed by more than this did change
	stillFew      = 40                     // and no more than one of so many cells did
	stillMost     = 2                      // frames in a row not looked through
	mosaicCubes   = 7                      // the mosaic has about so many cubes along the rectangle's longer side
	mosaicStep    = 4                      // a cube's side is a multiple of so many pixels: the same from frame to frame
	eyesNear      = 0.6                    // a face moved by no more than this of its width is the same one
	eyesSure      = 2                      // found so many frames in a row: not a chance find
	eyesSteady    = 10                     // so many: a person, whose eyes are waited for when lost
	eyesWait      = time.Second            // that long, when another face is still there
	glitchStep    = 120 * time.Millisecond // a glitch stands so long
)

// What the picture hides, and with what (the settings).
const (
	CoverEyes  = "eyes"
	CoverFace  = "face"
	FillBlack  = "black"
	FillAccent = "accent" // our accent colour
	FillNoise  = "noise"  // the no-signal noise
	FillMosaic = "mosaic" // cubes, each the mean of what it covers, as on television
)

// Covers and Fills are the choices, in the menu's order.
var (
	Covers = []string{CoverEyes, CoverFace}
	Fills  = []string{FillBlack, FillAccent, FillNoise, FillMosaic}
)

// Cover is what ghost mode's picture hides.
func Cover() string {
	store.Lock()
	defer store.Unlock()
	return store.s.Cover
}

// SetCover chooses what it hides.
func SetCover(c string) {
	store.Lock()
	defer store.Unlock()
	if slices.Contains(Covers, c) && store.s.Cover != c {
		store.s.Cover = c
		saveLocked()
	}
}

// Fill is what it is hidden with.
func Fill() string {
	store.Lock()
	defer store.Unlock()
	return store.s.Fill
}

// SetFill chooses what it is hidden with.
func SetFill(f string) {
	store.Lock()
	defer store.Unlock()
	if slices.Contains(Fills, f) && store.s.Fill != f {
		store.s.Fill = f
		saveLocked()
	}
}

// Tilt reports whether the eyes' rectangle turns with them.
func Tilt() bool {
	store.Lock()
	defer store.Unlock()
	return store.s.Tilt
}

// SetTilt turns that on or off.
func SetTilt(on bool) {
	store.Lock()
	defer store.Unlock()
	if store.s.Tilt != on {
		store.s.Tilt = on
		saveLocked()
	}
}

// Eyes covers the eyes in one camera's frames.
type Eyes struct {
	find  func(ycc []byte, w, h int) []face.Face
	faces []*eyesFace
	// Accent is the colour of FillAccent, RGB; Noise makes FillNoise's, the
	// brightness of w×h pixels (nil: black).
	Accent [3]int
	Noise  func(w, h int) []byte
	// CoverAs and FillAs, when set, are tried in place of the settings'
	// (the settings' picture: the choice under the cursor).
	CoverAs, FillAs string
	last            []byte // the last frame covered
	w, h            int
	rng             *rand.Rand
	glitch          []byte // last, glitched
	at              time.Duration
	frozen          bool
	marks, marksNow []int  // the cells' brightness in the frame last looked through, and in this
	gap             int    // frames from one looked through to the next
	skipped         int    // frames since
	shown           bool   // that one was given on
	Searches        int    // how many frames were looked through (measuring)
	noise           []byte // a frame of it, kept for glitchStep
	noiseAt         time.Duration
}

type eyesFace struct {
	x, y, w float64 // the eyes' middle, the face's width
	seen    int     // frames in a row it was found in
	lost    bool
	lostAt  time.Duration
	steady  bool
	lately  []Box // the rectangles of the last frames
	rect    Box   // the one that covers them
	matched bool
	moved   float64 // between the last two looked through, in its widths a frame
	nowSure bool    // became sure in this frame
}

// coverNow and fillNow are what it hides and with what: tried, or the
// settings'.
func (e *Eyes) coverNow() string {
	if e.CoverAs != "" {
		return e.CoverAs
	}
	return Cover()
}

func (e *Eyes) fillNow() string {
	if e.FillAs != "" {
		return e.FillAs
	}
	return Fill()
}

// NewEyes is the cover for a camera's frames.
func NewEyes() *Eyes {
	return &Eyes{find: face.FindYCC, rng: rand.New(rand.NewSource(time.Now().UnixNano()))}
}

// Frame gives what may be shown of a camera's frame (YCbCr 4:4:4, 3 bytes a
// pixel, w×h) taken at now: a new buffer; true: the frame itself, its eyes
// covered, false: the last one so, glitched.
func (e *Eyes) Frame(ycc []byte, w, h int, now time.Duration) ([]byte, bool) {
	if w != e.w || h != e.h {
		e.faces, e.last, e.frozen, e.shown, e.w, e.h = nil, nil, false, false, w, h
	}
	if w <= 0 || h <= 0 || len(ycc) < 3*w*h {
		return nil, false
	}
	if e.still(ycc) || e.follow(e.find(ycc, w, h), now) {
		out := append([]byte(nil), ycc[:3*w*h]...)
		for _, f := range e.faces {
			e.cover(out, f.rect, now)
		}
		e.last, e.frozen, e.shown = out, false, true
		return append([]byte(nil), out...), true
	}
	e.shown = false
	if e.last == nil {
		out := make([]byte, 3*w*h)
		black(out, w, h, Box{X1: float64(w), Y1: float64(h)})
		return out, false
	}
	if !e.frozen || now-e.at >= glitchStep || now < e.at {
		e.frozen, e.at = true, now
		e.glitch = e.broken()
	}
	return append([]byte(nil), e.glitch...), false
}

// still reports that the faces need not be looked for in this frame: they are
// people known and found, who hardly moved the last time, little changed round
// them since then, and elsewhere too (someone else may come in), all not long
// ago. Else the frame is to be looked through: its cells are the new ones.
func (e *Eyes) still(ycc []byte) bool {
	cw, ch := (e.w+stillCell-1)/stillCell, (e.h+stillCell-1)/stillCell
	if len(e.marksNow) != cw*ch {
		e.marks, e.marksNow, e.shown = make([]int, cw*ch), make([]int, cw*ch), false
	}
	clear(e.marksNow)
	for y := 0; y < e.h; y += 2 { // a quarter of the pixels is enough for a mean
		row, to := ycc[3*y*e.w:3*(y+1)*e.w], e.marksNow[y/stillCell*cw:][:cw]
		for x := 0; x < e.w; x += 2 {
			to[x/stillCell] += int(row[3*x])
		}
	}
	const whole = stillCell * stillCell / 4 // a cell's pixels taken
	same := e.shown && e.skipped < stillMost
	for _, f := range e.faces {
		same = same && f.steady && !f.lost && f.moved <= stillMove
	}
	for k := 0; same && k < len(e.faces); k++ {
		f := e.faces[k]
		n, d := 0, 0
		for y := max(0, int(f.y-f.w)/stillCell); y <= min(ch-1, int(f.y+f.w)/stillCell); y++ {
			for x := max(0, int(f.x-f.w)/stillCell); x <= min(cw-1, int(f.x+f.w)/stillCell); x++ {
				n, d = n+1, d+absInt(e.marksNow[y*cw+x]-e.marks[y*cw+x])
			}
		}
		same = n > 0 && d <= n*whole*stillMean
	}
	if same {
		n := 0
		for i, v := range e.marksNow {
			if absInt(v-e.marks[i]) > whole*stillCellMost {
				n++
			}
		}
		same = n <= len(e.marks)/stillFew
	}
	if same {
		e.skipped++
		return true
	}
	e.marks, e.marksNow = e.marksNow, e.marks
	e.gap, e.skipped = e.skipped+1, 0
	e.Searches++
	return false
}

func absInt(v int) int { return max(v, -v) }

// Rects are the rectangles of the last frame given on.
func (e *Eyes) Rects() (v []Box) {
	for _, f := range e.faces {
		v = append(v, f.rect)
	}
	return v
}

// follow takes the faces found in the next frame; true: every face's eyes
// are known, the frame may go.
func (e *Eyes) follow(found []face.Face, now time.Duration) bool {
	for _, f := range e.faces {
		f.matched, f.nowSure = false, false
	}
	for _, q := range found {
		if q.Score < eyesLeast || q.W <= 0 {
			continue
		}
		x, y := (q.Eyes[0][0]+q.Eyes[1][0])/2, (q.Eyes[0][1]+q.Eyes[1][1])/2
		var f *eyesFace
		for _, k := range e.faces {
			if !k.matched && math.Hypot(k.x-x, k.y-y) <= eyesNear*math.Min(k.w, q.W) &&
				(f == nil || math.Hypot(k.x-x, k.y-y) < math.Hypot(f.x-x, f.y-y)) {
				f = k
			}
		}
		if f == nil {
			f = &eyesFace{}
			e.faces = append(e.faces, f)
		}
		if f.lost {
			f.lost, f.lately = false, nil
		}
		f.moved = math.Hypot(x-f.x, y-f.y) / q.W / float64(max(1, e.gap))
		f.x, f.y, f.w, f.matched = x, y, q.W, true
		f.seen++
		f.nowSure = f.seen == eyesSure && !f.steady
		f.steady = f.steady || f.seen >= eyesSteady
		var r Box
		if Tilt() && e.coverNow() != CoverFace {
			r.A = math.Atan2(q.Eyes[1][1]-q.Eyes[0][1], q.Eyes[1][0]-q.Eyes[0][0])
		}
		r = boxRound(r.A, q.Eyes[:])
		r.X0, r.Y0, r.X1, r.Y1 = r.X0-eyesWide*q.W, r.Y0-eyesTall*q.W, r.X1+eyesWide*q.W, r.Y1+eyesTall*q.W
		if e.coverNow() == CoverFace || !eyesTrusted(q) {
			r = join(r, Box{X0: q.X - faceWide*q.W, Y0: q.Y - faceUp*q.H, X1: q.X + (1+faceWide)*q.W, Y1: q.Y + (1+faceDown)*q.H})
		}
		f.lately = append(f.lately, r)
		if len(f.lately) > eyesKeep {
			f.lately = f.lately[1:]
		}
		f.rect = r
		for _, l := range f.lately {
			f.rect = join(f.rect, l)
		}
	}
	// The ones not found: a person is waited for, a chance find forgotten; a
	// face become sure elsewhere takes the place of one lost (it moved fast).
	live, came := 0, 0
	for _, f := range e.faces {
		if f.matched && f.seen >= eyesSure {
			live++
		}
		if f.nowSure {
			came++
		}
	}
	keep := e.faces[:0]
	waiting := false
	for _, f := range e.faces {
		if !f.matched {
			if !f.lost {
				f.lost, f.lostAt, f.seen = true, now, 0
			}
			if !f.steady {
				continue
			}
			if came > 0 {
				came--
				continue
			}
			if live > 0 && now-f.lostAt >= eyesWait {
				continue
			}
			waiting = true
		}
		keep = append(keep, f)
	}
	e.faces = keep
	return live > 0 && !waiting
}

// eyesTrusted reports whether a face's eyes' points may be taken alone: a
// face turned (the camera on its side) is found with a lower score, its
// eyes' points off the eyes, while its box still holds them.
func eyesTrusted(q face.Face) bool {
	d := math.Hypot(q.Eyes[1][0]-q.Eyes[0][0], q.Eyes[1][1]-q.Eyes[0][1])
	mx, my := (q.Eyes[0][0]+q.Eyes[1][0])/2, (q.Eyes[0][1]+q.Eyes[1][1])/2
	roll := math.Abs(math.Atan2(q.Eyes[1][1]-q.Eyes[0][1], q.Eyes[1][0]-q.Eyes[0][0]))
	return q.Score >= eyesTrust && d >= eyesApart*q.W && d <= eyesApartMost*q.W && roll <= eyesRollMost &&
		mx >= q.X && mx <= q.X+q.W && my >= q.Y && my <= q.Y+q.H
}

// A Box is a rectangle in axes turned by A (radians, about the frame's
// corner; 0: level).
type Box struct{ X0, Y0, X1, Y1, A float64 }

// boxRound is the box turned by a round points.
func boxRound(a float64, pts [][2]float64) Box {
	b := Box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1), a}
	c, s := math.Cos(a), math.Sin(a)
	for _, p := range pts {
		u, v := c*p[0]+s*p[1], c*p[1]-s*p[0]
		b.X0, b.Y0, b.X1, b.Y1 = math.Min(b.X0, u), math.Min(b.Y0, v), math.Max(b.X1, u), math.Max(b.Y1, v)
	}
	return b
}

// corners are the box's, in the frame.
func (b Box) corners() [][2]float64 {
	c, s := math.Cos(b.A), math.Sin(b.A)
	at := func(u, v float64) [2]float64 { return [2]float64{c*u - s*v, s*u + c*v} }
	return [][2]float64{at(b.X0, b.Y0), at(b.X1, b.Y0), at(b.X1, b.Y1), at(b.X0, b.Y1)}
}

// pixels are the box's level bounds in a frame of w×h, and the test of a
// pixel in them: whether any of it is in the box.
func (b Box) pixels(w, h int) (x0, y0, x1, y1 int, in func(x, y int) bool) {
	l := b
	if b.A != 0 {
		l = boxRound(0, b.corners())
	}
	x0, y0 = max(0, int(math.Floor(l.X0))), max(0, int(math.Floor(l.Y0)))
	x1, y1 = min(w, int(math.Ceil(l.X1))), min(h, int(math.Ceil(l.Y1)))
	if b.A == 0 {
		return x0, y0, x1, y1, func(int, int) bool { return true }
	}
	c, s := math.Cos(b.A), math.Sin(b.A)
	m := 0.5 * (math.Abs(c) + math.Abs(s)) // half a pixel, turned
	return x0, y0, x1, y1, func(x, y int) bool {
		px, py := float64(x)+0.5, float64(y)+0.5
		u, v := c*px+s*py, c*py-s*px
		return u > b.X0-m && u < b.X1+m && v > b.Y0-m && v < b.Y1+m
	}
}

// join is the box turned as a round both.
func join(a, b Box) Box {
	if b.A != a.A {
		b = boxRound(a.A, b.corners())
	}
	return Box{math.Min(a.X0, b.X0), math.Min(a.Y0, b.Y0), math.Max(a.X1, b.X1), math.Max(a.Y1, b.Y1), a.A}
}

// cover fills a rectangle of a frame as the settings have it.
func (e *Eyes) cover(ycc []byte, r Box, now time.Duration) {
	switch e.fillNow() {
	case FillAccent:
		y, cb, cr := color.RGBToYCbCr(uint8(e.Accent[0]), uint8(e.Accent[1]), uint8(e.Accent[2]))
		paint(ycc, e.w, e.h, r, func(int, int) [3]byte { return [3]byte{y, cb, cr} })
	case FillNoise:
		if e.Noise == nil {
			black(ycc, e.w, e.h, r)
			return
		}
		if e.noise == nil || now-e.noiseAt >= glitchStep || now < e.noiseAt {
			e.noise, e.noiseAt = e.Noise(e.w, e.h), now
		}
		if len(e.noise) < e.w*e.h {
			black(ycc, e.w, e.h, r)
			return
		}
		paint(ycc, e.w, e.h, r, func(x, y int) [3]byte { return [3]byte{e.noise[y*e.w+x], 128, 128} })
	case FillMosaic:
		mosaic(ycc, e.w, e.h, r)
	default:
		black(ycc, e.w, e.h, r)
	}
}

// mosaic fills a rectangle with cubes, each the mean of what it covers:
// nothing finer is left. The cubes stand on the frame's own grid, so they do
// not tremble as the rectangle follows the face; a rectangle turned (the
// eyes' tilt) has them on its own grid, turned with it.
func mosaic(ycc []byte, w, h int, r Box) {
	x0, y0, x1, y1, in := r.pixels(w, h)
	if x1 <= x0 || y1 <= y0 {
		return
	}
	if r.A != 0 {
		mosaicTurned(ycc, w, r, x0, y0, x1, y1, in)
		return
	}
	cube := max(1, int(math.Round(float64(max(x1-x0, y1-y0))/mosaicCubes/mosaicStep))) * mosaicStep
	for ty := y0 / cube * cube; ty < y1; ty += cube {
		for tx := x0 / cube * cube; tx < x1; tx += cube {
			ax, ay, bx, by := max(tx, x0), max(ty, y0), min(tx+cube, x1), min(ty+cube, y1)
			var sum [3]int
			n := 0
			for y := ay; y < by; y++ {
				for x := ax; x < bx; x++ {
					if !in(x, y) {
						continue
					}
					n++
					q := ycc[3*(y*w+x):]
					sum[0], sum[1], sum[2] = sum[0]+int(q[0]), sum[1]+int(q[1]), sum[2]+int(q[2])
				}
			}
			if n == 0 {
				continue
			}
			c := [3]byte{byte(sum[0] / n), byte(sum[1] / n), byte(sum[2] / n)}
			for y := ay; y < by; y++ {
				for x := ax; x < bx; x++ {
					if in(x, y) {
						copy(ycc[3*(y*w+x):], c[:])
					}
				}
			}
		}
	}
}

// mosaicTurned is mosaic in a turned rectangle: its cubes on a grid in the
// rectangle's axes (from the frame's corner, as the level one), each the
// mean of the pixels whose middles are in it.
func mosaicTurned(ycc []byte, w int, r Box, x0, y0, x1, y1 int, in func(x, y int) bool) {
	cube := float64(max(1, int(math.Round(math.Max(r.X1-r.X0, r.Y1-r.Y0)/mosaicCubes/mosaicStep))) * mosaicStep)
	u0, v0 := math.Floor(r.X0/cube), math.Floor(r.Y0/cube)
	nu, nv := int(math.Floor(r.X1/cube)-u0)+1, int(math.Floor(r.Y1/cube)-v0)+1
	c, s := math.Cos(r.A), math.Sin(r.A)
	cell := func(x, y int) int {
		px, py := float64(x)+0.5, float64(y)+0.5
		i := min(nu-1, max(0, int(math.Floor((c*px+s*py)/cube)-u0)))
		j := min(nv-1, max(0, int(math.Floor((c*py-s*px)/cube)-v0)))
		return j*nu + i
	}
	sum := make([][4]int, nu*nv)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if in(x, y) {
				k, q := cell(x, y), ycc[3*(y*w+x):]
				sum[k][0] += int(q[0])
				sum[k][1] += int(q[1])
				sum[k][2] += int(q[2])
				sum[k][3]++
			}
		}
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if in(x, y) {
				m := sum[cell(x, y)]
				q := ycc[3*(y*w+x):]
				q[0], q[1], q[2] = byte(m[0]/m[3]), byte(m[1]/m[3]), byte(m[2]/m[3])
			}
		}
	}
}

// black fills a rectangle of a YCbCr frame.
func black(ycc []byte, w, h int, r Box) {
	paint(ycc, w, h, r, func(int, int) [3]byte { return [3]byte{0, 128, 128} })
}

// paint fills a rectangle, its pixels rounded outwards.
func paint(ycc []byte, w, h int, r Box, c func(x, y int) [3]byte) {
	x0, y0, x1, y1, in := r.pixels(w, h)
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if in(x, y) {
				p := c(x, y)
				copy(ycc[3*(y*w+x):], p[:])
			}
		}
	}
}

// broken is the last covered frame with a glitch: the colours slipped aside,
// strips of it moved, a block or two in a wrong place. All of it is from that
// frame, whose eyes are black.
func (e *Eyes) broken() []byte {
	w, h, rng := e.w, e.h, e.rng
	out := append([]byte(nil), e.last...)
	if rng.Intn(3) > 0 { // the colours
		d := 3 + rng.Intn(max(1, w/40))
		for y := range h {
			for x := range w {
				out[3*(y*w+x)+1] = e.last[3*(y*w+min(w-1, x+d))+1]
				out[3*(y*w+x)+2] = e.last[3*(y*w+max(0, x-d))+2]
			}
		}
	}
	for range 3 + rng.Intn(4) { // the strips, round the edge
		n := min(h, 3+rng.Intn(max(1, h/12)))
		y0 := rng.Intn(h - n + 1)
		d := rng.Intn(max(1, w/4)) - w/8
		for y := y0; y < y0+n; y++ {
			row := append([]byte(nil), out[3*y*w:3*(y+1)*w]...)
			for x := range w {
				copy(out[3*(y*w+x):3*(y*w+x)+3], row[3*((x+d+w)%w):])
			}
		}
	}
	for range rng.Intn(3) { // the blocks
		bw, bh := min(w, w/12+rng.Intn(max(1, w/6))), min(h, h/30+rng.Intn(max(1, h/15)))
		sx, sy, dx, dy := rng.Intn(w-bw+1), rng.Intn(h-bh+1), rng.Intn(w-bw+1), rng.Intn(h-bh+1)
		for y := range bh {
			copy(out[3*((dy+y)*w+dx):3*((dy+y)*w+dx+bw)], e.last[3*((sy+y)*w+sx):])
		}
	}
	return out
}
