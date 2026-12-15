//go:build windows

// Package win is the desk's system look on Windows: Say's icon in the
// notification area and Say's window of the system's own controls (Win32,
// Common Controls 6: command links, check boxes, edit fields, track bars),
// drawing the menu's model (desk/model.Menu) as Windows' Settings app is
// laid out: the first column at the left, the column opened at the right.
// The window has its own thread and message loop, apart from Say's own
// window (Ebitengine's, on the main thread): Windows keeps a window's
// messages on the thread that made it.
package win

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Messages of our own.
const (
	wmRun  = wmApp + 1 // the queue has something to run on the window's thread
	wmTray = wmApp + 2 // the notification area's icon was clicked
)

var (
	start   sync.Once
	queueMu sync.Mutex
	queue   []func()
	runner  hwnd // a message-only window: the queue's and the icon's messages
	inst    uintptr
	proc    = syscall.NewCallback(wndProc)

	// handlers are our windows' own: by window, what it does with a message
	// (false: the default).
	handlers = map[hwnd]func(m uint32, wp, lp uintptr) (uintptr, bool){}
	dialog   hwnd // the window whose controls Tab and Enter go through
)

// do runs f on the window's thread (started the first time), after what
// was asked before it.
func do(f func()) {
	start.Do(func() {
		ready := make(chan struct{})
		go loop(ready)
		<-ready
	})
	queueMu.Lock()
	queue = append(queue, f)
	queueMu.Unlock()
	call(pPostMessage, runner, wmRun, 0, 0)
}

func loop(ready chan struct{}) {
	runtime.LockOSThread()
	inst = call(pGetModuleHandle, 0)
	icc := initCommonControlsEx{ICC: iccStandard}
	icc.Size = uint32(unsafe.Sizeof(icc))
	call(pInitCommonControlsEx, ptr(&icc))
	menusTheme()
	register("SayRunner", 0, idcArrow)
	register("SayWindow", colorWindow+1, idcArrow)
	register("SayPane", brushOf(theme.cPage), idcArrow) // Settings' grey page
	register("SaySplit", 0, idcSizeWE)                  // the parts' column's edge (split_windows.go)
	const hwndMessage = ^uintptr(2)                     // HWND_MESSAGE: -3
	runner = create(0, "SayRunner", "", 0, 0, 0, 0, 0, hwndMessage)
	handlers[runner] = runnerProc
	close(ready)
	var m msg
	for {
		if r := int32(call(pGetMessage, ptr(&m), 0, 0, 0)); r <= 0 {
			return
		}
		trackHover(m)
		if dialog != 0 && call(pIsDialogMessage, dialog, ptr(&m)) != 0 {
			continue
		}
		call(pTranslateMessage, ptr(&m))
		call(pDispatchMessage, ptr(&m))
	}
}

func runnerProc(m uint32, wp, lp uintptr) (uintptr, bool) {
	switch m {
	case wmRun:
		queueMu.Lock()
		q := queue
		queue = nil
		queueMu.Unlock()
		for _, f := range q {
			f()
		}
		return 0, true
	case wmTray:
		trayMessage(uint32(lp & 0xffff))
		return 0, true
	case wmCopyData:
		copied(lp)
		return 1, true
	}
	return 0, false
}

func register(name string, background, cursor uintptr) {
	wc := wndClassEx{
		WndProc:    proc,
		Instance:   inst,
		Cursor:     call(pLoadCursor, 0, cursor),
		Background: background,
		ClassName:  utf16(name),
		Icon:       call(pLoadIcon, inst, 1), // the program's own (rsrc: assets/icon/say.ico)
	}
	wc.Size = uint32(unsafe.Sizeof(wc))
	call(pRegisterClassEx, ptr(&wc))
}

// create makes a window (a control: its class, Windows' own) on this thread.
func create(exStyle uintptr, class, title string, style uintptr, x, y, w, h int, parent hwnd) hwnd {
	return call(pCreateWindowEx, exStyle, uintptr(unsafe.Pointer(utf16(class))), uintptr(unsafe.Pointer(utf16(title))),
		style, uintptr(x), uintptr(y), uintptr(w), uintptr(h), parent, 0, inst, 0)
}

// control makes a control of the class in parent, its id given, in the
// window's font.
func control(parent hwnd, class, title string, style uintptr, id int) hwnd {
	w := call(pCreateWindowEx, 0, uintptr(unsafe.Pointer(utf16(class))), uintptr(unsafe.Pointer(utf16(title))),
		wsChild|wsVisible|style, 0, 0, 0, 0, parent, uintptr(id), inst, 0)
	send(w, wmSetFont, fonts.text, 1)
	return w
}

func wndProc(w hwnd, m uint32, wp, lp uintptr) uintptr {
	if h := handlers[w]; h != nil {
		if r, ok := h(m, wp, lp); ok {
			return r
		}
	}
	if m == wmDestroy {
		delete(handlers, w)
	}
	return call(pDefWindowProc, w, uintptr(m), wp, lp)
}

// The window's fonts: Windows' own for messages (Segoe UI), its size for
// the window's screen; a heading's, larger and semibold; the icons'
// (Segoe Fluent Icons, Segoe MDL2 Assets before Windows 11).
var fonts struct {
	dpi                   uint32
	text, head, nav, icon uintptr
	part                  uintptr // a section's name
	sign, small           uintptr // an icon in a round button, a chevron
}

func makeFonts(dpi uint32) {
	if fonts.dpi == dpi {
		return
	}
	for _, f := range []uintptr{fonts.text, fonts.head, fonts.nav, fonts.icon, fonts.part, fonts.sign, fonts.small} {
		if f != 0 {
			call(pDeleteObject, f)
		}
	}
	var ncm nonClientMetrics
	ncm.Size = uint32(unsafe.Sizeof(ncm))
	call(pSystemParametersInfo, spiNCMetric, uintptr(ncm.Size), ptr(&ncm), 0, uintptr(dpi))
	lf := ncm.MessageFont
	fonts.text = call(pCreateFontIndirect, ptr(&lf))
	nav := lf
	nav.Height = -int32(px(14, dpi))
	fonts.nav = call(pCreateFontIndirect, ptr(&nav))
	part := nav
	part.Weight = 600
	fonts.part = call(pCreateFontIndirect, ptr(&part))
	head := lf
	head.Height, head.Weight = -int32(px(26, dpi)), 600
	fonts.head = call(pCreateFontIndirect, ptr(&head))
	icon := lf
	icon.Height = -int32(px(16, dpi))
	name := "Segoe Fluent Icons"
	if !hasFluentIcons() {
		name = "Segoe MDL2 Assets"
	}
	icon.FaceName = [32]uint16{}
	copy(icon.FaceName[:], syscall.StringToUTF16(name))
	fonts.icon = call(pCreateFontIndirect, ptr(&icon))
	icon.Height = -int32(px(22, dpi))
	fonts.sign = call(pCreateFontIndirect, ptr(&icon))
	icon.Height = -int32(px(10, dpi))
	fonts.small = call(pCreateFontIndirect, ptr(&icon))
	fonts.dpi = dpi
}

// hasFluentIcons: Windows 11's icon font is there (its build 22000 on).
func hasFluentIcons() bool { return windows.RtlGetVersion().BuildNumber >= 22000 }

// px is n device-independent pixels at dpi.
func px(n int, dpi uint32) int { return n * int(dpi) / 96 }
