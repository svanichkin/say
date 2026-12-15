//go:build ios

package surface

/*
#cgo LDFLAGS: -framework QuartzCore -framework CoreGraphics -framework Foundation
#include <stdint.h>
void layerShow(void *layer, void *contents, double x, double y, double w, double h, uintptr_t done);
void *layerImage(void *pix, int w, int h);
void layerRelease(void *c);
void *layerAt(uintptr_t address);
*/
import "C"

import (
	"image"
	"runtime/cgo"
	"unsafe"
)

// View is a view's layer on iOS that the classic look is shown on: a
// picture (an IOSurface drawn by EAGL, or pixels) laid at a place in it.
type View struct{ layer unsafe.Pointer }

// NewView is the view whose layer (a CALayer) is at layer, kept until
// Release.
func NewView(layer uintptr) View { return View{C.layerAt(C.uintptr_t(layer))} }

// Release lets the layer go.
func (l View) Release() {
	if l.layer != nil {
		C.layerRelease(l.layer)
	}
}

// Show lays the IOSurface surf (nil: the picture it has) at r, in points,
// on the main thread; then done (nil: nothing).
func (l View) Show(surf unsafe.Pointer, r [4]float64, done func()) {
	if l.layer == nil {
		if done != nil {
			done()
		}
		return
	}
	var h uintptr
	if done != nil {
		h = uintptr(cgo.NewHandle(done))
	}
	C.layerShow(l.layer, surf, C.double(r[0]), C.double(r[1]), C.double(r[2]), C.double(r[3]), C.uintptr_t(h))
}

// Paint lays img (the software's picture, opaque) at r, as Show.
func (l View) Paint(img *image.RGBA, r [4]float64, done func()) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	pix, _ := Pack(img, nil)
	c := C.layerImage(unsafe.Pointer(&pix[0]), C.int(w), C.int(h))
	l.Show(c, r, done)
	C.layerRelease(c)
}

//export goLayerShown
func goLayerShown(done C.uintptr_t) {
	h := cgo.Handle(done)
	f := h.Value().(func())
	h.Delete()
	f()
}
