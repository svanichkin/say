package ui

import (
	"sync"
	"testing"

	"github.com/svanichkin/say/keys"
)

// Each thing done in a menu has its sound: moving, opening, back, a new
// tick, a switch, − pressed once and twice, x, a blink.
func TestHomeSounds(t *testing.T) {
	var mu sync.Mutex
	var got []string
	SetMenuSound(func(name string) { mu.Lock(); got = append(got, name); mu.Unlock() })
	defer SetMenuSound(nil)
	last := func() string {
		mu.Lock()
		defer mu.Unlock()
		if len(got) == 0 {
			return ""
		}
		s := got[len(got)-1]
		got = nil
		return s
	}
	on := false
	sub := func() []HomeItem {
		return []HomeItem{
			{Key: "a", Text: "A", Tick: true},
			{Key: "b", Text: "B", Do: func() {}},
			{Key: "sw", Text: "Switch", Mark: map[bool]string{true: "✓", false: "x"}[on], Do: func() { on = !on }},
			{Key: "del", Text: "−", Bottom: true, Danger: true, Confirm: "Delete forever", Do: func() {}},
			{Key: "<", Back: true}, {Key: "x", Close: true},
		}
	}
	root := func() []HomeItem {
		return []HomeItem{{Key: "open", Text: "Open", Open: sub}, {Key: "off", Text: "Off", Off: true}, {Key: "x", Close: true}}
	}
	SetHome(root, func(string) {}, func() {})
	ShowHome(true)
	defer func() { ShowHome(false); SetHome(nil, nil, nil) }()
	step := func(r rune, want string) {
		t.Helper()
		homeKey(r)
		if s := last(); s != want {
			t.Fatalf("after %q: sound %q, want %q", r, s, want)
		}
	}
	step(keys.Down, "move")
	step('\r', "no") // Off: it blinks
	step(keys.Up, "move")
	step('\r', "open")
	step(keys.Down, "move")
	step('\r', "tick") // B, among ticked items
	step(keys.Down, "move")
	step('\r', "on") // the switch, off: turned on
	step(keys.Down, "move")
	step('\r', "arm")    // − once
	step('\r', "delete") // − again
	step(keys.Esc, "back")
	step('\r', "open")
	homeKey(keys.Down)
	homeKey(keys.Down)
	homeKey(keys.Down)
	homeKey(keys.Down)
	homeKey(keys.Down)
	last()
	step('\r', "close") // x
}
