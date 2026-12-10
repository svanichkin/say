//go:build windows

package win

import (
	"image"
	"unsafe"

	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/api"
)

// Our video over a column opened from an item with Camera (ghost mode's
// Appearance, Face shape), as the Mac's OwnVideo: the model's frames
// (model.Menu.Picture), filling the shape people are shown in, as wide as a
// card's picture; whole (a picture is taken from it): the camera's middle
// square. Until a shape is chosen, or whole: the cards' round corners. No
// frames (no camera, or not yet): the core's snow (api.Noise), moving, as
// the Mac's Snow.
var own struct {
	view  hwnd
	whole bool
}

// showOwn shows our video over the column (whole: its middle square), or
// hides it.
func showOwn(on, whole bool) {
	if on && own.view == 0 {
		own.view = create(0, "SayPane", "", wsChild, 0, 0, 0, 0, wnd.pane)
		handlers[own.view] = func(m uint32, _, _ uintptr) (uintptr, bool) {
			switch m {
			case wmPaint:
				paintOwn()
				return 0, true
			case wmEraseBkgnd:
				return 1, true // all of it painted
			case wmTimer: // the snow moves while no frame comes
				if _, _, _, _, ok := wnd.m.Picture(); !ok {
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
	call(pShowWindow, own.view, uintptr(b2i(on, swShow, swHide)))
	if on {
		call(pSetTimer, own.view, 1, 1000/snowRate, 0)
		call(pInvalidateRect, own.view, 0, 0)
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
	w = px(240, wnd.dpi)
	return w, int(float64(w) / ratio)
}

func paintOwn() {
	var ps paintStruct
	dc := call(pBeginPaint, own.view, ptr(&ps))
	defer call(pEndPaint, own.view, ptr(&ps))
	w, h := ownSize()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fw, fh, rgba, _, ok := wnd.m.Picture()
	if ok && fw > 0 && fh > 0 && len(rgba) >= fw*fh*4 {
		fill(img, rgba, fw, fh)
	} else if snow := api.Noise(api.VideoWidth, api.VideoHeight); len(snow) >= api.VideoWidth*api.VideoHeight*4 {
		fill(img, snow, api.VideoWidth, api.VideoHeight)
	}
	_, round := look.FaceShape(1, -1)
	if round < 0 || own.whole { // the cards' corners
		round = px(8, wnd.dpi) * 200 / max(1, min(w, h))
	}
	cut(img, round)
	img = flat(img, cPage)
	px := make([]byte, w*h*4)
	for i := 0; i < w*h; i++ {
		px[i*4], px[i*4+1], px[i*4+2], px[i*4+3] = img.Pix[i*4+2], img.Pix[i*4+1], img.Pix[i*4], 0
	}
	bi := bitmapInfoHeader{Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	call(pStretchDIBits, dc, 0, 0, uintptr(w), uintptr(h), 0, 0, uintptr(w), uintptr(h),
		ptr(&px[0]), ptr(&bi), 0, srcCopy)
}

const snowRate = 30 // the snow's frames a second

// fill fills img with the picture rgba (fw x fh), its middle kept, each
// pixel the nearest (the snow's grain stays sharp, as the Mac's).
func fill(img *image.RGBA, rgba []byte, fw, fh int) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	sw, sh := fw, fw*h/w
	if sh > fh {
		sw, sh = fh*w/h, fh
	}
	x0, y0 := (fw-sw)/2, (fh-sh)/2
	for y := 0; y < h; y++ {
		sy := y0 + y*sh/h
		for x := 0; x < w; x++ {
			s := (sy*fw + x0 + x*sw/w) * 4
			o := (y*w + x) * 4
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = rgba[s], rgba[s+1], rgba[s+2], 0xff
		}
	}
}
