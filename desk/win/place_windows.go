//go:build windows

package win

import "unsafe"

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

// free: the window is as large as the user has it, not filling the screen or minimized.
func free(w hwnd) bool { return call(pIsZoomed, w) == 0 && call(pIsIconic, w) == 0 }

// takePlace puts the window, about to be shown, where Say's is kept.
func takePlace() {
	if wnd.o.Place == nil || !free(wnd.main) {
		return
	}
	x, y, w, h, ok := wnd.o.Place()
	if !ok {
		return
	}
	in, all := insideOf(wnd.main)
	screen := screenOf(wnd.main)
	to := rect{Left: screen.Left + int32(px(x, wnd.dpi)), Top: screen.Top + int32(px(y, wnd.dpi))}
	to.Right, to.Bottom = to.Left+int32(px(w, wnd.dpi)), to.Top+int32(px(h, wnd.dpi))
	if call(pMonitorFromRect, ptr(&to), 0) == 0 { // a screen no longer there
		return
	}
	to.Left -= in.Left - all.Left
	to.Top -= in.Top - all.Top
	to.Right += all.Right - in.Right
	to.Bottom += all.Bottom - in.Bottom
	call(pMoveWindow, wnd.main, uintptr(to.Left), uintptr(to.Top), uintptr(to.Right-to.Left), uintptr(to.Bottom-to.Top), 1)
}

// tellPlace keeps where the window is now.
func tellPlace() {
	if wnd.o.SetPlace == nil || !wnd.shown || moving || !free(wnd.main) {
		return
	}
	in, _ := insideOf(wnd.main)
	screen := screenOf(wnd.main)
	points := func(n int32) int { return (int(n)*96 + int(wnd.dpi)/2) / int(wnd.dpi) }
	wnd.o.SetPlace(points(in.Left-screen.Left), points(in.Top-screen.Top), points(in.Right-in.Left), points(in.Bottom-in.Top))
}
