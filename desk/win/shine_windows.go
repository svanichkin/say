//go:build windows

package win

import (
	"github.com/svanichkin/say/desk/paint"
	"image"
	"image/color"

	"github.com/svanichkin/say/look"
)

// The effects people are shown with (Settings → Appearance), as the Mac's
// FaceShaped: the picture's colours moved apart, then it is cut to its
// shape, its edge going into what is behind it, then the shape's neon over
// it, shining outside it too; the edge and the neon moving. Worked out by
// look, as everywhere; Windows has none of its own.

// shineRound is how far outside a picture of one shown as f its neon shines (0: there is none).
func shineRound(f look.Face) int {
	if f.Shine().Neon == 0 {
		return 0
	}
	return px(paint.GlowRound, wnd.dpi)
}

// shines: more than the shape and its edge is to be drawn.
func shines(f look.Face) bool { return f.Shine() != look.Shine{} }

// portrayed is a person's picture a control draws with the effects: w x h
// pixels, its corners round of 100; the control leaves it shineRound more on
// each side.
type portrayed struct {
	img   *image.RGBA
	face  look.Face // how they are shown
	round int
	turns bool // another picture being put: the waiting ring over it
}

func (p *portrayed) size() (w, h int) {
	if p.img == nil {
		return 0, 0
	}
	m := shineRound(p.face)
	return p.img.Rect.Dx() + 2*m, p.img.Rect.Dy() + 2*m
}

// draw puts it in the middle of the control, smaller where the control is
// lower; nothing is drawn twice, so that it does not flicker as it moves.
func (p *portrayed) draw(d *drawItem) {
	if p.img == nil {
		surface(d.DC, d.Ctl, d.Rc)
		return
	}
	m := shineRound(p.face)
	w, h := p.img.Rect.Dx(), p.img.Rect.Dy()
	if avail := int(d.Rc.Bottom) - 2*m; avail < h {
		w, h = max(1, w*max(1, avail)/h), max(1, avail)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	paint.Fill(img, p.img.Pix, p.img.Rect.Dx(), p.img.Rect.Dy())
	if p.turns {
		for i := range img.Pix {
			if i%4 != 3 {
				img.Pix[i] /= 2
			}
		}
		ring(img, float64(px(40, wnd.dpi)), 0x808080, cWhite)
	}
	x, y := (int(d.Rc.Right)-w)/2-m, (int(d.Rc.Bottom)-h)/2-m
	at := groundAt(d.Ctl)
	whole := paint.Dressed(img, p.face, p.round, m, func(px, py int) color.RGBA { return at(max(0, x+px), max(0, y+py)) })
	l, t, r, b := int32(x), int32(y), int32(x+whole.Rect.Dx()), int32(y+whole.Rect.Dy())
	for _, side := range []rect{{0, 0, d.Rc.Right, t}, {0, b, d.Rc.Right, d.Rc.Bottom}, {0, t, l, b}, {r, t, d.Rc.Right, b}} {
		if side.Right > side.Left && side.Bottom > side.Top {
			surface(d.DC, d.Ctl, side)
		}
	}
	drawImage(d.DC, whole, x, y)
}

// shineTimer is a window's timer for what moves on it.
const shineTimer = 7

// shineOn has w told (wmTimer, shineTimer) to draw what moves on it anew,
// while anything does (on).
func shineOn(w hwnd, on bool) {
	if on {
		call(pSetTimer, w, shineTimer, 1000/12, 0)
	} else {
		call(pKillTimer, w, shineTimer)
	}
}
