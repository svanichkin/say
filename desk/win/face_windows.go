//go:build windows

package win

import (
	"image"
	"math"
	"syscall"
	"unsafe"

	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/photo"
	"github.com/svanichkin/saycore/api"
)

// People's faces as the Mac's system look shows them (AvatarView,
// PictureView, Portrait): the card's picture, else their initials on grey,
// else (none known) a figure; in the shape people are shown in (Settings →
// Face shape, look.FaceShape: its sides' ratio, its corners' roundness of
// 100), until one is chosen each place's own: a circle.

const cFace = 0xCCC7C7 // the Mac's grey3 (#C7C7CC)

// rowFace is a row's face: as tall as side, as wide as the shape has it.
func rowFace(a *api.Avatar, side int) (*image.RGBA, int, int) {
	ratio, round := look.FaceShape(1, 100)
	w, h := side, int(float64(side)/ratio)
	return faceOf(a, w, h, round, false), w, h
}

// cardFace is a card's picture: side wide, as tall as the shape has it.
func cardFace(a *api.Avatar, side int) *image.RGBA {
	ratio, round := look.FaceShape(1, 100)
	return faceOf(a, side, int(float64(side)/ratio), round, false)
}

// portrait is the face of who a call is with: as large as size whatever its
// shape (the Mac's Portrait); no one: the figure.
func portrait(a *api.Avatar, size int) *image.RGBA {
	k := portraitKey{size: size, shape: faceNow()}
	if a != nil {
		k.a = *a
	}
	if img, ok := portraits[k]; ok {
		return img // drawn with each frame of the snow: made once
	}
	ratio, round := look.FaceShape(1, 100)
	q := math.Sqrt(ratio)
	img := faceOf(a, int(float64(size)*q), int(float64(size)/q), round, true)
	if len(portraits) >= 16 {
		clear(portraits)
	}
	portraits[k] = img
	return img
}

type portraitKey struct {
	a     api.Avatar
	size  int
	shape [2]int
}

var portraits = map[portraitKey]*image.RGBA{} // the UI thread's

// faceOf is a's face w x h, its corners round (of 100: half the shorter
// side), outside them clear; figure: with no initials, the figure.
func faceOf(a *api.Avatar, w, h, round int, figure bool) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if p := photo.Of(a, w, h); p != nil {
		b := p.Bounds()
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				r, g, bl, _ := p.At(b.Min.X+x, b.Min.Y+y).RGBA()
				o := img.PixOffset(x, y)
				img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = byte(r>>8), byte(g>>8), byte(bl>>8), 0xff
			}
		}
	} else {
		mark, font := "", uintptr(0)
		switch {
		case a != nil && a.Initials != "":
			mark, font = a.Initials, faceFont(min(w, h)*2/5, false)
		case figure:
			mark, font = "", faceFont(min(w, h)*9/20, true) // Contact
		}
		lettered(img, mark, font)
		if font != 0 {
			call(pDeleteObject, font)
		}
	}
	cut(img, round)
	return img
}

// lettered fills img with the faces' grey, mark white in its middle.
func lettered(img *image.RGBA, mark string, font uintptr) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	bi := bitmapInfoHeader{Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	bmp := call(pCreateDIBSection, 0, ptr(&bi), 0, ptr(&bits), 0, 0)
	if bmp == 0 || bits == nil {
		return
	}
	dc := call(pCreateCompatibleDC, 0)
	old := call(pSelectObject, dc, bmp)
	all := rect{0, 0, int32(w), int32(h)}
	call(pFillRect, dc, ptr(&all), brushOf(cFace))
	if mark != "" && font != 0 {
		call(pSelectObject, dc, font)
		call(pSetBkMode, dc, transparent)
		call(pSetTextColor, dc, cWhite)
		call(pDrawText, dc, uintptr(unsafe.Pointer(utf16(mark))), ^uintptr(0), ptr(&all), dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)
	}
	call(pGdiFlush)
	px := unsafe.Slice((*byte)(bits), w*h*4)
	for i := 0; i < w*h; i++ { // BGR to RGB, opaque
		img.Pix[i*4], img.Pix[i*4+1], img.Pix[i*4+2], img.Pix[i*4+3] = px[i*4+2], px[i*4+1], px[i*4], 0xff
	}
	call(pSelectObject, dc, old)
	call(pDeleteDC, dc)
	call(pDeleteObject, bmp)
}

