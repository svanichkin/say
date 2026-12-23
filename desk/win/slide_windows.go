package win

import (
	"time"

	"github.com/svanichkin/say/desk/model"
)

// A page pushed (deeper) slides in from the right over the one before, one
// popped (back) slides that out to the right (model.Slide), as the iPhone's
// and Android's: Windows has no such slide of its own windows, so the page
// is shown as it was and as it is now, two pictures of the window, moved
// over it on a window of their own until they stand.

var (
	pGetWindowLong          = user32.NewProc("GetWindowLongW")
	pRedrawWindow           = user32.NewProc("RedrawWindow")
	pSetViewportOrgEx       = gdi32.NewProc("SetViewportOrgEx")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
)

const (
	wmPrint        = 0x0317
	prfClient      = 0x4
	prfEraseBkgnd  = 0x8
	prfChildren    = 0x10
	rdwInvalidate  = 0x1
	rdwUpdateNow   = 0x100
	rdwAllChildren = 0x80
	slideTimer     = 41
	slideTime      = 300 * time.Millisecond // as the iPhone's
)

// shot is the window's client area as a picture.
type shot struct{ dc, bmp, was uintptr }

// pageShot is a picture of the window as it is now, whatever is held over it:
// its parts draw themselves (its floating tabs left out: they stay where they
// are).
func pageShot() shot {
	s := newShot()
	for _, part := range []hwnd{wnd.bar, wnd.nav, wnd.pane} {
		if seen(part) {
			call(pSetViewportOrgEx, s.dc, uintptr(placed[part].Left), uintptr(placed[part].Top), 0)
			whole := rect{0, 0, placed[part].Right, placed[part].Bottom} // its scroll bar draws nothing: what is behind it there
			if part == wnd.nav {
				call(pFillRect, s.dc, ptr(&whole), brushOf(side.cPage))
			} else {
				surface(s.dc, part, whole)
			}
			send(part, wmPrint, s.dc, prfClient|prfEraseBkgnd|prfChildren)
		}
	}
	call(pSetViewportOrgEx, s.dc, 0, 0, 0)
	return s
}

// newShot is a picture of the size of the window's client area, empty.
func newShot() shot {
	w, h := clientSize(wnd.main)
	screen := call(pGetDC, wnd.main)
	defer call(pReleaseDC, wnd.main, screen)
	s := shot{dc: call(pCreateCompatibleDC, screen), bmp: call(pCreateCompatibleBitmap, screen, uintptr(w), uintptr(h))}
	s.was = call(pSelectObject, s.dc, s.bmp)
	return s
}

func (s shot) free() {
	if s.dc != 0 {
		call(pSelectObject, s.dc, s.was)
		call(pDeleteObject, s.bmp)
		call(pDeleteDC, s.dc)
	}
}

// sliding is the slide going on (w 0: none).
var sliding struct {
	w        hwnd
	from, to shot
	way      int
	x, y, cw int // where the page is in the window, its width
	ch       int
	began    time.Time
}

// holdPage puts the page as it was over the window: what is drawn after it
// (redraw) is not seen until it slides (slidePage).
func holdPage() {
	endSlide()
	w, h := clientSize(wnd.main)
	sliding.from, sliding.to, sliding.way = pageShot(), shot{}, 0
	sliding.x, sliding.y, sliding.cw, sliding.ch = 0, 0, w, h
	sliding.w = create(0, "SayPane", "", wsChild|wsVisible|wsClipSiblings, 0, 0, w, h, wnd.main)
	handlers[sliding.w] = slideProc
	coverPage()
	call(pRedrawWindow, sliding.w, 0, 0, rdwInvalidate|rdwUpdateNow)
}

// coverPage keeps the slide over the page's windows, the floating tabs over it.
func coverPage() {
	call(pSetWindowPos, sliding.w, 0, 0, 0, 0, 0, swpNoMove|swpNoSize)
	if nav.way.Alone() && seen(wnd.tabs) {
		call(pSetWindowPos, wnd.tabs, 0, 0, 0, 0, 0, swpNoMove|swpNoSize)
	}
}

