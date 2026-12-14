//go:build darwin || windows || ((linux || freebsd || netbsd) && cgo)

package gui

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/hud"
)

// Glints run along the frames' outlines: each is born at a random place
// and time, runs one way or the other at a speed of its own, some
// flickering, and fades from its birth to nothing.
const (
	glintEvery    = 900 * time.Millisecond // on average, between two on a frame
	glintMax      = 4                      // at most at once on a frame
	glintSpeedMin = 6.0                    // in cell widths a second
	glintSpeedMax = 22.0
	glintLifeMin  = 400 * time.Millisecond
	glintLifeMax  = 1600 * time.Millisecond
	glintFadeIn   = 60 * time.Millisecond
)

type glint struct {
	at, dir, speed float64 // where it was born (0..1 round), which way, how fast
	born           time.Time
	life           time.Duration
	flicker        float64 // flickers this many times a second (0: steady)
}

// phase uses only the effect's clock and geometry. The grid and the
// menu remain unchanged while a glint travels around the frame.
func (gl glint) phase(now time.Time, u, length float64) (float64, float64) {
	if length <= 0 || gl.life <= 0 || now.Before(gl.born) {
		return 0, 0
	}
	age := now.Sub(gl.born)
	a := 1 - float64(age)/float64(gl.life) // fading from birth
	if age < glintFadeIn {
		a *= float64(age) / float64(glintFadeIn)
	}
	if gl.flicker > 0 && math.Sin(2*math.Pi*gl.flicker*age.Seconds()) < 0 {
		a *= 0.15
	}
	if a <= 0.01 {
		return 0, 0
	}
	at := math.Mod(gl.at+gl.dir*gl.speed*u*age.Seconds()/length, 1)
	if at < 0 {
		at++
	}

	return at, a
}

// drawGlints draws the glints of each frame over the window: each what it
// changes there, made once for its colours and each step of its fading
// (glintPictures), turned along the outline. They are all that moves in a menu, 30 times a second:
// two draws each, into the window itself, no layer and nothing blurred again.
func (g *game) drawGlints(dst *ebiten.Image, panes []cells.Pane) {
	g.drawGlintsAt(dst, panes, time.Now())
}

func (g *game) drawGlintsAt(dst *ebiten.Image, panes []cells.Pane, now time.Time) {
	r := &g.r
	if r.glints == nil {
		r.glints = map[int]*glintSet{}
	}
	u := float64(g.cw)
	for _, p := range panes {
		ol := g.paneFrame(p).Outer
		length := outlineLength(ol)
		if length == 0 {
			continue
		}
		set := r.glints[paneIndex(p)]
		if set == nil {
			set = &glintSet{next: now.Add(randDuration(0, glintEvery))}
			r.glints[paneIndex(p)] = set
		}
		set.spawn(now)
		if len(set.live) == 0 {
			continue
		}
		frame := g.frameColour(p)
		steps := g.glintImages(g.brickColour(frame), frame)
		if steps == nil {
			continue // being made
		}
		for _, gl := range set.live {
			at, a := gl.phase(now, u, length)
			if a == 0 {
				continue
			}
			x, y, dx, dy, ok := alongOutline(ol, at)
			if !ok {
				continue
			}
			// The nearest step not below a, taken down to it: it is hardly any way.
			step := min(glintSteps, int(math.Ceil(a*glintSteps)))
			for i, img := range steps[step-1] {
				op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear, Blend: glintBlends[i]}
				op.GeoM.Translate(-float64(img.Bounds().Dx())/2, -float64(img.Bounds().Dy())/2)
				op.GeoM.Rotate(math.Atan2(dy, dx))
				op.GeoM.Translate(x, y-float64(g.shift))
				op.ColorScale.ScaleAlpha(float32(a * glintSteps / float64(step)))
				dst.DrawImage(img, op)
			}
		}
	}
}

// glintBlends lay a glint's two pictures on the window: the light it takes
// away, then the light it adds (the window's alpha stays).
var glintBlends = [2]ebiten.Blend{
	{
		BlendFactorSourceRGB: ebiten.BlendFactorOne, BlendFactorSourceAlpha: ebiten.BlendFactorZero,
		BlendFactorDestinationRGB: ebiten.BlendFactorOne, BlendFactorDestinationAlpha: ebiten.BlendFactorOne,
		BlendOperationRGB: ebiten.BlendOperationReverseSubtract, BlendOperationAlpha: ebiten.BlendOperationAdd,
	},
	{
		BlendFactorSourceRGB: ebiten.BlendFactorOne, BlendFactorSourceAlpha: ebiten.BlendFactorZero,
		BlendFactorDestinationRGB: ebiten.BlendFactorOne, BlendFactorDestinationAlpha: ebiten.BlendFactorOne,
		BlendOperationRGB: ebiten.BlendOperationAdd, BlendOperationAlpha: ebiten.BlendOperationAdd,
	},
}

