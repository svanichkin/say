//go:build darwin && !ios

// Package mac is the desk's macOS: Say's icon in the menu bar, the panel
// under it showing a column of rows AppKit draws (the system skin), the
// Dock icon only while the window is on the screen. What the user does
// there is handed, in order, to the handlers set (Handle).
package mac

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework QuartzCore -framework UniformTypeIdentifiers
#include <stdlib.h>
void deskSetIcon(const void *png, int n);
void deskTray(int on);
void deskPanelHide(void);
void deskListShow(const char *json, const void *pix, int pw, int ph, int place);
void deskChooseFile(const char *kind);
void deskShare(const char *path);
void deskOpenPanel(void);
extern int deskSharing;
*/
import "C"

import (
	"github.com/svanichkin/say/look"
	"image"
	"sync"
	"unsafe"
)

// Handlers is what the user does: the icon clicked (scale: the screen's
// device pixels a point; room: the points from under it to the screen's
// bottom); in the panel, the mouse on row i of its column (Row; -1:
// none), a key (its macOS code and the text it types), a field (row i)
// typed in and left (done: with Return), text pasted (Cmd+V), a click
// outside it.
type Handlers struct {
	Icon    func(scale, room float64)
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

var chosen struct {
	sync.Mutex
	done func(path string)
}

// ChooseFile shows the system's chooser of files of a kind ("image": a
// picture, given as JPEG, PNG or GIF: another kind, HEIC, made a JPEG of
// its own) and gives the path chosen to done (not called: none chosen).
func ChooseFile(kind string, done func(path string)) {
	chosen.Lock()
	chosen.done = done
	chosen.Unlock()
	ck := C.CString(kind)
	defer C.free(unsafe.Pointer(ck))
	C.deskChooseFile(ck)
}

// Share offers the file at path, or a link (https://…), to the system's
// sharing from the tray's panel (AirDrop, Messages, Mail); the panel stays
// open meanwhile.
func Share(path string) {
	cp := C.CString(path)
	defer C.free(unsafe.Pointer(cp))
	C.deskShare(cp)
}

// opened is what a say: link or a card's file opened in Say goes to
// (OnOpen); those that come before it is given wait.
var opened struct {
	sync.Mutex
	f      func(s string, file bool)
	waited []openedItem
}

type openedItem struct {
	s    string
	file bool
}

// OnOpen gives f the say: links (file false) and the cards' files (true,
// their paths) the system opens in Say, those that came before too.
func OnOpen(f func(s string, file bool)) {
	opened.Lock()
	opened.f = f
	waited := opened.waited
	opened.waited = nil
	opened.Unlock()
	for _, o := range waited {
		go f(o.s, o.file)
	}
}

//export deskOpened
func deskOpened(s *C.char, file C.int) {
	o := openedItem{C.GoString(s), file != 0}
	opened.Lock()
	f := opened.f
	if f == nil {
		opened.waited = append(opened.waited, o)
	}
	opened.Unlock()
	if f != nil {
		go f(o.s, o.file)
	}
}

var again struct {
	sync.Mutex
	f func()
}

// OnAgain gives f Say opened again as it runs (its icon clicked in the Dock,
// in Finder): its window is to be shown.
func OnAgain(f func()) {
	again.Lock()
	again.f = f
	again.Unlock()
}

//export deskAgain
func deskAgain() {
	again.Lock()
	f := again.f
	again.Unlock()
	if f != nil {
		go f()
	}
}

// OpenPanel opens the tray's panel, as a click on its icon does.
func OpenPanel() { C.deskOpenPanel() }

//export deskChosen
func deskChosen(path *C.char) {
	p := C.GoString(path)
	chosen.Lock()
	done := chosen.done
	chosen.done = nil
	chosen.Unlock()
	if p != "" && done != nil {
		go done(p) // not the tray's queue: Say's window chooses too, with no tray
	}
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
	chosen.Lock()
	choosing := chosen.done != nil
	chosen.Unlock()
	if choosing || C.deskSharing != 0 { // the chooser's or the sharing's own window: the panel stays
		return
	}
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

//export deskEdgePixels
func deskEdgePixels(dst unsafe.Pointer, w, h, round C.int, edge *C.char) {
	look.EdgeOf(C.GoString(edge)).Mask(unsafe.Slice((*byte)(dst), 4*int(w)*int(h)), int(w), int(h), int(round), 0)
}

//export deskGlowPixels
func deskGlowPixels(dst unsafe.Pointer, w, h, margin, round C.int, edge *C.char, hue, power C.int) {
	look.EdgeOf(C.GoString(edge)).Glow(unsafe.Slice((*byte)(dst), 4*int(w)*int(h)), int(w), int(h), int(margin), int(round), int(hue), int(power), 0)
}

//export deskNoisePixels
func deskNoisePixels(pix unsafe.Pointer, w, h C.int) {
	img := &image.RGBA{Pix: unsafe.Slice((*byte)(pix), 4*int(w)*int(h)), Stride: 4 * int(w), Rect: image.Rect(0, 0, int(w), int(h))}
	copy(img.Pix, look.Noised(img, int(w), int(h), look.PictureShine().Noise).Pix)
}

//export deskSplitPixels
func deskSplitPixels(pix unsafe.Pointer, w, h, by, hue C.int) {
	look.Split(unsafe.Slice((*byte)(pix), 4*int(w)*int(h)), int(w), int(h), int(by), int(hue))
}
