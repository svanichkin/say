package win

import (
	"image"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/svanichkin/say/desk/model"
	native "github.com/svanichkin/say/internal/surface"
	"github.com/svanichkin/say/internal/uitest"
)

func TestWindowsViewHost(t *testing.T) {
	if os.Getenv("SAY_TEST_HOST") == "" {
		t.Skip("interactive native window")
	}
	uitest.Setup(t)
	m := model.NewMenu(nil)
	defer m.Stop()
	m.Changed = Changed
	Open(m, Options{})
	Window(true)
	defer Window(false)
	wait := func(f func()) {
		done := make(chan struct{})
		do(func() { defer close(done); f() })
		select {
		case <-done:
		case <-time.After(4 * time.Second):
			t.Fatal("UI blocked")
		}
	}
	var handle hwnd
	var width, height int
	wait(func() { handle = wnd.main; width, height = clientSize(handle) })
	if handle == 0 || width == 0 || height == 0 {
		t.Fatal("missing window")
	}
	want := model.Navigation{Path: []string{"contacts", "p:JORDAN"}, Selected: "given", Editing: true, Text: "А🙂я", Cursor: 2, Dirty: true}
	// A non-interactive SSH desktop can hide the entire parent hierarchy.
	// Check the controls' own visibility flags independently.
	visible := func(w hwnd) bool { return call(user32.NewProc("GetWindowLongW"), w, ^uintptr(15))&wsVisible != 0 }
	var dpi uint32
	wait(func() { dpi = wnd.dpi })
	for i, scale := range []uint32{96, 120, 144, 192} {
		wait(func() {
			_, r := insideOf(handle)
			send(handle, wmDpiChanged, uintptr(scale)*0x10001, ptr(&r))
			width, height = clientSize(handle)
		})
		Restore(want)
		wait(func() {})
		if got := Navigation(); !reflect.DeepEqual(got, want) {
			t.Fatalf("native editor %d: %+v", i, got)
		}
		var events []native.Event
		id := Surface.Mount(func(e native.Event) { events = append(events, e) })
		// The beat: a picture painted starts it, its parts are laid over it,
		// its 0 stops it.
		glint := image.NewRGBA(image.Rect(0, 0, 80, 48))
		glint.Pix[8] = 55
		beats := make(chan bool, 4)
		Surface.Tick(id, func(time.Time) (*image.RGBA, []image.Rectangle, bool, time.Duration) {
			beats <- true
			return glint, []image.Rectangle{image.Rect(2, 0, 3, 1)}, true, 0
		})
		img := image.NewRGBA(image.Rect(0, 0, 80, 48))
		img.Pix[0] = 11
		Surface.Paint(id, img, nil)
		img.Pix[0], img.Pix[4] = 0, 77
		Surface.Paint(id, img, []image.Rectangle{image.Rect(1, 0, 2, 1)})
		select {
		case <-beats:
		case <-time.After(time.Second):
			t.Fatal("missing beat")
		}
		wait(func() {
			w, h := clientSize(wnd.main)
			if wnd.main != handle || w != width || h != height || call(pGetFocus) != grid.child || grid.child == 0 {
				t.Errorf("lost host or focus %d %dx%d", wnd.main, w, h)
			}
			t.Logf("dpi=%d GL=%t", grid.DPI, grid.GPU)
			if grid.DPI != int(scale) || visible(wnd.bar) || visible(wnd.nav) {
				t.Error("wrong DPI or visible navigation")
			}
			if grid.bits[2] != 11 || grid.bits[6] != 77 || grid.bits[10] != 55 {
				t.Errorf("partial frame %v", grid.bits[:12])
			}
			if grid.beating {
				t.Error("beat not stopped")
			}
			r := grid.Bounds()
			click := func(x, y int) { send(grid.child, 0x201, 0, uintptr(x)|uintptr(y)<<16) }
			click(r.Min.X, r.Min.Y)
			click(r.Max.X, r.Max.Y-1)
			send(grid.child, wmChar, 'Ю', 0)
			send(grid.child, wmChar, 3, 0)
			call(pShowWindow, handle, 6)
			if call(pIsIconic, handle) == 0 {
				t.Error("minimize failed")
			}
			frontGrid()
			send(handle, wmClose, 0, 0)
			for _, kind := range []string{"painted", "key", "click", "quit", "close"} {
				n := 0
				for _, e := range events {
					if e.Kind == kind {
						n++
					}
				}
				expected := 1
				if kind == "painted" {
					expected = 2
				}
				if n != expected {
					t.Errorf("%s %d events: %+v", kind, n, events)
				}
			}
		})
		Surface.Release(id)
		Window(true)
		wait(func() {
			if !visible(wnd.bar) || !visible(wnd.nav) || grid.child != 0 || wnd.main != handle || !wnd.shown {
				t.Errorf("system view not restored bar %d nav %d main %d join %v shown %v", call(pIsWindowVisible, wnd.bar), call(pIsWindowVisible, wnd.nav), call(pIsWindowVisible, wnd.main), joining.on, wnd.shown)
			}
		})
	}
	wait(func() { _, r := insideOf(handle); send(handle, wmDpiChanged, uintptr(dpi)*0x10001, ptr(&r)) })
	t.Logf("HWND=%d client %dx%d", handle, width, height)
}
