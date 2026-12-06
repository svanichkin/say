package classic

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"time"

	"golang.org/x/image/vector"

	"github.com/svanichkin/say/hud"
)

// Glints run along a frame's outline, as the window's: each born at a
// random place and time, running one way or the other at a speed of its
// own, some flickering, fading from its birth to nothing; a little thicker
// than the outline, whiter towards the middle, a halo round it.
const (
	glintEvery    = 900 * time.Millisecond // on average, between two
	glintMax      = 4                      // at most at once
	glintSpeedMin = 6.0                    // in cell widths a second
	glintSpeedMax = 22.0
	glintLifeMin  = 400 * time.Millisecond
	glintLifeMax  = 1600 * time.Millisecond
	glintFadeIn   = 60 * time.Millisecond
	// GlintEvery is how often a frame with glints is drawn again.
	GlintEvery = 33 * time.Millisecond
)

type glint struct {
	at, dir, speed float64
	born           time.Time
	life           time.Duration
	flicker        float64
}

// Glints are a frame's glints and when the next is born.
type Glints struct {
	live []glint
	next time.Time
}

func (s *Glints) spawn(now time.Time) {
	if s.next.IsZero() {
		s.next = now.Add(randDuration(0, glintEvery))
	}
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
				at: rand.Float64(), dir: 1,
				speed: glintSpeedMin + rand.Float64()*(glintSpeedMax-glintSpeedMin),
				born:  s.next, life: randDuration(glintLifeMin, glintLifeMax),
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
		if now.Sub(s.next) > glintEvery { // after a pause
			s.next = now
		}
	}
}

func randDuration(lo, hi time.Duration) time.Duration {
	return lo + time.Duration(rand.Int64N(int64(hi-lo)+1))
}

// Draw is pic's image with the glints as they are at now (a copy).
func (s *Glints) Draw(pic MenuPicture, now time.Time) *image.RGBA {
	img := image.NewRGBA(pic.Image.Bounds())
	copy(img.Pix, pic.Image.Pix)
	for _, g := range s.lights(pic, now) {
		g.paint(img, pic)
	}
	return img
}

// Patch is a piece of the picture with a glint on it: laid over the
// picture as it was drawn (each glint's apart: a phone moves pieces, not
// the whole picture, at every frame).
type Patch struct {
	Rect image.Rectangle
	Pix  *image.RGBA // Rect's pixels
}

// Patches are the glints at now as pieces of pic.
func (s *Glints) Patches(pic MenuPicture, now time.Time) []Patch {
	var out []Patch
	b := pic.Image.Bounds()
	for _, g := range s.lights(pic, now) {
		reach := 1.6*g.u + float64(2*(3*hud.GlowRadius+2))
		r := image.Rect(int(g.x-reach), int(g.y-reach), int(g.x+reach)+1, int(g.y+reach)+1).Intersect(b)
		if r.Empty() {
			continue
		}
		piece := image.NewRGBA(r)
		for y := r.Min.Y; y < r.Max.Y; y++ {
			copy(piece.Pix[piece.PixOffset(r.Min.X, y):piece.PixOffset(r.Max.X-1, y)+4], pic.Image.Pix[pic.Image.PixOffset(r.Min.X, y):pic.Image.PixOffset(r.Max.X-1, y)+4])
		}
		g.paint(piece, pic)
		out = append(out, Patch{Rect: r, Pix: piece})
	}
	return out
}

// lit is a glint where it is now: on the outline at x, y going dx, dy,
// alpha a.
type lit struct {
	x, y, dx, dy, a, u float64
	bc                 color.RGBA
}

func (s *Glints) lights(pic MenuPicture, now time.Time) []lit {
	ol, u := pic.Outline, pic.Cell
	length := outlineLength(ol)
	if length == 0 {
		return nil
	}
	s.spawn(now)
	bc := rgba(pic.Glint)
	var out []lit
	for _, gl := range s.live {
		age := now.Sub(gl.born)
		a := 1 - float64(age)/float64(gl.life)
		if age < glintFadeIn {
			a *= float64(age) / float64(glintFadeIn)
		}
		if gl.flicker > 0 && math.Sin(2*math.Pi*gl.flicker*age.Seconds()) < 0 {
			a *= 0.15
		}
		if a <= 0.01 {
			continue
		}
		at := math.Mod(gl.at+gl.dir*gl.speed*u*age.Seconds()/length, 1)
		if at < 0 {
			at++
		}
		x, y, dx, dy, ok := alongOutline(ol, at)
		if ok {
			out = append(out, lit{x, y, dx, dy, a, u, bc})
		}
	}
	return out
}

