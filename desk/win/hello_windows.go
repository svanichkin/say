//go:build windows

package win

import (
	"image"
	"image/color"
	"image/draw"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/desk/paint"
)

// What stands on the page itself, in its middle, no card behind it: the
// page's own name (RowTitle), what is said under it (RowWords), its one
// button (RowNext); a welcome (PageHello) is they alone, under Say's icon.

// logo is Say's icon over the welcome's name: drawn on the page behind its
// controls.
type logo struct {
	icon uintptr
	side int // device pixels
	at   point
}

func (l *logo) place(x, y, side int) {
	if l.side != side {
		if l.icon != 0 {
			call(pDestroyIcon, l.icon)
		}
		l.icon, l.side = 0, side
		if img := paint.Logo(wnd.o.Logo, side); img != nil {
			flat := image.NewNRGBA(img.Rect) // an icon's alpha: not multiplied in
			draw.Draw(flat, flat.Rect, img, image.Point{}, draw.Src)
			l.icon = iconOf(&image.RGBA{Pix: flat.Pix, Stride: flat.Stride, Rect: flat.Rect})
		}
	}
	if at := (point{int32(x), int32(y)}); at != l.at {
		l.at = at
		call(pInvalidateRect, wnd.pane, 0, 1)
	}
}

func (l *logo) draw(dc uintptr) {
	if l.icon != 0 {
		call(pDrawIconEx, dc, uintptr(l.at.X), uintptr(l.at.Y), l.icon, uintptr(l.side), uintptr(l.side), 0, 0, diNormal)
	}
}

// saidFont is the joining screen's type: its heading's, its lines'.
func saidFont(k model.RowKind) uintptr {
	if k == model.RowTitle {
		return fonts.head
	}
	return fonts.nav
}

// saidHigh is how high the words of row r are, broken into lines w wide.
func saidHigh(r *row, w int) int { return highIn(text(r.ctl), saidFont(r.kind), w) }

// placeNext puts the page's button at y, in the middle of w from x; its height.
func placeNext(r *row, x, y, w int) int {
	wide, high := min(w, px(420, wnd.dpi)), px(44, wnd.dpi)
	move(r.ctl, x+(w-wide)/2, y, wide, high)
	return high
}

// placeHello lays the welcome out in the pane, w x h: the icon and the words
// in the middle, the button at the bottom; too low a pane: one under another,
// scrolled.
func placeHello(w, h int) {
	pad, side := px(24, wnd.dpi), px(paint.LogoSide, wnd.dpi)
	inner := w - 2*pad
	tall, foot := side+px(16, wnd.dpi), 0
	for i := range wnd.rows {
		if r := &wnd.rows[i]; r.kind == model.RowNext {
			foot = px(44+40, wnd.dpi)
		} else {
			tall += px(8, wnd.dpi) + saidHigh(r, inner)
		}
	}
	wnd.tall = max(h, pad+tall+pad+foot)
	wnd.top = scrollBar(wnd.pane, wnd.top, h, wnd.tall)
	y := (wnd.tall-foot-tall)/2 - wnd.top
	wnd.logo.place((w-side)/2, y, side)
	y += side + px(16, wnd.dpi)
	for i := range wnd.rows {
		r := &wnd.rows[i]
		if r.kind == model.RowNext {
			placeNext(r, pad, wnd.tall-foot-wnd.top, inner)
			continue
		}
		y += px(8, wnd.dpi)
		high := saidHigh(r, inner)
		move(r.ctl, pad, y, inner, high)
		y += high
	}
	if width, _ := clientSize(wnd.pane); width != w { // the scroll bar came or went
		placeHello(width, h)
	}
}

// drawNext is the page's button: the accent's; not to be pressed yet: grey.
func drawNext(d *drawItem, title string) {
	surface(d.DC, d.Ctl, d.Rc)
	bg, border := accent(), accent()
	ink := contrasting(bg)
	switch {
	case d.State&odsDisabled != 0:
		bg = bgr(paint.NotYet(theme.dark))
		border, ink = bg, bgr(paint.NotYetInk(theme.dark))
		if theme.contrast {
			bg, border, ink = theme.cSelected, theme.cLine, theme.cOff
		}
	case d.State&odsSelected != 0:
		bg = shade(bg, theme.cText, 0.2)
		border, ink = bg, contrasting(bg)
		if theme.contrast {
			bg, border, ink = theme.cSelected, theme.cText, theme.cText
		}
	case d.Ctl == hovered:
		border = theme.cText
	}
	rounded(d.DC, d.Rc, px(8, wnd.dpi), bg, border)
	label(d.DC, d.Rc, fonts.part, ink, title, dtCenter)
	keyboardFocus(d)
}

// bgr is c as Windows takes it.
func bgr(c color.RGBA) uint32 { return uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16 }

// pressNext presses the page's button, if it has one and it can be.
func pressNext() bool {
	for i, r := range wnd.rows {
		if r.kind == model.RowNext && !r.it.Off {
			clicked(i)
			return true
		}
	}
	return false
}
