//go:build (darwin && !ios) || windows || (((linux && !android) || freebsd || netbsd) && cgo)

package gui

import (
	"testing"
	"time"

	"github.com/svanichkin/say/keys"
)

// A swipe is the arrow the way the finger went; a finger hardly moved is a
// tap.
func TestSwipeKey(t *testing.T) {
	for _, c := range []struct {
		dx, dy int
		want   rune
	}{{0, 0, 0}, {30, -40, 0}, {5, -60, keys.Up}, {-20, 70, keys.Down}, {-80, 30, keys.Left}, {90, -10, keys.Right}} {
		if got := swipeKey(c.dx, c.dy, 56); got != c.want {
			t.Errorf("%d, %d: %q, want %q", c.dx, c.dy, got, c.want)
		}
	}
}

// iOS's names of the arrows are no text.
func TestTyped(t *testing.T) {
	for in, want := range map[string]string{
		"Daniel": "Daniel", "UIKeyInputDownArrow": "", "aUIKeyInputUpArrowUIKeyInputDownArrowb": "ab", "UIKeyInputF11": "",
	} {
		if got := typed(in); got != want {
			t.Errorf("%q typed: %q, want %q", in, got, want)
		}
	}
}

// A phone's text is larger than a computer's would be there, and minCols
// columns fit every phone.
func TestPhoneCell(t *testing.T) {
	for name, c := range map[string]struct {
		scale     float64
		width     int
		ch, atCol int
	}{
		"iPhone 16":     {3, 1179, 56, 42},
		"iPhone 16 Max": {3, 1320, 56, 47},
		"iPhone mini":   {3, 1125, 56, 40},
		"iPhone 11":     {2, 828, 40, 41},
		"iPhone SE":     {2, 750, 32, 46},
	} {
		k := phoneCell(c.scale, c.width)
		if k*cellH != c.ch || c.width/(k*cellW) != c.atCol {
			t.Errorf("%s: rows of %d px, %d columns; want %d, %d", name, k*cellH, c.width/(k*cellW), c.ch, c.atCol)
		}
	}
}

// A key held: at once, again after a while, then at a steady rate, however
// often the window ticks.
func TestKeyRepeat(t *testing.T) {
	for _, tick := range []time.Duration{7 * time.Millisecond, 16 * time.Millisecond, 33 * time.Millisecond} {
		var p press
		start, n := time.Now(), 0
		for at := time.Duration(0); at < 1500*time.Millisecond; at += tick {
			if p.now(start.Add(at)) {
				if n++; n == 2 && at < repeatAfter {
					t.Errorf("ticks of %v: again after %v", tick, at)
				}
			}
		}
		if n < 20 || n > 21 { // the first, then 20 in the second left
			t.Errorf("ticks of %v: pressed %d times in 1.5 s", tick, n)
		}
	}
}
