//go:build darwin && !ios

// Package mac is the desk's macOS: Say's icon in the menu bar, the panel
// under it showing a picture (the classic skin) or a column of rows AppKit
// draws (the system skin), the Dock icon only while the window is on the screen. What
// the user does there is handed, in order, to the handlers set (Handle).
package mac

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework QuartzCore
#include <stdlib.h>
void deskSetIcon(const void *png, int n);
void deskTray(int on);
void deskPanelShow(const void *pix, int w, int h, double scale, int place);
void deskPanelHide(void);
void deskListShow(const char *json, const void *pix, int pw, int ph, int place);
*/
import "C"

import (
	"image"
	"sync"
	"unsafe"
)

// Handlers is what the user does: the icon clicked (scale: the screen's
// device pixels a point; room: the points from under it to the screen's
// bottom); in the panel, the mouse at a pixel of its
// picture (Mouse; the wheel's delta) or on row i of its column (Row; -1:
// none), a key (its macOS code and the text it types), a field (row i)
// typed in and left (done: with Return), text pasted (Cmd+V), a click
// outside it.
type Handlers struct {
	Icon    func(scale, room float64)
	Mouse   func(kind MouseKind, x, y, delta int)
	Row     func(kind MouseKind, i int)
	Key     func(code int, text string)
	Field   func(i int, value string, done bool)
	Paste   func(text string)
	Outside func()
}

// MouseKind is what the mouse did.
type MouseKind int

const (
	MouseMove MouseKind = iota
	MouseDown
	MouseRight
	MouseScroll
)

var (
	mu       sync.Mutex
	handlers Handlers
	queue    = make(chan func(), 256)
	once     sync.Once
)

// Handle sets what is told what the user does.
func Handle(h Handlers) {
	mu.Lock()
	handlers = h
	mu.Unlock()
	once.Do(func() {
		go func() {
			for f := range queue {
				f()
			}
		}()
	})
}

func current() Handlers {
	mu.Lock()
	defer mu.Unlock()
	return handlers
}

// later hands f to the goroutine that does what the user did, in order;
// the main thread never waits for Go.
func later(f func()) {
	select {
	case queue <- f:
	default: // too much at once: dropped
	}
}

// SetIcon gives the icon its picture (a PNG, 36 pixels: 18 points at 2x).
func SetIcon(png []byte) {
	if len(png) > 0 {
		C.deskSetIcon(unsafe.Pointer(&png[0]), C.int(len(png)))
	}
}

// Tray puts Say's icon in the menu bar, the Dock's only while the window is
// on the screen (on), or takes it away, the Dock's back.
func Tray(on bool) {
	C.deskTray(cbool(on))
}

// ShowPanel shows img (premultiplied) under the icon, scale pixels a
// point: placed afresh when place, or kept where it is (its top middle).
func ShowPanel(img *image.RGBA, scale float64, place bool) {
	b := img.Bounds()
	if b.Empty() {
		return
	}
	C.deskPanelShow(unsafe.Pointer(&img.Pix[0]), C.int(b.Dx()), C.int(b.Dy()), C.double(scale), cbool(place))
}

// HidePanel takes the panel away.
func HidePanel() { C.deskPanelHide() }

// ShowList shows a column of rows (JSON: the system skin's) under the
// icon, our video over it when the column wants it (pic: its frame, RGBA;
// nil: none yet): placed afresh when place, or kept where it is.
func ShowList(js string, pic *image.RGBA, place bool) {
	cs := C.CString(js)
	defer C.free(unsafe.Pointer(cs))
	var p unsafe.Pointer
	w, h := 0, 0
	if pic != nil && !pic.Bounds().Empty() {
		p, w, h = unsafe.Pointer(&pic.Pix[0]), pic.Bounds().Dx(), pic.Bounds().Dy()
	}
	C.deskListShow(cs, p, C.int(w), C.int(h), cbool(place))
}

func cbool(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

//export deskIconClick
func deskIconClick(scale, room C.double) {
	s, r := float64(scale), float64(room)
	later(func() {
		if h := current(); h.Icon != nil {
			h.Icon(s, r)
		}
	})
}

//export deskMouse
func deskMouse(kind, x, y, delta C.int) {
	k, px, py, d := MouseKind(kind), int(x), int(y), int(delta)
	later(func() {
		if h := current(); h.Mouse != nil {
			h.Mouse(k, px, py, d)
		}
	})
}

//export deskKey
func deskKey(code C.int, text *C.char) {
	c, s := int(code), C.GoString(text)
	later(func() {
		if h := current(); h.Key != nil {
			h.Key(c, s)
		}
	})
}

//export deskPaste
func deskPaste(text *C.char) {
	s := C.GoString(text)
	later(func() {
		if h := current(); h.Paste != nil {
			h.Paste(s)
		}
	})
}

//export deskOutside
func deskOutside() {
	later(func() {
		if h := current(); h.Outside != nil {
			h.Outside()
		}
	})
}

//export deskRow
func deskRow(kind, i C.int) {
	k, n := MouseKind(kind), int(i)
	later(func() {
		if h := current(); h.Row != nil {
			h.Row(k, n)
		}
	})
}

//export deskField
func deskField(i C.int, value *C.char, done C.int) {
	n, v, d := int(i), C.GoString(value), done != 0
	later(func() {
		if h := current(); h.Field != nil {
			h.Field(n, v, d)
		}
	})
}
