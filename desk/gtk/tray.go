//go:build ((linux && !android) || freebsd || netbsd) && cgo

package gtk

/*
#include <stdlib.h>
#include "say_gtk.h"
void say_tray(const void *argb, int side, const char **words, int n);
*/
import "C"

import (
	"bytes"
	"image"
	"image/draw"
	_ "image/png"
	"unsafe"

	"github.com/svanichkin/say/desk/model"
)

// Say's icon in the panel (tray.c), on a desktop that has a place for
// it: a click shows Say's window in the look in use, its menu the program's
// own items.
var panel struct {
	open func()
	own  []model.Own
}

// Tray puts the icon (a PNG) there, or takes it away.
func Tray(on bool, png []byte, open func(), own []model.Own) {
	do(func() {
		if !on {
			C.say_tray(nil, 0, nil, 0)
			return
		}
		img, _, err := image.Decode(bytes.NewReader(png))
		if err != nil {
			return
		}
		panel.open, panel.own = open, own
		side := img.Bounds().Dx()
		rgba := image.NewNRGBA(image.Rect(0, 0, side, side))
		draw.Draw(rgba, rgba.Rect, img, img.Bounds().Min, draw.Src)
		argb := make([]byte, len(rgba.Pix))
		for i := 0; i < len(argb); i += 4 {
			argb[i], argb[i+1], argb[i+2], argb[i+3] = rgba.Pix[i+3], rgba.Pix[i], rgba.Pix[i+1], rgba.Pix[i+2]
		}
		words := C.malloc(C.size_t(len(own)+1) * C.size_t(unsafe.Sizeof(uintptr(0))))
		defer C.free(words)
		names := unsafe.Slice((**C.char)(words), len(own)+1)
		for i, o := range own {
			names[i] = str(o.Text)
		}
		C.say_tray(unsafe.Pointer(&argb[0]), C.int(side), &names[0], C.int(len(own)))
	})
}

//export sayTray
func sayTray(id C.int) {
	if id == 0 && panel.open != nil {
		go panel.open()
	} else if i := int(id) - 1; i >= 0 && i < len(panel.own) && panel.own[i].Do != nil {
		go panel.own[i].Do()
	}
}