// faceFont is the initials' font (Segoe UI, semibold), or the figure's
// (the icons'), px tall.
func faceFont(px int, icons bool) uintptr {
	var lf logFont
	lf.Height = -int32(px)
	lf.Weight = 600
	lf.Quality = 5 // ClearType
	name := "Segoe UI"
	if icons {
		name = "Segoe Fluent Icons"
		if !hasFluentIcons() {
			name = "Segoe MDL2 Assets"
		}
		lf.Weight = 400
	}
	copy(lf.FaceName[:], syscall.StringToUTF16(name))
	return call(pCreateFontIndirect, ptr(&lf))
}

// cut clears img outside a rectangle with round corners (round of 100: half
// the shorter side), its edge smoothed.
func cut(img *image.RGBA, round int) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	r := float64(min(w, h)) / 2 * float64(max(0, min(round, 100))) / 100
	ri := int(math.Ceil(r)) + 1 // the corners' squares: the rest is inside
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if (x >= ri && x < w-ri) || (y >= ri && y < h-ri) {
				continue
			}
			px, py := float64(x)+0.5, float64(y)+0.5
			cx := math.Max(r, math.Min(px, float64(w)-r)) // the nearest corner's middle
			cy := math.Max(r, math.Min(py, float64(h)-r))
			d := math.Hypot(px-cx, py-cy) - r // past the edge by
			if d <= -0.5 {
				continue
			}
			o := img.PixOffset(x, y)
			cover := math.Max(0, math.Min(1, 0.5-d))
			img.Pix[o+3] = byte(float64(img.Pix[o+3]) * cover)
		}
	}
}

// flat is img over the colour c (for a picture drawn without its alpha).
func flat(img *image.RGBA, c uint32) *image.RGBA {
	br, bg, bb := int(c&0xff), int(c>>8&0xff), int(c>>16&0xff)
	out := image.NewRGBA(img.Bounds())
	for i := 0; i < len(img.Pix); i += 4 {
		a := int(img.Pix[i+3])
		out.Pix[i] = byte((int(img.Pix[i])*a + br*(255-a)) / 255)
		out.Pix[i+1] = byte((int(img.Pix[i+1])*a + bg*(255-a)) / 255)
		out.Pix[i+2] = byte((int(img.Pix[i+2])*a + bb*(255-a)) / 255)
		out.Pix[i+3] = 0xff
	}
	return out
}

// faceNow is the shape faces are drawn in now: kept with what was drawn,
// so a face is drawn again when the shape is changed.
func faceNow() [2]int {
	ratio, round := look.FaceShape(1, 100)
	return [2]int{int(ratio * 1000), round}
}

// over draws src (its alpha straight) on dst with its top left at x, y.
func over(dst, src *image.RGBA, x, y int) {
	b := src.Bounds()
	for sy := 0; sy < b.Dy(); sy++ {
		for sx := 0; sx < b.Dx(); sx++ {
			dx, dy := x+sx, y+sy
			if !(image.Point{dx, dy}.In(dst.Bounds())) {
				continue
			}
			s, d := src.PixOffset(sx, sy), dst.PixOffset(dx, dy)
			a := int(src.Pix[s+3])
			for k := 0; k < 3; k++ {
				dst.Pix[d+k] = byte((int(src.Pix[s+k])*a + int(dst.Pix[d+k])*(255-a)) / 255)
			}
			dst.Pix[d+3] = 0xff
		}
	}
}
