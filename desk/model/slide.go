package model

import (
	"fmt"
	"github.com/svanichkin/say/menus"
	"strconv"
	"strings"
)

// A slider is a field whose value is a number from 0 to its Max: ← and →
// move it a step, set at once (heard and seen), a click puts it where it
// is on its bar; nothing is typed in it. It reads its name, its bar and the
// number.

// SlideCells is how long a slider's bar is, in characters.
const SlideCells = 13

// Slides reports whether the item is a slider.
func Slides(it menus.Item) bool { return it.Field != nil && it.Field.Max > 0 }

// Types reports whether the item is a field typed in.
func Types(it menus.Item) bool { return it.Field != nil && it.Field.Max == 0 }

func slideValue(it menus.Item) int {
	v, _ := strconv.Atoi(it.Field.Value)
	return min(max(0, v), it.Field.Max)
}

// SlideReads is what a slider reads, its bar a line with the knob on it; the
// number as wide whatever it is, for the knob to keep its place.
func SlideReads(it menus.Item, line, knob string) string {
	at := (slideValue(it)*(SlideCells-1) + it.Field.Max/2) / it.Field.Max
	return fmt.Sprintf("%s %s%s%s %*d%s", it.Field.Placeholder, strings.Repeat(line, at), knob, strings.Repeat(line, SlideCells-1-at),
		len(strconv.Itoa(it.Field.Max)), slideValue(it), it.Field.Suffix)
}

// Slide moves the slider chosen d steps; false: the item chosen is none.
func (m *Menu) Slide(d int) bool {
	m.mu.Lock()
	it, ok := m.currentLocked()
	m.mu.Unlock()
	if !ok || !Slides(it) {
		return false
	}
	m.slideTo(it, slideValue(it)+d*max(1, it.Field.Step))
	return true
}

// SlideAt puts slider i of the column on top, chosen, at character at of
// its bar (0: its first).
func (m *Menu) SlideAt(i, at int) {
	m.Choose(i)
	m.mu.Lock()
	it, ok := m.currentLocked()
	m.mu.Unlock()
	if !ok || !Slides(it) {
		return
	}
	step := max(1, it.Field.Step)
	v := float64(min(max(0, at), SlideCells-1)) / (SlideCells - 1) * float64(it.Field.Max)
	m.slideTo(it, int(v/float64(step)+0.5)*step)
}

func (m *Menu) slideTo(it menus.Item, v int) {
	m.Use()
	if v = min(max(0, v), it.Field.Max); v == slideValue(it) {
		return
	}
	m.mu.Lock()
	path := m.pathLocked(it.Key)
	m.soundLocked("move")
	m.mu.Unlock()
	m.playSound()
	menus.MenuSet(path, strconv.Itoa(v))
	m.refresh()
}