// glintKey is what a glint's pictures are made for: its colour, its frame's.
type glintKey struct {
	colour, frame color.RGBA
	cw            int
}

// glintSteps is how many steps of its fading a glint's pictures are made
// for: it does not fade evenly. Its middle, as bright as can be with the
// glow on it, stays so long after its halo is faint.
const glintSteps = 32

// glintImages are a glint's pictures by the steps of its fading (the first
// the faintest), on the GPU; nil while they are being made, aside (a fifth
// of a second).
func (g *game) glintImages(c, frame color.RGBA) [][2]*ebiten.Image {
	r := &g.r
	key := glintKey{c, frame, g.cw}
	if ims, ok := r.glintImgs[key]; ok {
		return ims
	}
	if r.glintImgs == nil || len(r.glintImgs) > 16 { // the colours go with the people called
		r.freeGlints()
		r.glintImgs = map[glintKey][][2]*ebiten.Image{}
	}
	made := r.glintsMade[key]
	if made == nil {
		made = make(chan [][2]*image.RGBA, 1)
		if r.glintsMade == nil {
			r.glintsMade = map[glintKey]chan [][2]*image.RGBA{}
		}
		r.glintsMade[key] = made
		go func() { made <- glintPictures(c, frame, float64(key.cw)) }()
		return nil
	}
	select {
	case pics := <-made:
		delete(r.glintsMade, key)
		ims := make([][2]*ebiten.Image, len(pics))
		for k, two := range pics {
			for i, pic := range two {
				ims[k][i] = ebiten.NewImage(pic.Bounds().Dx(), pic.Bounds().Dy())
				ims[k][i].WritePixels(pic.Pix)
			}
		}
		r.glintImgs[key] = ims
		return ims
	default:
		return nil
	}
}

func (r *renderer) freeGlints() {
	for _, ims := range r.glintImgs {
		for _, two := range ims {
			two[0].Deallocate()
			two[1].Deallocate()
		}
	}
	r.glintImgs = nil
}

// glintPictures are what a glint of colour c changes on a frame's outline
// (its colour frame, u a cell's width), both lying along x, at each step of
// its fading: the light it takes away and the light it adds. The glint
// covers the outline and its glow, it is not light over them: added alone, a
// glint of one colour on a frame of another is grey.
func glintPictures(c, frame color.RGBA, u float64) [][2]*image.RGBA {
	without, w := glintScene(c, frame, u, 0)
	h := len(without) / w
	out := make([][2]*image.RGBA, glintSteps)
	for k := range out {
		with, _ := glintScene(c, frame, u, float64(k+1)/glintSteps)
		less, more := image.NewRGBA(image.Rect(0, 0, w, h)), image.NewRGBA(image.Rect(0, 0, w, h))
		for i := range with {
			for j := range 3 {
				d := with[i][j] - without[i][j]
				less.Pix[4*i+j] = uint8(math.Round(255 * max(0, -d)))
				more.Pix[4*i+j] = uint8(math.Round(255 * max(0, d)))
			}
			less.Pix[4*i+3], more.Pix[4*i+3] = 255, 255
		}
		out[k] = [2]*image.RGBA{less, more}
	}
	return out
}

// glintPx is a pixel of a glint's scene: premultiplied, 0..1.
type glintPx [4]float64

