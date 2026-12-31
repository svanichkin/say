//go:build windows

package win

import (
	"github.com/svanichkin/say/desk/paint"
	"image"
	"syscall"
	"unsafe"

	"github.com/svanichkin/saycore/api"
)

// People's faces are drawn by paint (face.go), their letters by Windows here.

func init() {
	paint.Mark = func(img *image.RGBA, initials string, letters, figure int) {
		mark, font := initials, uintptr(0)
		if mark != "" {
			font = faceFont(letters, false)
		} else {
			mark, font = "\uE77B", faceFont(figure, true) // Contact
		}
		c := paint.FaceColour
		lettered(img, mark, font, uint32(c.R)|uint32(c.G)<<8|uint32(c.B)<<16)
		call(pDeleteObject, font)
	}
}

// cardFace is a's picture on their card, to be drawn with the effects.
func cardFace(a *api.Avatar) portrayed {
	img, round := paint.CardFace(a, px(paint.PictureSide, wnd.dpi))
	return portrayed{img: img, face: paint.FaceOf(a), round: round}
}

// lettered fills img with the colour behind, mark white in its middle.
func lettered(img *image.RGBA, mark string, font uintptr, behind uint32) {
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
	call(pFillRect, dc, ptr(&all), brushOf(behind))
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