// slidePage slides the page held (holdPage) to the page as it is drawn now,
// the way of way (model.Slide); in one column the parts and the page in turn,
// side by side the page alone.
func slidePage(way int) {
	w, h := clientSize(wnd.main)
	barH := int(placed[wnd.bar].Bottom)
	x, y, cw, ch := 0, barH, w, h-barH
	if !nav.way.Alone() {
		at := placed[wnd.pane]
		x, y, cw, ch = int(at.Left), int(at.Top), int(at.Right), int(at.Bottom) // its width and height (move)
	}
	if cw <= 0 || ch <= 0 {
		endSlide()
		return
	}
	sliding.to, sliding.way = pageShot(), way
	sliding.x, sliding.y, sliding.cw, sliding.ch, sliding.began = x, y, cw, ch, time.Now()
	call(pMoveWindow, sliding.w, uintptr(x), uintptr(y), uintptr(cw), uintptr(ch), 1)
	coverPage()
	call(pSetTimer, sliding.w, slideTimer, 1000/60, 0)
}

// endSlide ends the slide going on: the page itself shown.
func endSlide() {
	if sliding.w == 0 {
		return
	}
	w := sliding.w
	sliding.w = 0
	call(pKillTimer, w, slideTimer)
	forget(w)
	call(pDestroyWindow, w)
	sliding.from.free()
	sliding.to.free()
	drawNow()
}

// drawNow draws the window whole at once: what was over it is gone, and what
// is under it comes in one piece, not part by part.
func drawNow() { call(pRedrawWindow, wnd.main, 0, 0, rdwInvalidate|rdwUpdateNow|rdwAllChildren) }

func slideProc(m uint32, wp, lp uintptr) (uintptr, bool) {
	switch m {
	case wmEraseBkgnd:
		return 1, true
	case wmTimer:
		if time.Since(sliding.began) >= slideTime {
			endSlide()
		} else {
			invalidate(sliding.w)
		}
		return 0, true
	case wmPaint:
		var ps paintStruct
		dc := call(pBeginPaint, sliding.w, ptr(&ps))
		paintSlide(dc)
		call(pEndPaint, sliding.w, ptr(&ps))
		return 0, true
	}
	return 0, false
}

// paintSlide draws the two pictures where they are now: deeper, the new page
// in from the right over the old one moving a third of its width left; back,
// the old one out to the right over the new one coming from a third left.
func paintSlide(dc uintptr) {
	t := min(1, float64(time.Since(sliding.began))/float64(slideTime))
	p := 1 - (1-t)*(1-t)*(1-t) // eased out
	w, h := sliding.cw, sliding.ch
	back := call(pCreateCompatibleDC, dc)
	bmp := call(pCreateCompatibleBitmap, dc, uintptr(w), uintptr(h))
	was := call(pSelectObject, back, bmp)
	put := func(s shot, at int) {
		call(pBitBlt, back, uintptr(at), 0, uintptr(w), uintptr(h), s.dc, uintptr(sliding.x), uintptr(sliding.y), srcCopy)
	}
	if sliding.way == 0 { // held
		put(sliding.from, 0)
	} else if sliding.way > 0 {
		put(sliding.from, -int(float64(w)*p/3))
		put(sliding.to, int(float64(w)*(1-p)))
	} else {
		put(sliding.to, -int(float64(w)*(1-p)/3))
		put(sliding.from, int(float64(w)*p))
	}
	call(pBitBlt, dc, 0, 0, uintptr(w), uintptr(h), back, 0, 0, srcCopy)
	call(pSelectObject, back, was)
	call(pDeleteObject, bmp)
	call(pDeleteDC, back)
}

// seen: the window is shown, as it says itself (whatever it is in is not asked:
// a test's desktop may be nobody's).
func seen(w hwnd) bool { return call(pGetWindowLong, w, ^uintptr(15))&wsVisible != 0 } // GWL_STYLE

// slideOf is how the page goes from the one drawn last to s (model.Slide),
// s kept as the last; not on the screen, in place.
func slideOf(s model.Shown) int {
	way := model.Slide(wnd.was, s)
	wnd.was = s
	if !seen(wnd.main) {
		return 0
	}
	return way
}
