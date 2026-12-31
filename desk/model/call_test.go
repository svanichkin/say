package model

import (
	"github.com/svanichkin/say/look"
	"reflect"
	"strings"
	"testing"

	"github.com/svanichkin/say/menus/callmenu"
	"github.com/svanichkin/saycore/mediactrl"
)

// All three fit: the screen is theirs, the chat's what the views leave,
// no scroll. They do not: the chat as tall as the screen less a view, a
// stop at each pane's top (the last one where the chat's bottom is the
// screen's).
func TestLayoutCall(t *testing.T) {
	l := LayoutCall(300, 844, 200, 8, false, look.FaceNow())
	if want := []int{0}; !reflect.DeepEqual(l.Stops, want) {
		t.Fatalf("all fit: stops %v, want %v", l.Stops, want)
	}
	if c := l.Panes[Chat-1]; c.Y != 616 || c.H != 228 || l.Length != 844 {
		t.Fatalf("all fit: chat %+v, height %d", c, l.Length)
	}

	l = LayoutCall(300, 667, 200, 8, false, look.FaceNow())
	if c := l.Panes[Chat-1]; c.H != 667-300-8 {
		t.Fatalf("scrolled: chat %+v", c)
	}
	if want := []int{0, 308}; !reflect.DeepEqual(l.Stops, want) {
		t.Fatalf("scrolled: stops %v, want %v", l.Stops, want)
	}
	if l.Length-l.Stops[len(l.Stops)-1] != 667 {
		t.Fatalf("the last stop shows the chat to the screen's bottom: height %d", l.Length)
	}

	l = LayoutCall(844, 300, 260, 8, false, look.FaceNow()) // on its side: across, sideways
	if !l.Across || l.Panes[Peer-1] != (Rect{308, 0, 300, 300}) {
		t.Fatalf("on its side: across %v, the peer's %+v", l.Across, l.Panes[Peer-1])
	}
	if want := []int{0, 308}; !reflect.DeepEqual(l.Stops, want) {
		t.Fatalf("on its side: stops %v, want %v", l.Stops, want)
	}

	l = LayoutCall(250, 700, 500, 8, false, look.FaceNow()) // narrow: a stop a pane
	if want := []int{0, 258, 516}; !reflect.DeepEqual(l.Stops, want) {
		t.Fatalf("narrow: stops %v, want %v", l.Stops, want)
	}
}

// A short drag goes back, a long one on to the next stop; past several,
// to the one nearest where it was let go.
func TestSnap(t *testing.T) {
	l := Layout{Stops: []int{0, 300, 600}}
	for _, c := range []struct{ from, to, want int }{
		{0, 50, 0},      // a sixth of the way: back
		{0, 100, 300},   // a third: on
		{300, 260, 300}, // up, not far: back
		{300, 200, 0},   // up, far: the view above
		{0, 560, 600},   // past one stop: the nearest
		{600, 900, 600}, // past the last: nothing further
		{290, 300, 300}, // let go where it began
	} {
		if got := l.Snap(c.from, c.to); got != c.want {
			t.Errorf("Snap(%d, %d) = %d, want %d", c.from, c.to, got, c.want)
		}
	}
	if got := (Layout{Stops: []int{0}}).Snap(0, 200); got != 0 {
		t.Errorf("no scroll: Snap = %d", got)
	}
}

// A tap on a view opens its menu (the core's items), another closes it;
// Do does the item and closes the menu; Turn does it where it stands.
func TestCallMenu(t *testing.T) {
	defer mediactrl.SetCaptureEnabled(true)
	defer mediactrl.SetPlaybackEnabled(true)
	c := &Call{}

	c.Tap(Self)
	p, items, cur := c.Menu()
	var keys []string
	for _, it := range items {
		keys = append(keys, it.Key)
	}
	if p != Self || cur != 0 || strings.Join(keys, " ") != "mic camera ghost hangup" || !items[3].Close {
		t.Fatalf("our view's menu: %v %v %d", p, keys, cur)
	}
	c.Up()
	if _, _, cur = c.Menu(); cur != 0 {
		t.Fatalf("up from the first: %d, want it kept", cur)
	}
	c.Down()
	c.Down()
	c.Down()
	c.Down()
	if _, _, cur = c.Menu(); cur != 3 {
		t.Fatalf("down past the last: %d, want the last", cur)
	}
	c.Open(Peer)
	if p, _, cur = c.Menu(); p != Peer || cur != 0 {
		t.Fatalf("→: menu %v at %d", p, cur)
	}
	c.Open(Self)
	c.Do(0) // the microphone off
	if p, _, _ = c.Menu(); p != None || mediactrl.CaptureEnabled() {
		t.Fatalf("Do: menu %v, microphone on %v", p, mediactrl.CaptureEnabled())
	}

	c.Tap(Peer)
	if p, items, _ = c.Menu(); p != Peer || len(items) != 2 || items[0].Key != "sound" {
		t.Fatalf("the peer's menu: %v %+v", p, items)
	}
	c.Turn(callmenu.Sound)
	if p, items, _ = c.Menu(); p != Peer || mediactrl.PlaybackEnabled() || Mark(items[0]) != "x" {
		t.Fatalf("Turn: menu %v, sound %v, mark %q", p, mediactrl.PlaybackEnabled(), Mark(items[0]))
	}
	c.Tap(Peer)
	if p, _, _ = c.Menu(); p != None {
		t.Fatalf("a second tap: menu %v", p)
	}
	if a := c.Caption(false).A; a != "AMUTE" {
		t.Fatalf("our caption with the microphone off: %q", a)
	}
}

func TestStaticMenuDoesNotRedrawItself(t *testing.T) {
	var count int
	c := Call{Changed: func() { count++ }}
	for range 100 {
		c.Open(None)
	}
	if count != 0 {
		t.Fatal("drawing home scheduled another redraw")
	}
	c.Open(Self)
	c.Open(Self)
	c.Close()
	c.Close()
	if count != 2 {
		t.Fatalf("%d changes for two transitions", count)
	}
}
