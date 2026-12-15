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
	pPrintWindow            = user32.NewProc("PrintWindow")
	pRedrawWindow           = user32.NewProc("RedrawWindow")
	pCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
)

const (
	pwClientOnly        = 1
	pwRenderFullContent = 2
	rdwInvalidate       = 0x1
	rdwUpdateNow        = 0x100
	rdwAllChildren      = 0x80
	slideTimer          = 41
	slideTime           = 300 * time.Millisecond // as the iPhone's
)

// shot is the window's client area as a picture.
type shot struct{ dc, bmp, was uintptr }

// pageShot is a picture of the window as it is now (its floating tabs left out:
// they stay where they are).
func pageShot() shot {
	w, h := clientSize(wnd.main)
	screen := call(pGetDC, wnd.main)
	defer call(pReleaseDC, wnd.main, screen)
	s := shot{dc: call(pCreateCompatibleDC, screen), bmp: call(pCreateCompatibleBitmap, screen, uintptr(w), uintptr(h))}
	s.was = call(pSelectObject, s.dc, s.bmp)
	tabs := call(pIsWindowVisible, wnd.tabs) != 0
	if tabs {
		call(pShowWindow, wnd.tabs, swHide)
	}
	call(pPrintWindow, wnd.main, s.dc, pwClientOnly|pwRenderFullContent)
	if tabs {
		call(pShowWindow, wnd.tabs, swShow)
	}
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

// slidePage slides the page from the picture before (from) to the page as it
// is drawn now, the way of way (model.Slide); in one column the parts and the
// page in turn, side by side the page alone.
func slidePage(way int, from shot) {
	endSlide()
	call(pRedrawWindow, wnd.main, 0, 0, rdwInvalidate|rdwUpdateNow|rdwAllChildren) // the new page drawn, to be shot
	w, h := clientSize(wnd.main)
	_, barH := clientSize(wnd.bar)
	x, y, cw, ch := 0, barH, w, h-barH
	if !nav.way.Alone() {
		var r rect
		var o point
		call(pGetWindowRect, wnd.pane, ptr(&r))
		call(pClientToScreen, wnd.main, ptr(&o))
		x, y, cw, ch = int(r.Left-o.X), int(r.Top-o.Y), int(r.Right-r.Left), int(r.Bottom-r.Top)
	}
	if cw <= 0 || ch <= 0 {
		from.free()
		return
	}
	sliding.from, sliding.to, sliding.way = from, pageShot(), way
	sliding.x, sliding.y, sliding.cw, sliding.ch, sliding.began = x, y, cw, ch, time.Now()
	sliding.w = create(0, "SayPane", "", wsChild|wsVisible|wsClipSiblings, x, y, cw, ch, wnd.main)
	handlers[sliding.w] = slideProc
	call(pSetWindowPos, sliding.w, 0, 0, 0, 0, 0, swpNoMove|swpNoSize) // over the page's windows
	if nav.way.Alone() {
		call(pSetWindowPos, wnd.tabs, 0, 0, 0, 0, 0, swpNoMove|swpNoSize) // the floating tabs over it still
	}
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
}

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
	if sliding.way > 0 {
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

// slideOf is how the page goes from the one drawn last to s (model.Slide),
// s kept as the last.
func slideOf(s model.Shown) int {
	way := model.Slide(wnd.was, s)
	wnd.was = s
	return way
}
