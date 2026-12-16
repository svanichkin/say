//go:build ((linux && !android) || freebsd || netbsd) && cgo

// Package gtk is the desk's system look on Linux: Say's window of GNOME's own
// controls (GTK 4, libadwaita), drawing the menu's and the call's models
// (desk/model) laid out as the Mac's and Windows' (desk/apple, desk/win): the
// first column as tabs in the header bar, the tab's parts in a sidebar, the
// part chosen as a page of boxed lists. Both views share the GTK window and its main loop.
package gtk

/*
#cgo pkg-config: gtk4 libadwaita-1 x11
#cgo LDFLAGS: -lm
#include <stdlib.h>
#include "say_gtk.h"
*/
import "C"

import (
	"crypto/sha256"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"
)

type widget = *C.GtkWidget

var (
	start   sync.Once
	queueMu sync.Mutex
	queue   []func()
	app     *C.AdwApplication
	alone   bool // no display to show a window on: there is none

	handlers = map[uintptr]func(a, b *C.GValue) bool{} // the signals', by id; the loop's thread's
	lastID   uintptr
	garbage  []unsafe.Pointer // C strings given to GTK, freed as the loop is back
)

// do runs f on the window's thread (started the first time), after what
// was asked before it.
func do(f func()) {
	queueMu.Lock()
	queue = append(queue, f)
	queueMu.Unlock()
	start.Do(func() {
		ready := make(chan struct{})
		go loop(ready)
		<-ready
	})
	if !alone {
		C.say_idle()
	}
}

func loop(ready chan struct{}) {
	runtime.LockOSThread()
	if C.gtk_init_check() == 0 {
		alone = true
		close(ready)
		return
	}
	C.adw_init()
	app = C.adw_application_new(str(appID), C.G_APPLICATION_HANDLES_OPEN)
	gapp := (*C.GApplication)(unsafe.Pointer(app))
	connect(unsafe.Pointer(app), "activate", again)
	C.say_connect(C.gpointer(unsafe.Pointer(app)), str("open"), handler(func(files, n *C.GValue) bool {
		if u := C.say_opened_uri(files, n); u != nil {
			link := C.GoString(u)
			C.g_free(C.gpointer(u))
			linkOpened(link)
		}
		return false
	}))
	C.g_application_register(gapp, nil, nil)
	C.g_application_hold(gapp) // Say goes on with its window hidden
	close(ready)
	C.g_application_run(gapp, 0, nil)
}

// Reopen shows the window of Say running already with the configuration at
// path, or gives it link (a say: link) to open (false: none runs).
func Reopen(path, link string) bool {
	appID = idOf(path)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	a := C.g_application_new(str(appID), C.G_APPLICATION_HANDLES_OPEN)
	defer C.g_object_unref(C.gpointer(a))
	if C.g_application_register(a, nil, nil) == 0 || C.g_application_get_is_remote(a) == 0 {
		return false
	}
	if link != "" {
		C.say_open_remote(a, str(link))
	} else {
		C.g_application_activate(a)
	}
	C.g_dbus_connection_flush_sync(C.g_application_get_dbus_connection(a), nil, nil)
	return true
}

var appID = baseID

// baseID is Say's name on the session's bus, its launcher's
// (packaging/linux); another configuration's Say has its own.
const baseID = "io.github.svanichkin.say"

func idOf(path string) string {
	dir, err := os.UserConfigDir()
	if path == "" || err == nil && filepath.Clean(path) == filepath.Join(dir, "say", "config.json") {
		return baseID
	}
	return fmt.Sprintf("%s.p%x", baseID, sha256.Sum256([]byte(filepath.Clean(path))))[:len(baseID)+14]
}

// again: Say started again as it runs: its window, in the look in use.
func again() {
	if f := win.again; f != nil {
		go f()
	}
}

// OnAgain gives f Say started again as it runs.
func OnAgain(f func()) { do(func() { win.again = f }) }

//export sayRun
func sayRun() {
	queueMu.Lock()
	q := queue
	queue = nil
	queueMu.Unlock()
	for _, f := range q {
		f()
	}
	sweep()
}

//export saySignal
func saySignal(id C.uintptr_t, a, b *C.GValue) C.gboolean {
	f := handlers[uintptr(id)]
	if f != nil && f(a, b) {
		return 1
	}
	return 0
}

//export sayForget
func sayForget(id C.uintptr_t) { delete(handlers, uintptr(id)) }

//export sayChosen
func sayChosen(id C.uintptr_t, path *C.char) {
	f := choosers[uintptr(id)]
	delete(choosers, uintptr(id))
	if path != nil && f != nil {
		go f(C.GoString(path))
	}
}

var choosers = map[uintptr]func(string){}

//export sayAnswered
func sayAnswered(id C.uintptr_t, yes C.gboolean) {
	f := asks[uintptr(id)]
	delete(asks, uintptr(id))
	if yes != 0 && f != nil {
		f()
		Changed()
	}
}

var asks = map[uintptr]func(){} // the questions asked (say_ask), what a yes does

// handler is f's id for a signal.
func handler(f func(a, b *C.GValue) bool) C.uintptr_t {
	lastID++
	handlers[lastID] = f
	return C.uintptr_t(lastID)
}

func plain(f func()) func(a, b *C.GValue) bool {
	return func(_, _ *C.GValue) bool { f(); return false }
}

// connect has f done at object's signal.
func connect(object unsafe.Pointer, signal string, f func()) {
	C.say_connect(C.gpointer(object), str(signal), handler(plain(f)))
}

// every has f done each ms milliseconds, until it says false.
func every(ms int, f func() bool) {
	C.say_timeout(C.guint(ms), handler(func(_, _ *C.GValue) bool { return f() }))
}

// str is s for a call of GTK's (it keeps a copy).
func str(s string) *C.char {
	p := C.CString(s)
	garbage = append(garbage, unsafe.Pointer(p))
	return p
}

func sweep() {
	for _, p := range garbage {
		C.free(p)
	}
	garbage = garbage[:0]
}

// textureOf is img (its alpha multiplied in) for GTK to draw; to be let go.
func textureOf(img *image.RGBA) *C.GdkTexture {
	if len(img.Pix) == 0 {
		return nil
	}
	return C.say_texture(unsafe.Pointer(&img.Pix[0]), C.int(img.Rect.Dx()), C.int(img.Rect.Dy()))
}

// picture has w (a GtkPicture) show img.
func picture(w widget, img *image.RGBA) {
	t := textureOf(img)
	C.gtk_picture_set_paintable((*C.GtkPicture)(unsafe.Pointer(w)), (*C.GdkPaintable)(unsafe.Pointer(t)))
	if t != nil {
		C.g_object_unref(C.gpointer(t))
	}
}

func b2c(b bool) C.gboolean {
	if b {
		return 1
	}
	return 0
}