// paint draws the glint on img (the whole picture or a piece of it).
func (g lit) paint(img *image.RGBA, pic MenuPicture) {
	x, y, dx, dy, a, u, bc := g.x, g.y, g.dx, g.dy, g.a, g.u, g.bc
	lw := pic.Image.Bounds().Dx()
	// The halo: as the window's, three ellipses one over another on a
	// glow layer of half the size, blurred as the frames' glow, added as
	// light.
	var h haloLayer
	h.begin(img.Bounds(), x, y, 1.6*u)
	h.ellipse(x, y, dx, dy, 1.6*u, 0.7*u, bc, 0.27*a)
	h.ellipse(x, y, dx, dy, 1.1*u, 0.4*u, bc, 0.47*a)
	h.ellipse(x, y, dx, dy, 0.75*u, 0.2*u, whiter(bc, 0.6), a)
	h.add(img)
	brick(img, pic.Light, lw, x, y, dx, dy, u, 1, 1, bc, a)
	brick(img, pic.Light, lw, x, y, dx, dy, u, 0.75, 0.7, whiter(bc, 0.5), a)
	brick(img, pic.Light, lw, x, y, dx, dy, u, 0.45, 0.45, whiter(bc, 0.85), a)
}

func whiter(c color.RGBA, k float64) color.RGBA {
	mix := func(v uint8) uint8 { return uint8(float64(v) + (255-float64(v))*k) }
	return color.RGBA{mix(c.R), mix(c.G), mix(c.B), 255}
}

// brick lays a glint's body at x, y along dx, dy (kl, kt: its length and
// thickness scaled) over img at alpha a, the glow there added over it (as
// the window adds its glow after the glints).
func brick(img *image.RGBA, light []byte, lw int, x, y, dx, dy, u, kl, kt float64, c color.RGBA, a float64) {
	half, thick := u*0.7*kl, max(1.2, u*0.11)*kt
	poly := []hud.Pt{
		{x - dx*half - dy*thick, y - dy*half + dx*thick},
		{x + dx*half - dy*thick, y + dy*half + dx*thick},
		{x + dx*half + dy*thick, y + dy*half - dx*thick},
		{x - dx*half + dy*thick, y - dy*half - dx*thick},
	}
	box := image.Rect(int(x-half-thick)-2, int(y-half-thick)-2, int(x+half+thick)+3, int(y+half+thick)+3).Intersect(img.Bounds())
	if box.Empty() {
		return
	}
	var z vector.Rasterizer
	z.Reset(box.Dx(), box.Dy())
	ox, oy := float64(box.Min.X), float64(box.Min.Y)
	z.MoveTo(float32(poly[0][0]-ox), float32(poly[0][1]-oy))
	for _, p := range poly[1:] {
		z.LineTo(float32(p[0]-ox), float32(p[1]-oy))
	}
	z.ClosePath()
	mask := image.NewAlpha(image.Rect(0, 0, box.Dx(), box.Dy()))
	z.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	for j := 0; j < box.Dy(); j++ {
		for i := 0; i < box.Dx(); i++ {
			k := float64(mask.Pix[j*mask.Stride+i]) * a
			if k < 1 {
				continue
			}
			px, py := box.Min.X+i, box.Min.Y+j
			blend(img, px, py, c, uint8(min(255, k)))
			if light == nil {
				continue
			}
			o, lo := img.PixOffset(px, py), (py*lw+px)*3
			for ch := range 3 {
				img.Pix[o+ch] = byte(min(255, int(img.Pix[o+ch])+int(float64(light[lo+ch])*k/255+0.5)))
				img.Pix[o+3] = max(img.Pix[o+3], img.Pix[o+ch])
			}
		}
	}
}

