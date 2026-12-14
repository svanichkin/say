//go:build windows

package win

import (
	"unsafe"

	"github.com/svanichkin/say/desk/model"
)

// The window's place is one for both looks' windows, kept by Say's own
// (Options.Place, SetPlace: its content's rectangle from its screen's top
// left, in 96ths of an inch): put there as it is shown, told as it is moved,
// resized or hidden.

var moving bool // the user moves or resizes it: told at the end

type monitorInfo struct {
	size       uint32
	all, works rect
	flags      uint32
}

func screenOf(w hwnd) rect {
	const nearest = 2
	m := monitorInfo{}
	m.size = uint32(unsafe.Sizeof(m))
	call(pGetMonitorInfo, call(pMonitorFromWindow, w, nearest), ptr(&m))
	return m.all
}

// insideOf is the window's content on the screen, and its whole.
func insideOf(w hwnd) (in, all rect) {
	call(pGetWindowRect, w, ptr(&all))
	var at point
	call(pClientToScreen, w, ptr(&at))
	cw, ch := clientSize(w)
	return rect{at.X, at.Y, at.X + int32(cw), at.Y + int32(ch)}, all
}

// takePlace puts the window, about to be shown, where Say's is kept.
func takePlace() {
	if wnd.o.Place == nil {
		return
	}
	p, ok := wnd.o.Place()
	if !ok {
		return
	}
	if call(pIsZoomed, wnd.main) != 0 {
		if p.Max {
			return
		}
		call(pShowWindow, wnd.main, swRestore)
	}
	in, all := insideOf(wnd.main)
	screen := screenOf(wnd.main)
	to := rect{Left: screen.Left + int32(px(p.X, wnd.dpi)), Top: screen.Top + int32(px(p.Y, wnd.dpi))}
	to.Right, to.Bottom = to.Left+int32(px(p.W, wnd.dpi)), to.Top+int32(px(p.H, wnd.dpi))
	if call(pMonitorFromRect, ptr(&to), 0) != 0 { // not a screen no longer there
		to.Left -= in.Left - all.Left
		to.Top -= in.Top - all.Top
		to.Right += all.Right - in.Right
		to.Bottom += all.Bottom - in.Bottom
		call(pMoveWindow, wnd.main, uintptr(to.Left), uintptr(to.Top), uintptr(to.Right-to.Left), uintptr(to.Bottom-to.Top), 1)
	}
	if p.Max {
		call(pShowWindow, wnd.main, swMaximize)
	}
}

// tellPlace keeps where the window is now; filling the screen, that it does.
func tellPlace() {
	if wnd.o.SetPlace == nil || (!wnd.shown && grid.child == 0) || moving || call(pIsIconic, wnd.main) != 0 {
		return
	}
	if call(pIsZoomed, wnd.main) != 0 {
		p := model.Place{X: 100, Y: 80, W: 900, H: 640}
		if wnd.o.Place != nil {
			if was, ok := wnd.o.Place(); ok {
				p = was
			}
		}
		p.Max = true
		wnd.o.SetPlace(p)
		return
	}
	in, _ := insideOf(wnd.main)
	screen := screenOf(wnd.main)
	points := func(n int32) int { return (int(n)*96 + int(wnd.dpi)/2) / int(wnd.dpi) }
	wnd.o.SetPlace(model.Place{X: points(in.Left - screen.Left), Y: points(in.Top - screen.Top), W: points(in.Right - in.Left), H: points(in.Bottom - in.Top)})
}
