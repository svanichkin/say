//go:build windows

package win

import (
	"image"
	"unsafe"

	"github.com/svanichkin/say/look"
	"golang.org/x/sys/windows/registry"
)

// COLORREF colours for Fluent surfaces. Windows supplies the app theme,
// accent and high-contrast colours. All drawing runs on the window thread.
type palette struct {
	cPage, cCard, cPressed, cLine, cText, cGrey, cOff, cDanger, cInput, cSelected, cAccent uint32
	dark, contrast                                                                         bool
}

const cWhite = 0xffffff

var theme = fluent(false)
var side = listPalette(theme) // the list's at the left
var hovered hwnd
var trackMouse = user32.NewProc("TrackMouseEvent")
var setBkColor = gdi32.NewProc("SetBkColor")

// Watch child controls in the message loop without replacing their input handling.
func trackHover(m msg) {
	const (
		mouseMove  = 0x200
		mouseLeave = 0x2a3
	)
	switch m.Message {
	case mouseMove:
		if m.Hwnd == wnd.nav && wnd.nav != 0 {
			navHover(int(int16(hiword(m.LParam))))
		}
		if hovered == m.Hwnd {
			return
		}
		old := hovered
		hovered = m.Hwnd
		var t struct {
			size, flags uint32
			target      hwnd
			time        uint32
		}
		t.size, t.flags, t.target = uint32(unsafe.Sizeof(t)), 2, hovered
		call(trackMouse, ptr(&t))
		invalidate(old)
		invalidate(hovered)
	case mouseLeave:
		if m.Hwnd == wnd.nav && wnd.nav != 0 {
			navHover(-1)
		}
		if hovered == m.Hwnd {
			hovered = 0
			invalidate(m.Hwnd)
		}
	}
}

func fluent(dark bool) palette {
	if dark {
		return palette{0x202020, 0x2d2d2d, 0x393939, 0x383838, 0xfafafa, 0xc8c8c8, 0x989898, 0x9999ff, 0x373737, 0x353535, 0xf3d160, true, false}
	}
	return palette{0xf3f3f3, 0xfbfbfb, 0xededed, 0xe5e5e5, 0x1a1a1a, 0x565656, 0x777777, 0x1c2bc4, cWhite, 0xe7e7e7, 0xb46700, false, false}
}

// listPalette is the list's at the left: dark whatever the window's, as the
// Mac's (Platform.behindLists, row); in high contrast the window's.
func listPalette(p palette) palette {
	if p.contrast {
		return p
	}
	d := fluent(true)
	d.cPage, d.cCard, d.cPressed, d.cAccent = 0x1c1c1c, 0x2b2b2b, 0x393939, p.cAccent
	return d
}

