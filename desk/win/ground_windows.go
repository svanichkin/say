//go:build windows

package win

import (
	"encoding/binary"
	"github.com/svanichkin/say/desk/paint"
	"image"
	"image/color"
	"slices"
)

// What is behind everything, the Mac's two patterns (desk/apple/Menu.swift):
// behind the pages' list at the left a net of level waves (BackdropWaves);
// behind the page at the right and a call, porcelain with upright waves in
// pairs (ThreadBackdrop). A pattern is tied to its page and scrolls with it:
// a control shows the piece it stands on. In high contrast there is none.

// ground is a pattern's tile, to repeat, and the brush of it.
type ground struct {
	tile  *image.RGBA
	brush uintptr
}

type groundKey struct {
	on   page
	dpi  uint32
	dark bool
}

var grounds = map[groundKey]*ground{}

// page is which of the window's parts something stands on.
type page int

const (
	onPage page = iota // the page at the right, a call
	onList             // the list at the left
	onBar              // the tabs: no pattern
)

// standsOn is where window w is on its page, in the pattern's pixels, and
// which that is.
func standsOn(w hwnd) (at image.Point, on page) {
	in := w
	switch w {
	case wnd.bar, wnd.nav, wnd.foot, wnd.pane, talk.panel, joining.pane:
	default:
		at = image.Pt(int(placed[w].Left), int(placed[w].Top))
		in = call(pGetParent, w)
	}
	switch in {
	case wnd.bar:
		on = onBar
	case wnd.nav:
		at.Y += listTop()
		on = onList
	case wnd.foot: // goes on from the list's
		at.Y += int(placed[wnd.nav].Bottom)
		on = onList
	case wnd.pane:
		at.Y += wnd.top
	}
	return at, on
}

// groundOf is the page's pattern (nil: none).
func groundOf(on page) *ground {
	if theme.contrast || on == onBar {
		return nil
	}
	key := groundKey{on, uint32(wnd.dpi), on == onPage && theme.dark}
	if g := grounds[key]; g != nil {
		return g
	}
	k := float64(wnd.dpi) / 96
	var g *ground
	if on == onList {
		g = &ground{tile: paint.Waves(inked(side.cPage, 0, 0), inked(side.cText, 0, 0), k)}
	} else {
		g = &ground{tile: paint.Thread(theme.dark, k)}
	}
	g.brush = patternBrush(g.tile)
	grounds[key] = g
	return g
}

// inked is the colour of page with a line over it, so much of one.
func inked(page, line uint32, part float64) color.RGBA {
	of := func(c uint32) color.RGBA { return color.RGBA{uint8(c), uint8(c >> 8), uint8(c >> 16), 255} }
	return paint.Mix(of(page), of(line), part)
}

// patternBrush is a brush that repeats tile.
func patternBrush(tile *image.RGBA) uintptr {
	w, h := tile.Rect.Dx(), tile.Rect.Dy()
	dib := make([]byte, 40, 40+4*w*h) // BITMAPINFOHEADER, then the rows from the bottom
	binary.LittleEndian.PutUint32(dib, 40)
	binary.LittleEndian.PutUint32(dib[4:], uint32(w))
	binary.LittleEndian.PutUint32(dib[8:], uint32(h))
	binary.LittleEndian.PutUint16(dib[12:], 1)
	binary.LittleEndian.PutUint16(dib[14:], 32)
	for y := h - 1; y >= 0; y-- {
		for x := range w {
			c := tile.RGBAAt(x, y)
			dib = append(dib, c.B, c.G, c.R, 0)
		}
	}
	return call(pCreateDIBPatternBrushPt, ptr(&dib[0]), 0)
}

// groundBrush is the brush of what is behind window w, dc's origin set so
// that the pattern goes on from around it.
func groundBrush(dc uintptr, w hwnd) uintptr {
	at, on := standsOn(w)
	g := groundOf(on)
	if g == nil || g.brush == 0 {
		return brushOf(theme.cPage)
	}
	size := g.tile.Rect.Size()
	var view point // the window's place in dc (drawn through a buffer, or printed), which the origin does not take in
	call(pGetViewportOrgEx, dc, ptr(&view))
	call(pSetBrushOrgEx, dc, uintptr(int(view.X)+size.X-at.X%size.X), uintptr(int(view.Y)+size.Y-at.Y%size.Y), 0)
	return g.brush
}

// viewUnder is the call's view button w is over (-1: none).
func viewUnder(w hwnd) int {
	if talk.panel == 0 {
		return -1
	}
	return slices.Index(talk.views[:], call(pGetParent, w))
}

// groundAt gives the colour behind each pixel of window w.
func groundAt(w hwnd) func(x, y int) color.RGBA {
	if w == talk.send && w != 0 { // on the chat's card
		c := inked(theme.cCard, 0, 0)
		return func(int, int) color.RGBA { return c }
	}
	if i := viewUnder(w); i >= 0 { // over a call's view: its picture
		s, l, t := &sheets[i], int(placed[w].Left)+shone[i], int(placed[w].Top)+shone[i]
		return func(x, y int) color.RGBA {
			if x, y = x+l, y+t; x < 0 || y < 0 || x >= s.w || y >= s.h {
				return color.RGBA{A: 255}
			}
			p := s.pix[(y*s.w+x)*4:]
			return color.RGBA{p[2], p[1], p[0], 255}
		}
	}
	at, on := standsOn(w)
	g := groundOf(on)
	if g == nil {
		c := inked(theme.cPage, 0, 0)
		return func(int, int) color.RGBA { return c }
	}
	size := g.tile.Rect.Size()
	return func(x, y int) color.RGBA {
		return g.tile.RGBAAt(((at.X+x)%size.X+size.X)%size.X, ((at.Y+y)%size.Y+size.Y)%size.Y)
	}
}