// glintScene draws a glint at strength a in the middle of a straight piece
// of a frame's outline, w pixels wide, with the window's glow: short, a
// little thicker than the outline, whiter towards its middle, with a round
// halo fading outwards.
func glintScene(c, frame color.RGBA, u, a float64) (scene []glintPx, w int) {
	const sigma = 3.0 / glowScale // the glow's blur (glowSource), in the window's pixels
	hx, hy := int(math.Ceil(1.6*u+3*sigma)), int(math.Ceil(0.7*u+3*sigma))
	w = 2 * hx
	n := w * 2 * hy
	// fill lays c at a over the pixels as far as in covers them (4 x 4 a pixel).
	fill := func(to []glintPx, c color.RGBA, a float64, in func(x, y float64) bool) {
		for i := range to {
			k := 0
			for q := range 16 {
				if in(float64(i%w-hx)+(float64(q%4)+0.5)/4, float64(i/w-hy)+(float64(q/4)+0.5)/4) {
					k++
				}
			}
			if k == 0 {
				continue
			}
			cover := a * float64(k) / 16
			for j, v := range [4]float64{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255, 1} {
				to[i][j] = v*cover + to[i][j]*(1-cover)
			}
		}
	}
	lit, glow := make([]glintPx, n), make([]glintPx, n)
	_, outer, _ := hud.Widths(u)
	fill(lit, frame, 1, func(_, y float64) bool { return math.Abs(y) <= outer/2 })
	fill(glow, frame, 1, func(_, y float64) bool { return math.Abs(y) <= outer })
	for _, e := range []struct {
		rx, ry, a float64
		c         color.RGBA
	}{{1.6, 0.7, 0.27, c}, {1.1, 0.4, 0.47, c}, {0.75, 0.2, 1, whiter(c, 0.6)}} {
		fill(glow, e.c, a*e.a, func(x, y float64) bool { return math.Hypot(x/(e.rx*u), y/(e.ry*u)) <= 1 })
	}
	for _, q := range []struct {
		kl, kt float64
		c      color.RGBA
	}{{1, 1, c}, {0.75, 0.7, whiter(c, 0.5)}, {0.45, 0.45, whiter(c, 0.85)}} {
		half, thick := u*0.7*q.kl, max(1.2, u*0.11)*q.kt
		fill(lit, q.c, a, func(x, y float64) bool { return math.Abs(x) <= half && math.Abs(y) <= thick })
	}
	pass := func(from []glintPx, dx, dy int) []glintPx {
		to := make([]glintPx, n)
		for i := range to {
			x, y, total := i%w, i/w, 0.0
			for d := -int(3 * sigma); d <= int(3*sigma); d++ {
				k := math.Exp(-float64(d*d) / (2 * sigma * sigma))
				total += k
				fx, fy := min(max(0, x+d*dx), w-1), y+d*dy // the outline goes on past the ends
				if fy >= 0 && fy < 2*hy {
					for j, v := range from[fy*w+fx] {
						to[i][j] += v * k
					}
				}
			}
			for j := range to[i] {
				to[i][j] /= total
			}
		}
		return to
	}
	glow = pass(pass(glow, 1, 0), 0, 1)
	for i := range lit {
		for j := range lit[i] {
			lit[i][j] = min(1, lit[i][j]+glowStrength*glow[i][j])
		}
	}
	return lit, w
}

// glintSet is a frame's glints and when the next is born.
type glintSet struct {
	live []glint
	next time.Time
}

// spawn drops the glints that have faded and gives birth to new ones when
// their time comes.
func (s *glintSet) spawn(now time.Time) {
	kept := s.live[:0]
	for _, gl := range s.live {
		if now.Sub(gl.born) < gl.life {
			kept = append(kept, gl)
		}
	}
	s.live = kept
	for !now.Before(s.next) {
		if len(s.live) < glintMax {
			gl := glint{
				at:    rand.Float64(),
				dir:   1,
				speed: glintSpeedMin + rand.Float64()*(glintSpeedMax-glintSpeedMin),
				born:  s.next,
				life:  randDuration(glintLifeMin, glintLifeMax),
			}
			if rand.IntN(2) == 0 {
				gl.dir = -1
			}
			if rand.IntN(3) == 0 {
				gl.flicker = 8 + rand.Float64()*10
			}
			s.live = append(s.live, gl)
		}
		s.next = s.next.Add(randDuration(glintEvery/4, glintEvery*7/4))
		if now.Sub(s.next) > glintEvery { // after a pause (no frames drawn)
			s.next = now
		}
	}
}

func randDuration(lo, hi time.Duration) time.Duration {
	return lo + time.Duration(rand.Int64N(int64(hi-lo)+1))
}

// paneIndex tells the panes apart: ours, the peer's, the chat's, the
// home screen's columns.
func paneIndex(p cells.Pane) int {
	switch {
	case p.Menu: // the home screen's columns, by where they are
		return 3 + p.Col
	case p.Chat:
		return 2
	case p.Remote:
		return 1
	}
	return 0
}

// outlineLength is the length round a closed outline.
func outlineLength(ol []hud.Pt) float64 {
	total := 0.0
	for i := range ol {
		total += math.Hypot(ol[(i+1)%len(ol)][0]-ol[i][0], ol[(i+1)%len(ol)][1]-ol[i][1])
	}
	return total
}

// alongOutline finds the point at of the way round a closed outline and the
// direction of the outline there.
func alongOutline(ol []hud.Pt, at float64) (x, y, dx, dy float64, ok bool) {
	d := at * outlineLength(ol)
	for i := range ol {
		a, b := ol[i], ol[(i+1)%len(ol)]
		n := math.Hypot(b[0]-a[0], b[1]-a[1])
		if d > n {
			d -= n
			continue
		}
		if n == 0 {
			return 0, 0, 0, 0, false
		}
		dx, dy = (b[0]-a[0])/n, (b[1]-a[1])/n
		return a[0] + dx*d, a[1] + dy*d, dx, dy, true
	}
	return 0, 0, 0, 0, false
}