func windowsPalette() palette {
	var hc struct {
		size, flags uint32
		scheme      uintptr
	}
	hc.size = uint32(unsafe.Sizeof(hc))
	if call(pSystemParametersInfo, 0x42, uintptr(hc.size), ptr(&hc), 0) != 0 && hc.flags&1 != 0 {
		sys := func(i uintptr) uint32 { return uint32(call(pGetSysColor, i)) }
		return palette{sys(5), sys(5), sys(15), sys(8), sys(8), sys(8), sys(17), sys(8), sys(5), sys(5), sys(colorHighlight), false, true}
	}
	dark := false
	if k, e := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE); e == nil {
		v, _, err := k.GetIntegerValue("AppsUseLightTheme")
		dark = err == nil && v == 0
		k.Close()
	}
	p := fluent(dark)
	if k, e := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Explorer\Accent`, registry.QUERY_VALUE); e == nil {
		b, _, err := k.GetBinaryValue("AccentPalette")
		k.Close()
		i := 4 * 4
		if dark {
			i = 4
		}
		if err == nil && len(b) >= i+3 {
			p.cAccent = uint32(b[i]) | uint32(b[i+1])<<8 | uint32(b[i+2])<<16
		}
	}
	return p
}

func applyTheme(p palette) {
	theme, side = p, listPalette(p)
	navTheme()
	dark := uint32(b2i(p.dark, 1, 0))
	call(pDwmSetWindowAttribute, wnd.main, 20, ptr(&dark), 4)
	caption := p.cPage // the title bar one with the tabs under it
	if p.contrast {
		caption = ^uint32(0) // DWMWA_COLOR_DEFAULT
	}
	call(pDwmSetWindowAttribute, wnd.main, 35, ptr(&caption), 4) // DWMWA_CAPTION_COLOR
	if wnd.pane != 0 {
		// Redraw child controls too, including the selection in the sidebar.
		call(user32.NewProc("RedrawWindow"), wnd.main, 0, 0, 0x85)
	}
}

func contrasting(bg uint32) uint32 {
	if 299*(bg&255)+587*((bg>>8)&255)+114*((bg>>16)&255) > 145000 {
		return 0x111111
	}
	return cWhite
}

// surface fills r of window w with what is behind it.
func surface(dc uintptr, w hwnd, r rect) {
	call(pFillRect, dc, ptr(&r), groundBrush(dc, w))
}
func editColours(dc uintptr) uintptr {
	call(pSetTextColor, dc, uintptr(theme.cText))
	call(setBkColor, dc, uintptr(theme.cInput))
	return brushOf(theme.cInput)
}
func inputPlate(dc, edit hwnd, padX, padY int) {
	r := placed[edit]
	if r.Right <= 0 || r.Bottom <= 0 {
		return
	}
	x, y := int32(px(padX, wnd.dpi)), int32(px(padY, wnd.dpi))
	box := rect{r.Left - x, r.Top - y, r.Left + r.Right + x, r.Top + r.Bottom + y}
	rounded(dc, box, px(5, wnd.dpi), theme.cInput, theme.cLine)
	line := theme.cOff
	if call(pGetFocus) == edit {
		line = accent()
	}
	box.Left += 3
	box.Right -= 3
	box.Top = box.Bottom - int32(max(1, px(1, wnd.dpi)))
	call(pFillRect, dc, ptr(&box), brushOf(line))
}

func label(dc uintptr, box rect, font uintptr, ink uint32, s string, align uintptr) {
	call(pSetBkMode, dc, transparent)
	call(pSetTextColor, dc, uintptr(ink))
	call(pSelectObject, dc, font)
	call(pDrawText, dc, uintptr(unsafe.Pointer(utf16(s))), ^uintptr(0), ptr(&box), align|dtVCenter|dtSingleLine|dtEndEllipsis|dtNoPrefix)
}

func rounded(dc uintptr, r rect, radius int, fill, border uint32) {
	call(pSelectObject, dc, penOf(border))
	call(pSelectObject, dc, brushOf(fill))
	call(pRoundRect, dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom), uintptr(2*radius), uintptr(2*radius))
}

func keyboardFocus(d *drawItem) {
	if d.State&odsFocus != 0 && d.State&odsNoFocusRect == 0 {
		r := d.Rc
		r.Left += 4
		r.Top += 4
		r.Right -= 4
		r.Bottom -= 4
		call(pDrawFocusRect, d.DC, ptr(&r))
	}
}

type buttonStyle int

const (
	normal buttonStyle = iota
	primary
	danger
)

func action(d *drawItem, title string, style buttonStyle) {
	surface(d.DC, d.Ctl, d.Rc)
	button(d, title, style)
}

// actionOn is a button on a card of colour behind.
func actionOn(d *drawItem, title string, style buttonStyle, behind uint32) {
	call(pFillRect, d.DC, ptr(&d.Rc), brushOf(behind))
	button(d, title, style)
}

func button(d *drawItem, title string, style buttonStyle) {
	r := d.Rc
	bg, ink, border := theme.cCard, theme.cText, theme.cLine
	if d.State&odsDisabled != 0 {
		ink = theme.cOff
	} else if style != normal {
		bg = accent()
		if !theme.contrast {
			if style == danger {
				bg = 0x2524bc
			}
		}
		ink, border = contrasting(bg), bg
	}
	if d.Ctl == hovered && d.State&odsDisabled == 0 {
		border = accent()
		if style == normal {
			bg = theme.cPressed
		}
	}
	if d.State&odsSelected != 0 {
		bg, ink = theme.cSelected, theme.cText
	}
	if d.Ctl != wnd.back || d.Ctl == hovered || d.State&odsSelected != 0 {
		rounded(d.DC, r, px(5, wnd.dpi), bg, border)
	}
	font := fonts.icon
	if len([]rune(title)) > 1 {
		font = fonts.text
	}
	label(d.DC, r, font, ink, title, dtCenter)
	keyboardFocus(d)
}

const ssOwnerDraw = 0xD

// Cover the edges with what is behind the camera.
// Reuse it between frames, including while the camera shows snow.
type videoEdge struct {
	width, height int
	theme         palette
	at            image.Point // where it is on its page
	round         int
	edge          look.Edge
	icon          uintptr
}

var videoEdges = map[hwnd]videoEdge{}

func fadeVideo(dc, view hwnd, w, h, round int) {
	edge := look.PictureEdge()
	if w <= 0 || h <= 0 || !edge.On() {
		return
	}
	old := videoEdges[view]
	at, _ := standsOn(view)
	if old.width != w || old.height != h || old.edge != edge || old.theme != theme || old.at != at || old.round != round {
		if old.icon != 0 {
			call(pDestroyIcon, old.icon)
		}
		behind := groundAt(view)
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		edge.Each(w, h, round, func(x, y int, a byte) {
			c := behind(x, y)
			c.A = 255 - a
			img.SetRGBA(x, y, c)
		})
		old = videoEdge{w, h, theme, at, round, edge, iconOf(img)}
		videoEdges[view] = old
	}
	call(pDrawIconEx, dc, 0, 0, old.icon, uintptr(w), uintptr(h), 0, 0, diNormal)
}
