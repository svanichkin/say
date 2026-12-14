//go:build ((linux && !android) || freebsd || netbsd) && cgo

package gtk

import (
	"image"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/internal/surface"
	"github.com/svanichkin/say/internal/uitest"
)

var checkCommands func(*testing.T, func(func()), <-chan surface.Event, bool)

func TestGTKViewHost(t *testing.T) {
	if os.Getenv("SAY_TEST_HOST") == "" {
		t.Skip("requires isolated display")
	}
	uitest.Setup(t)
	m := model.NewMenu(nil)
	defer m.Stop()
	m.Changed = Changed
	initial := model.Place{X: 90, Y: 70, W: 890, H: 640}
	place := initial
	Open(m, Options{
		Place:    func() (model.Place, bool) { return place, true },
		SetPlace: func(p model.Place) { place = p },
	})
	if alone {
		t.Fatal("missing display")
	}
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
	var handle widget
	wait(func() { handle = win.main })
	want := model.Navigation{Path: []string{"contacts", "p:JORDAN"}, Selected: "given", Editing: true, Text: "А🙂я", Cursor: 2, Dirty: true}
	for i := 0; i < 4; i++ {
		Restore(want)
		time.Sleep(180 * time.Millisecond)
		if got := Navigation(); !reflect.DeepEqual(want, got) {
			t.Fatalf("native editor %d: %+v", i, got)
		}
		var before model.Place
		wait(func() {
			tellPlace()
			before = place
			if os.Getenv("GDK_BACKEND") == "wayland" && (place.X != initial.X || place.Y != initial.Y) {
				t.Errorf("Wayland replaced saved position: %+v", place)
			}
		})
		sized := make(chan surface.Event, 1)
		painted := make(chan bool, 1)
		commands := make(chan surface.Event, 32)
		id := Surface.Mount(func(e surface.Event) {
			switch e.Kind {
			case "resize":
				select {
				case sized <- e:
				default:
				}
			case "paste", "quit", "close", "key":
				select {
				case commands <- e:
				default:
					t.Error("duplicate commands")
				}
			case "painted":
				painted <- true
			}
		})
		select {
		case size := <-sized:
			t.Logf("layout %+v", size)
		case <-time.After(2 * time.Second):
			t.Fatal("missing layout")
		}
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
		case <-painted:
		case <-time.After(2 * time.Second):
			t.Fatal("missing partial frame")
		}
		select {
		case <-painted:
		case <-time.After(2 * time.Second):
			t.Fatal("missing frame")
		}
		select {
		case <-beats:
		case <-time.After(time.Second):
			t.Fatal("missing beat")
		}
		time.Sleep(50 * time.Millisecond)
		if len(beats) > 0 {
			t.Error("beat not stopped")
		}
		wait(func() {
			if _, px := gridBuffer(80, 48); len(px) < 12 || px[2] != 11 || px[6] != 77 || px[10] != 55 {
				t.Errorf("partial frame %v", px[:min(12, len(px))])
			}
		})
		wait(func() {
			tellPlace()
			if before != place {
				t.Errorf("window moved on mount: %+v -> %+v", before, place)
			}
			if handle != win.main || grid.area == nil || !focused(grid.area) {
				t.Error("lost window or focus")
			}
		})
		if os.Getenv("SAY_REQUIRE_GL") != "" {
			Surface.Draw(id, &surface.Scene{Width: 80, Height: 48, Layers: []surface.Layer{{Image: &surface.Texture{Width: 80, Height: 48, Pixels: img.Pix}, Box: img.Rect}}})
			select {
			case <-painted:
			case <-time.After(time.Second):
				t.Fatal("missing GPU frame")
			}
			time.Sleep(120 * time.Millisecond)
			wait(func() {
				if !grid.GPU || grid.gl == nil || !grid.rendered {
					t.Error("GL unavailable")
				}
			})
		}
		if checkCommands != nil {
			checkCommands(t, wait, commands, true)
		}
		Surface.Release(id)
		Window(true)
		wait(func() {
			tellPlace()
			if before != place {
				t.Errorf("window moved on return: %+v -> %+v", before, place)
			}
			t.Logf("place %+v", place)
			if grid.area != nil || !win.shown || win.main != handle {
				t.Error("failed to restore")
			}
		})
		if checkCommands != nil {
			checkCommands(t, wait, commands, false)
		}
	}
}