// haloLayer is a patch of a glow layer (half the picture's size, as the
// window's), premultiplied, round one glint.
type haloLayer struct {
	x0, y0, w, h int // in glow pixels
	ch           [4][]float32
}

const haloScale = 0.5

func (g *haloLayer) begin(b image.Rectangle, x, y, r float64) {
	reach := r*haloScale + float64(3*hud.GlowRadius+2)
	g.x0, g.y0 = int(math.Floor(x*haloScale-reach)), int(math.Floor(y*haloScale-reach))
	g.w, g.h = int(2*reach)+2, int(2*reach)+2
	for c := range g.ch {
		g.ch[c] = make([]float32, g.w*g.h)
	}
}

// ellipse lays a 20-sided ellipse rx along dx, dy and ry across, in c at
// alpha a, over the layer (source over, antialiased).
func (g *haloLayer) ellipse(x, y, dx, dy, rx, ry float64, c color.RGBA, a float64) {
	var z vector.Rasterizer
	z.Reset(g.w, g.h)
	const n = 20
	for i := 0; i < n; i++ {
		t := 2 * math.Pi * float64(i) / n
		cs, sn := math.Cos(t)*rx, math.Sin(t)*ry
		px := (x+dx*cs-dy*sn)*haloScale - float64(g.x0)
		py := (y+dy*cs+dx*sn)*haloScale - float64(g.y0)
		if i == 0 {
			z.MoveTo(float32(px), float32(py))
		} else {
			z.LineTo(float32(px), float32(py))
		}
	}
	z.ClosePath()
	mask := image.NewAlpha(image.Rect(0, 0, g.w, g.h))
	z.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	src := [4]float32{float32(c.R) / 255, float32(c.G) / 255, float32(c.B) / 255, 1}
	for i, m := range mask.Pix {
		if m == 0 {
			continue
		}
		k := float32(m) / 255 * float32(a)
		for ch := range 4 {
			g.ch[ch][i] = src[ch]*k + g.ch[ch][i]*(1-k)
		}
	}
}

// add blurs the layer and adds it to img as the window adds its glow
// (bilinear, hud.WindowGlow strong); over the transparent it is light of
// its own.
func (g *haloLayer) add(img *image.RGBA) {
	for c := range 3 {
		hud.BlurGlow(g.ch[c], g.w, g.h)
	}
	b := img.Bounds()
	x0, y0 := max(b.Min.X, int(float64(g.x0)/haloScale)), max(b.Min.Y, int(float64(g.y0)/haloScale))
	x1, y1 := min(b.Max.X, int(float64(g.x0+g.w)/haloScale)), min(b.Max.Y, int(float64(g.y0+g.h)/haloScale))
	for py := y0; py < y1; py++ {
		fy := (float64(py)+0.5)*haloScale - 0.5 - float64(g.y0)
		gy := int(math.Floor(fy))
		ty := float32(fy - float64(gy))
		r0, r1 := min(max(gy, 0), g.h-1)*g.w, min(max(gy+1, 0), g.h-1)*g.w
		for px := x0; px < x1; px++ {
			fx := (float64(px)+0.5)*haloScale - 0.5 - float64(g.x0)
			gx := int(math.Floor(fx))
			tx := float32(fx - float64(gx))
			c0, c1 := min(max(gx, 0), g.w-1), min(max(gx+1, 0), g.w-1)
			o := img.PixOffset(px, py)
			p := img.Pix[o : o+4]
			peak := p[3]
			for c := range 3 {
				v := g.ch[c]
				l := (v[r0+c0]*(1-tx)+v[r0+c1]*tx)*(1-ty) + (v[r1+c0]*(1-tx)+v[r1+c1]*tx)*ty
				nv := min(255, int(p[c])+int(l*hud.WindowGlow*255+0.5))
				p[c] = byte(nv)
				peak = max(peak, byte(nv))
			}
			p[3] = peak
		}
	}
}

func outlineLength(ol []hud.Pt) float64 {
	total := 0.0
	for i := range ol {
		total += math.Hypot(ol[(i+1)%len(ol)][0]-ol[i][0], ol[(i+1)%len(ol)][1]-ol[i][1])
	}
	return total
}

// alongOutline is the point at of the way round a closed outline and the
// outline's direction there.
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
