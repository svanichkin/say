//go:build windows

package win

import (
	"github.com/svanichkin/say/desk/paint"
	"image"

	"github.com/svanichkin/say/look"
)

// Our video over a column opened from an item with Camera (ghost mode's
// Appearance, Face shape), as the Mac's OwnVideo: the model's frames
// (model.Menu.Picture), filling the shape people are shown in, as wide as a
// card's picture; whole (a picture is taken from it): the camera's middle
// square. Until a shape is chosen, or whole: the cards' round corners. No
// frames (no camera, or not yet): the core's snow (api.Noise), moving, as
// the Mac's Snow.
var own struct {
	view            hwnd
	on, whole, snow bool
}

// showOwn shows our video over the column (whole: its middle square), or
// hides it.
func showOwn(on, whole bool) {
	if on && own.view == 0 {
		own.view = create(0, "SayPane", "", wsChild, 0, 0, 0, 0, wnd.pane)
		handlers[own.view] = func(m uint32, wp, _ uintptr) (uintptr, bool) {
			switch m {
			case wmPaint:
				var ps paintStruct
				paintOwn(call(pBeginPaint, own.view, ptr(&ps)))
				call(pEndPaint, own.view, ptr(&ps))
				return 0, true
			case wmPrintClient:
				paintOwn(wp)
				return 0, true
			case wmEraseBkgnd:
				return 1, true // all of it painted
			case wmTimer: // the snow moves while no frame comes
				if own.on && own.snow {
					call(pInvalidateRect, own.view, 0, 0)
				}
				return 0, true
			}
			return 0, false
		}
	}
	if own.view == 0 {
		return
	}
	own.whole = whole
	if own.on != on {
		own.on = on
		call(pShowWindow, own.view, uintptr(b2i(on, swShow, swHide)))
	}
	if on {
		call(pInvalidateRect, own.view, 0, 0)
	} else {
		snowing(false)
	}
}

// Camera frames request their own redraws. Only snow needs a timer.
func snowing(on bool) {
	if own.snow == on {
		return
	}
	own.snow = on
	if on {
		call(pSetTimer, own.view, 1, 1000/snowRate, 0)
	} else {
		call(pKillTimer, own.view, 1)
	}
}

// ownSize is our video's size in the window.
func ownSize() (w, h int) {
	ratio, _ := look.FaceShape(1, -1)
	if own.whole {
		ratio = 1
	}
	fw, fh := look.FaceIn(float64(px(paint.PictureSide, wnd.dpi)), ratio)
	return int(fw), int(fh)
}

func paintOwn(dc uintptr) {
	w, h := ownSize()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fw, fh, rgba, _, ok := wnd.m.Picture()
	ready := ok && fw > 0 && fh > 0 && len(rgba) >= fw*fh*4
	snowing(own.on && !ready)
	if ready {
		paint.Fill(img, rgba, fw, fh)
	} else {
		paint.Snow(img)
	}
	_, round := look.FaceShape(1, -1)
	if round < 0 || own.whole { // the cards' corners, no effects
		paint.Cut(img, px(8, wnd.dpi)*200/max(1, min(w, h)))
		img = paint.FlatOn(img, groundAt(own.view))
	} else {
		img = paint.Dressed(img, look.FaceNow(), round, shineRound(look.FaceNow()), groundAt(own.view))
	}
	drawImage(dc, img, 0, 0)
}

// ownRound is how much wider our video's window is than it, on each side.
func ownRound() int {
	if _, round := look.FaceShape(1, -1); round < 0 || own.whole {
		return 0
	}
	return shineRound(look.FaceNow())
}

const snowRate = 30 // the snow's frames a second
