package gui

import (
	"sync/atomic"
	"time"

	"github.com/svanichkin/say/keys"
)

// touch is a screen under fingers (a phone's, a tablet's) and the mouse's
// clicks on it: where its cells are, how much taller than the view it is
// and how far it is moved up, the phone's keyboard. Whoever shows it (the
// window, a phone's view) tells it the finger's way: down, move, up.
type touch struct {
	in       Input
	size     func() (cols, rows int) // the screen's, in cells
	keyboard func(up bool)           // a phone's: its keyboard comes up, or goes (nil: none)

	// Layout in device pixels: the cells' size and where the grid starts.
	cw, ch int
	ox, oy int

	finger finger       // the finger on the screen
	over   int          // how much taller the screen is than the view, pixels (a phone's chat under the views)
	scroll int          // the screen moved up this many pixels, 0 to over
	shift  int          // and with the keyboard up (settle): the screen's picture is drawn so much higher
	lift   atomic.Int32 // a phone's keyboard's height over the view, pixels (0: down)
}

// finger is a finger on the screen: where it touched, the screen's scroll
// then, whether it has moved since (a drag or a swipe, not a tap); in a
// menu, the arrow it swiped, held since.
type finger struct {
	on, moved bool
	x, y      int
	from      int
	menu      bool
	arrow     rune
	held      press
}

// A finger clicks where it is lifted, unless it moved: then it dragged the
// screen (taller than the view: a phone's chat under the views). In a menu
// a finger is its keys, wherever on the screen: a swipe the arrow that way,
// held the arrow held, a tap Enter on the chosen item.

// down is a finger put on the screen at pixel x, y (one at a time).
func (t *touch) down(x, y int) {
	if t.finger.on {
		return
	}
	t.finger = finger{on: true, x: x, y: y, from: t.scroll, menu: t.in.Menu != nil && t.in.Menu()}
}

// up is the finger lifted.
func (t *touch) up() {
	if !t.finger.on {
		return
	}
	t.finger.on = false
	if t.finger.menu {
		if !t.finger.moved && t.in.Tap != nil && t.in.Tap(t.lift.Load() > 0) && t.keyboard != nil {
			t.keyboard(true)
		}
		return
	}
	if !t.finger.moved {
		t.click(t.finger.x, t.finger.y)
		return
	}
	// At rest at the top or at the end, whichever is nearer.
	if t.scroll*2 < t.over {
		t.scroll = 0
	} else {
		t.scroll = t.over
	}
	t.settle()
}

// move is the finger, down, at pixel x, y; also with it still, as the
// clock goes: a swipe held repeats.
func (t *touch) move(x, y int) {
	if !t.finger.on {
		return
	}
	if t.finger.menu {
		t.swipe(x, y)
		return
	}
	if d := t.finger.y - y; t.finger.moved || d > t.ch/2 || -d > t.ch/2 {
		if !t.finger.moved && t.hideKeyboard() {
			t.finger.from = t.over // where the keyboard had it: the screen's end
		}
		t.finger.moved = true
		t.scroll = min(max(0, t.finger.from+d), t.over)
		t.settle()
	}
}

// swipe is the finger at x, y in a menu: moved far enough, the arrow that
// way is pressed, once a swipe; the finger kept down then, again and again,
// as a key held.
func (t *touch) swipe(x, y int) {
	f := &t.finger
	if !f.moved {
		f.arrow = swipeKey(x-f.x, y-f.y, t.ch)
		if f.moved = f.arrow != 0; f.moved {
			t.hideKeyboard() // off the field
		}
	}
	if !f.moved {
		return
	}
	if f.held.now(time.Now()) && t.in.Key != nil {
		t.in.Key(f.arrow)
	}
}

// hideKeyboard puts a phone's keyboard away: the screen dragged, a menu
// swiped, a tap past the line typed in; false: it is not up.
func (t *touch) hideKeyboard() bool {
	if t.keyboard == nil || t.lift.Load() == 0 {
		return false
	}
	t.keyboard(false)
	return true
}

// swipeKey is the arrow of a finger moved dx, dy pixels (0: less than
// least, no swipe).
func swipeKey(dx, dy, least int) rune {
	ax, ay := max(dx, -dx), max(dy, -dy)
	switch {
	case max(ax, ay) < least:
		return 0
	case ay >= ax && dy < 0:
		return keys.Up
	case ay >= ax:
		return keys.Down
	case dx < 0:
		return keys.Left
	}
	return keys.Right
}

// settle finds how far up the screen's picture is drawn: scrolled, or with
// the keyboard up its end just over it. The picture itself stays as it is.
func (t *touch) settle() {
	t.shift = t.scroll
	if lift := int(t.lift.Load()); lift > 0 {
		t.shift = t.over + lift
	}
}

// click is a click at pixel x, y: on its cell; on a line typed in, a
// phone's keyboard comes up, elsewhere it goes.
func (t *touch) click(x, y int) {
	y += t.shift
	if t.in.Click == nil || t.cw == 0 || x < t.ox || y < t.oy {
		t.hideKeyboard()
		return
	}
	col, row := (x-t.ox)/t.cw, (y-t.oy)/t.ch
	cols, rows := t.size()
	if col >= cols || row >= rows {
		t.hideKeyboard()
		return
	}
	t.in.Click(col+1, row+1)
	if t.keyboard != nil && t.in.Typed != nil && t.in.Typed(col+1, row+1) {
		t.keyboard(true)
	} else {
		t.hideKeyboard()
	}
}

// A key held is pressed at once, again after repeatAfter and from then on
// every repeatEvery: by the clock, for the window's ticks come as it is
// drawn, not at a steady rate.
const (
	repeatAfter = 500 * time.Millisecond
	repeatEvery = 50 * time.Millisecond
)

// press is a key (or a finger's swipe) held: when it is pressed next.
type press struct{ next time.Time }

func (p *press) now(t time.Time) bool {
	switch {
	case p.next.IsZero():
		p.next = t.Add(repeatAfter)
	case t.Before(p.next):
		return false
	default:
		p.next = p.next.Add(repeatEvery)
		if p.next.Before(t) { // the window did not tick for a while
			p.next = t.Add(repeatEvery)
		}
	}
	return true
}
