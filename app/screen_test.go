package app

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/svanichkin/say/internal/mediasink"
	"github.com/svanichkin/say/internal/session"
	"github.com/svanichkin/say/internal/uiprobe"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/codec"
	"github.com/svanichkin/saycore/core/screen"
)

type screenProbe struct {
	api.Screen
	frames int
}

func (p *screenProbe) View() (int, int, bool)          { return 38, 21, true }
func (p *screenProbe) SetRemote(*codec.TextFrame) bool { p.frames++; return true }
func (p *screenProbe) ClearFrames()                    { p.frames = 0 }

func TestSwitchMediaSink(t *testing.T) {
	var events []string
	defer installDesktop()()
	d := desktop.Load()
	grid := &screenProbe{Screen: d.native}
	d.grid = grid
	err := offlineSession(t, func(name string) { events = append(events, name) }, func(s *Session) {
		original := screen.Get()
		if original != d {
			t.Fatal("adapter unavailable")
		}
		original.Start(context.Background())
		UseGridScreen()
		if w, h, ok := original.View(); !ok || w != 38 || h != 21 {
			t.Fatal("grid size")
		}
		if !original.SetRemote(&codec.TextFrame{}) || grid.frames != 1 {
			t.Fatal("grid did not get frame")
		}
		UseSystemScreen()
		if original != screen.Get() || grid.frames != 0 || original.SetRemote(&codec.TextFrame{}) {
			t.Fatal("stale grid")
		}
		api.SetViewShape(640, 360)
		defer api.SetViewShape(0, 0)
		if w, h, ok := original.View(); !ok || w != 88 || h != 24 {
			t.Fatalf("native size %d %d", w, h)
		}
		UseGridScreen()
		if !original.SetRemote(&codec.TextFrame{}) || grid.frames != 1 {
			t.Fatal("no frame on return")
		}
	})
	if err != nil || !slices.Equal(events, []string{"start", "online", "listen", "hangup", "stop"}) {
		t.Fatalf("%v %v", err, events)
	}
}

type videoEvents chan string

func (v videoEvents) Frame(w, h int, p []byte) {
	if w == 1 && h == 1 && len(p) == 4 {
		v <- "frame"
	}
}
func (v videoEvents) Self(int, int, []byte) {}
func (v videoEvents) Gone(peer bool) {
	if peer {
		v <- "gone"
	}
}

// Exercise the installed saycore version including its real freeze timer.
func TestMediaSinkIntegration(t *testing.T) {
	a, b := make(videoEvents, 4), make(videoEvents, 4)
	send := func() {
		screen.TellRemote(&codec.TextFrame{Pixels: &codec.Pixels{W: 1, H: 1, Y: []byte{128}, Cb: []byte{128}, Cr: []byte{128}}})
	}
	wait := func(v videoEvents, want string) {
		t.Helper()
		select {
		case got := <-v:
			if got != want {
				t.Fatalf("got %s, want %s", got, want)
			}
		case <-time.After(4 * api.FreezeAfter):
			t.Fatalf("missing %s", want)
		}
	}
	mediasink.SetVideo(a)
	defer mediasink.SetVideo(nil)
	send()
	wait(a, "frame")
	mediasink.SetVideo(b)
	send()
	wait(b, "frame")
	wait(b, "gone")
	send()
	wait(b, "frame")
	if len(a) != 0 {
		t.Fatal("old receiver called")
	}
}

type hiddenRing struct{ seen, closed int }

func (r *hiddenRing) Ringing(string, string, bool, bool) bool { r.seen++; return true }
func (r *hiddenRing) RingingOver()                            { r.closed++ }

func TestSessionWithoutView(t *testing.T) {
	defer installDesktop()()
	r := new(hiddenRing)
	prev := ring
	OnRing(r)
	defer OnRing(prev)
	var state session.Calls
	tones := 0
	w := calls{state: &state, play: func() func() { tones++; return func() { tones-- } }}
	before := uiprobe.Read()
	screen.Get().Start(t.Context())
	w.Ringing("Alice", "A", true, false, false)
	w.Ringing("Alice", "A", true, false, false)
	if tones != 1 || r.seen != 1 || state.Snapshot().Phase != session.Ringing {
		t.Fatal("incoming not routed")
	}
	w.RingingOver()
	w.RingingOver()
	if r.closed != 1 || tones != 0 || before != uiprobe.Read() || desktop.Load().classic.Load() {
		t.Fatal("render or ring leaked")
	}
}
