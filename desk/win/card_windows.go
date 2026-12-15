//go:build windows

package win

import (
	"github.com/svanichkin/say/desk/model"
	"unsafe"

	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
)

// A row of the column on top is a card, as the rows of Windows 11's
// Settings: one font, one height, on the page's grey. As the Mac's rows: at
// its left the dot (online, not there, being asked, this device), its words;
// at its right a switch's toggle, a choice made's check, a chevron where it
// opens a column, and before them the person's face. Pressed: a shade darker; not to be done now: grey words.

var brushes = map[uint32]uintptr{}
var pens = map[uint32]uintptr{}

func brushOf(c uint32) uintptr {
	if b, ok := brushes[c]; ok {
		return b
	}
	b := call(pCreateSolidBrush, uintptr(c))
	brushes[c] = b
	return b
}

func penOf(c uint32) uintptr {
	if p, ok := pens[c]; ok {
		return p
	}
	p := call(pCreatePen, psSolid, 1, uintptr(c))
	pens[c] = p
	return p
}

func colorOf(c [3]int) uint32 { return uint32(c[0]) | uint32(c[1])<<8 | uint32(c[2])<<16 }

// accent is the user's accent colour (Windows' highlight).
func accent() uint32 { return theme.cAccent }

// drawCard draws row r into the control's rectangle d gives.
func drawCard(d *drawItem, r *row) {
	dc, rc := d.DC, d.Rc
	off := d.State&odsDisabled != 0
	bg := uint32(theme.cCard)
	pressed := r.kind != model.RowLabel && (r.open == 0 || r.it.Does) // a row opening by its … alone does nothing itself
	if !off && d.Ctl == hovered && pressed {
		bg = theme.cPressed
	}
	if d.State&odsSelected != 0 && pressed {
		bg = theme.cSelected
	}
	surface(dc, d.Ctl, rc) // the corners outside the card
	plate(dc, rc, bg)
	call(pSetBkMode, dc, transparent)

	it := r.it
	mid := int(rc.Top+rc.Bottom) / 2
	x := int(rc.Left) + px(16, wnd.dpi)
	right := int(rc.Right) - px(16, wnd.dpi)
	if it.Online || it.Offline || it.Asking || it.Here {
		x += personDot(dc, x, mid, it, theme.cGrey) + px(12, wnd.dpi)
	}

	switch {
	case r.kind == model.RowCheck:
		right -= toggle(dc, right, mid, it.State == "on", off)
	case it.Tick || it.Act == "save":
		right -= glyph(dc, right, rc, "\uE73E", accent())
	}
	if r.open != 0 { // its …, a button of its own over the card
		right -= int(placed[r.open].Right-placed[r.open].Left) + px(12, wnd.dpi)
	}

	if r.icon != 0 { // the person's face
		right -= r.iw
		call(pDrawIconEx, dc, uintptr(right), uintptr(mid-r.ih/2), r.icon, uintptr(r.iw), uintptr(r.ih), 0, 0, diNormal)
		right -= px(12, wnd.dpi)
	}
	color := uint32(theme.cText)
	switch {
	case off:
		color = theme.cOff
	case it.Danger:
		color = theme.cDanger
	}
	call(pSelectObject, dc, fonts.nav)
	call(pSetTextColor, dc, uintptr(color))
	t := rect{int32(x), rc.Top, int32(right - px(8, wnd.dpi)), rc.Bottom}
	call(pDrawText, dc, uintptr(unsafe.Pointer(utf16(r.text))), ^uintptr(0), ptr(&t), dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis|dtNoPrefix)

	if d.State&odsFocus != 0 && d.State&odsNoFocusRect == 0 { // reached by Tab
		f := rect{rc.Left + 3, rc.Top + 3, rc.Right - 3, rc.Bottom - 3}
		call(pDrawFocusRect, dc, ptr(&f))
	}
}

// personDot draws the dot of person it at x: online, not there, else grey;
// its width.
func personDot(dc uintptr, x, mid int, it menus.Item, grey uint32) int {
	c := grey
	if it.Online {
		c = colorOf(look.Green)
	} else if it.Offline {
		c = colorOf(look.Red)
	}
	s := px(8, wnd.dpi)
	call(pSelectObject, dc, penOf(c))
	call(pSelectObject, dc, brushOf(c))
	call(pEllipse, dc, uintptr(x), uintptr(mid-s/2), uintptr(x+s), uintptr(mid+s/2))
	return s
}

// glyph draws an icon (Segoe Fluent Icons) ending at right; its width.
func glyph(dc uintptr, right int, rc rect, g string, color uint32) int {
	w := px(20, wnd.dpi)
	call(pSelectObject, dc, fonts.icon)
	call(pSetTextColor, dc, uintptr(color))
	t := rect{int32(right - w), rc.Top, int32(right), rc.Bottom}
	call(pDrawText, dc, uintptr(unsafe.Pointer(utf16(g))), ^uintptr(0), ptr(&t), dtCenter|dtVCenter|dtSingleLine)
	return w + px(8, wnd.dpi)
}

// toggle draws Settings' switch ending at right, on or off; its width.
func toggle(dc uintptr, right, mid int, on, off bool) int {
	w, h := px(40, wnd.dpi), px(20, wnd.dpi)
	l, t := right-w, mid-h/2
	knob := px(12, wnd.dpi)
	line, fill, dot := uint32(theme.cGrey), uint32(theme.cCard), uint32(theme.cGrey)
	kx := l + (h-knob)/2
	if on {
		line, fill, dot = accent(), accent(), contrasting(accent())
		kx = right - (h-knob)/2 - knob
	}
	if off {
		line, dot = theme.cOff, theme.cOff
		if on {
			fill, dot = theme.cOff, cWhite
		}
	}
	call(pSelectObject, dc, penOf(line))
	call(pSelectObject, dc, brushOf(fill))
	call(pRoundRect, dc, uintptr(l), uintptr(t), uintptr(right), uintptr(t+h), uintptr(h), uintptr(h))
	call(pSelectObject, dc, penOf(dot))
	call(pSelectObject, dc, brushOf(dot))
	ky := mid - knob/2
	call(pEllipse, dc, uintptr(kx), uintptr(ky), uintptr(kx+knob), uintptr(ky+knob))
	return w + px(12, wnd.dpi)
}

// drawPlate draws a card with nothing on it (under a field's controls).
func drawPlate(dc uintptr, rc rect) { plate(dc, rc, theme.cCard) }

// plate is a card's shape: rounded, a hairline round it, filled with bg.
func plate(dc uintptr, rc rect, bg uint32) {
	call(pSelectObject, dc, penOf(theme.cLine))
	call(pSelectObject, dc, brushOf(bg))
	round := px(12, wnd.dpi)
	call(pRoundRect, dc, uintptr(rc.Left), uintptr(rc.Top), uintptr(rc.Right), uintptr(rc.Bottom), uintptr(round), uintptr(round))
}
