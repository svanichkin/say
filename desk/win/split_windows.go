package win

import "github.com/svanichkin/say/desk/model"

// split is the parts' column's edge (a wide window): dragged, the column
// wider or narrower (model.Side), as the Mac's; its width kept once let go.
var split struct {
	w        hwnd
	side     int // the column's width, points
	dragging bool
}

const splitWide = 5 // points: the edge's strip, the column's last

func makeSplit() {
	kept := 0
	if wnd.o.Side != nil {
		kept = wnd.o.Side()
	}
	split.side = model.Side(kept)
	split.w = create(0, "SaySplit", "", wsChild|wsClipSiblings, 0, 0, 0, 0, wnd.main)
	handlers[split.w] = splitProc
}

// placeSplit puts the edge at the column's right, over it (navW: the
// column's width, pixels; none: no edge).
func placeSplit(navW, barH, h int) {
	if navW <= 0 {
		call(pShowWindow, split.w, swHide)
		return
	}
	edge := px(splitWide, wnd.dpi)
	move(split.w, navW-edge, barH, edge, max(1, h-barH))
	call(pSetWindowPos, split.w, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpShowWindow) // over the list
}

func splitProc(m uint32, wp, lp uintptr) (uintptr, bool) {
	switch m {
	case wmEraseBkgnd: // the column's own ground
		var all rect
		call(pGetClientRect, split.w, ptr(&all))
		surface(wp, split.w, all)
		return 1, true
	case wmLButtonDown:
		split.dragging = true
		call(pSetCapture, split.w)
		return 0, true
	case wmMouseMove:
		if split.dragging {
			var p point
			call(pGetCursorPos, ptr(&p))
			call(pScreenToClient, wnd.main, ptr(&p))
			if side := model.Side(int(p.X) * 96 / int(wnd.dpi)); side != split.side {
				split.side = side
				layout()
			}
		}
		return 0, true
	case wmLButtonUp, wmCaptureChanged:
		if !split.dragging {
			return 0, true
		}
		split.dragging = false
		if m == wmLButtonUp {
			call(pReleaseCapture)
		}
		if wnd.o.SetSide != nil {
			wnd.o.SetSide(split.side)
		}
		return 0, true
	}
	return 0, false
}
