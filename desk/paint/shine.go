package paint

import (
	"image"
	"image/color"
	"time"

	"github.com/svanichkin/say/look"
)

// The effects people are shown with (Settings → Appearance), as the Mac's
// FaceShaped: the picture in blue noise, its colours moved apart, then it is cut to its
// shape, its edge going into what is behind it, then the shape's neon over
// it, shining outside it too; the edge and the neon moving.

// GlowRound is how far outside a picture its neon shines, in points.
const GlowRound = 14

// Pixels along a mask's longer side: small where each is drawn anew, the
// rest stretched.
const (
	stillMost = 720
	movesMost = 256
)

// masks are a picture's edge and neon, drawn once for all its frames, and
// while they move once for each step.
type maskKey struct {
	w, h, round int
	edge        look.Edge
	neon, hue   int // neon 0: the edge's mask
	margin      int
}

type mask struct {
	at  float64
	pix *image.RGBA // premultiplied
}

var masks = map[maskKey]*mask{} // the UI thread's

func maskOf(k maskKey, at float64) *image.RGBA {
	if m := masks[k]; m != nil && m.at == at {
		return m.pix
	}
	most := stillMost
	if at > 0 {
		most = movesMost
	}
	w, h, margin := k.w, k.h, k.margin
	if long := max(w, h); long > most {
		w, h, margin = max(1, w*most/long), max(1, h*most/long), max(1, margin*most/long)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	switch {
	case k.neon > 0:
		k.edge.Glow(img.Pix, w, h, margin, k.round, k.hue, k.neon, at)
	case k.edge.On():
		k.edge.Mask(img.Pix, w, h, k.round, at)
	default: // a rectangle's round corners
		for i := range img.Pix {
			img.Pix[i] = 0xff
		}
		Cut(img, k.round)
	}
	img = Stretched(img, k.w, k.h)
	if len(masks) >= 24 {
		clear(masks)
	}
	masks[k] = &mask{at, img}
	return img
}

// Stretched is img w x h, its pixels smoothed.
func Stretched(img *image.RGBA, w, h int) *image.RGBA {
	sw, sh := img.Rect.Dx(), img.Rect.Dy()
	if sw == w && sh == h {
		return img
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	// where each pixel is in img, in 256ths, between its pixels' middles
	from := func(i, n, sn int) (a, b, part int) {
		at := max(0, min(((2*i+1)*sn*128)/n-128, (sn-1)*256))
		return at >> 8, min(at>>8+1, sn-1), at & 255
	}
	type step struct{ a, b, part int }
	cols := make([]step, w)
	for x := range cols {
		cols[x].a, cols[x].b, cols[x].part = from(x, w, sw)
	}
	for y := range h {
		t, u, down := from(y, h, sh)
		top, under := img.Pix[t*img.Stride:], img.Pix[u*img.Stride:]
		row := out.Pix[y*out.Stride:]
		for x, c := range cols {
			for k := range 4 {
				v := int(top[c.a*4+k])*(256-c.part) + int(top[c.b*4+k])*c.part
				z := int(under[c.a*4+k])*(256-c.part) + int(under[c.b*4+k])*c.part
				row[x*4+k] = byte((v*(256-down) + z*down) >> 16)
			}
		}
	}
	return out
}

// Dressed is picture img (opaque, changed in place) of one shown as f, with the
// effects, its corners round of 100, over what is behind it: opaque, m
// larger on each side (0 with no neon). behind gives the colours there, from the
// larger picture's top left; nil: the picture is clear there, its alpha
// multiplied in.
func Dressed(img *image.RGBA, f look.Face, round, m int, behind func(x, y int) color.RGBA) *image.RGBA {
	s := f.Shine()
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if s.Noise > 0 {
		img = look.Noised(img, w, h, s.Noise)
	}
	look.Split(img.Pix, w, h, s.By(w), s.SplitHue)
	at := s.At(time.Now())
	edge := f.Edge()
	still := at
	if !edge.On() {
		still = 0 // round corners do not move
	}
	edges := maskOf(maskKey{w: w, h: h, round: round, edge: edge}, still)
	var glow *image.RGBA
	if s.Neon > 0 {
		glow = maskOf(maskKey{w: w + 2*m, h: h + 2*m, round: round, edge: edge, neon: s.Neon, hue: s.Hue, margin: m}, at)
	}
	out := image.NewRGBA(image.Rect(0, 0, w+2*m, h+2*m))
	for y := range h + 2*m {
		for x := range w + 2*m {
			o := y*out.Stride + x*4
			p, a := []byte(nil), 0
			if ix, iy := x-m, y-m; ix >= 0 && iy >= 0 && ix < w && iy < h {
				i := iy*img.Stride + ix*4
				p, a = img.Pix[i:i+3], int(edges.Pix[iy*edges.Stride+ix*4+3])
			}
			var c [3]int
			alpha := 255
			if behind == nil {
				alpha = a
			} else if a < 255 {
				b := behind(x, y)
				c = [3]int{int(b.R) * (255 - a), int(b.G) * (255 - a), int(b.B) * (255 - a)}
			}
			if a > 0 {
				c[0] += int(p[0]) * a
				c[1] += int(p[1]) * a
				c[2] += int(p[2]) * a
			}
			if glow != nil {
				if g := glow.Pix[o : o+4]; g[3] > 0 { // the same size: the same place
					rest := 255 - int(g[3])
					for k := range c {
						c[k] = c[k]*rest/255 + int(g[k])*255
					}
					alpha = alpha*rest/255 + int(g[3])
				}
			}
			out.Pix[o], out.Pix[o+1], out.Pix[o+2], out.Pix[o+3] = byte(min(255, c[0]/255)), byte(min(255, c[1]/255)), byte(min(255, c[2]/255)), byte(alpha)
		}
	}
	return out
}
