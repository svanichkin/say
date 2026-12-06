// Package menu is Say's menu as a model, whoever draws it: its items (a
// tree: an item opens a column of its own), and the commands the menu's
// code gives the screen that shows it (Screen). Say's terminal and window
// draw it as columns (package ui, its rules in CLAUDE.md «Интерфейс»), the
// tray as a menu of its own, a phone as native lists.
package menu

import "sync"

// Item is a line of the menu.
type Item struct {
	Key     string // keeps the item chosen when the menu is built again ("": Text)
	Text    string
	Start   bool // chosen when its column opens
	Bottom  bool // with < and x, under the line (+)
	Tick    bool // the one chosen of its kind: a green ✓ before it
	Online  bool // a person whose Say answers: a green ● before them
	Offline bool // asked, and nothing answered: a red ●
	// Mark is a mark of its own before it, in MarkColour (a call view's
	// menu: ✓ on, x off, → opens something else).
	Mark       string
	MarkColour [3]int

	Open func() []Item // opens a column of its own (also to show it: no side effects)
	// Camera: while the column it opens is open (and those opened from
	// it), our camera's picture stands over the middle column.
	Camera bool
	Enter  func() // done as the column is opened by the user
	// Hover is done when the cursor comes onto the item (keys, a click, the
	// menu built again), Unhover when it leaves; both outside the menu's
	// lock (a voice heard as it is chosen in a list).
	Hover   func()
	Unhover func()
	Leave   func() // done as the column it opened is closed (under the menu's lock: no menu calls)
	// Leaf: a column with nothing but < and x is not opened, only Enter
	// done (a folder without folders).
	Leaf  bool
	Do    func() // what Enter does
	Flash string // shown in place of Text for a moment after Do
	Field *Field // an editable value
	// Need and Filled: an item (not a field) of a group to fill before the
	// form is left (a field's group is its Field.Need, its value its
	// filling): the device a person needs, its "+".
	Need   string
	Filled bool
	// Danger: it deletes; red as x. Confirm: what it reads after a first
	// press, which does nothing more; a second press does it. Moving off
	// it, or the menu, takes the first press back.
	Danger  bool
	Confirm string
	// Off: it cannot be done now (a device not online, this one): Enter
	// makes it blink instead.
	Off   bool
	Back  bool // "<": the column before
	Close bool // "x": back to the first column, or quit Say from it
	// CloseTo: "x" goes back to the column with this item (where a long
	// way down, the folders, began) instead of the first one.
	CloseTo string
}

// Field is an editable line: its value, or the placeholder (faint) while
// it is empty.
type Field struct {
	Value       string
	Placeholder string
	Set         func(v string) // Enter: the value typed
	Suffix      string         // after the value when it is not being edited (a tick)
	// Submit: Enter does this with what was typed (instead of going on to
	// the next line), and the field is empty again; leaving it keeps nothing.
	Submit func(v string)
	// Need names a group of fields of which one must be filled before
	// the form is left: the first try to leave makes the empty ones blink
	// and stays; the second leaves.
	Need string
}

// ID is the item's key: Key, or its Text without one.
func (it Item) ID() string {
	if it.Key != "" {
		return it.Key
	}
	return it.Text
}

// The marks' colours (CLAUDE.md, Интерфейс 7): green on, red off.
var (
	Green = [3]int{40, 200, 70}
	Red   = [3]int{230, 40, 40}
)

// OnOff is an item's mark for a switch: a green ✓ on, a red x off.
func OnOff(on bool) (mark string, colour [3]int) {
	if on {
		return "✓", Green
	}
	return "x", Red
}

// Screen is what the menu's code tells the screen showing it.
type Screen interface {
	// Show shows the menu when there is no call (false: the status
	// screen, while a call is dialled).
	Show(on bool)
	// Refresh builds the menu again (the contacts changed), each column at
	// the item it was on; a column whose item is gone closes.
	Refresh()
	// Flash shows text in place of the item key for a moment (a reason
	// it could not be done).
	Flash(key, text string)
	// BackTo builds the menu again and goes back to the nearest column
	// with the item key, at that item (the first column if none has it).
	BackTo(key string)
	// Descend opens, from the current column, the items with these keys one
	// after another (their Enter not done): a path shown from its top.
	Descend(keys []string)
	// OpenKey builds the menu again and opens, in the current column, the
	// item key (its Enter not done): a form's new part, made and entered
	// at once.
	OpenKey(key string)
	// Blink makes the item key of the current column blink (what was
	// typed in it did not do).
	Blink(key string)
	// DialCancel is what cancels a call being dialled (nil: nothing).
	DialCancel(f func())
}

var (
	mu  sync.Mutex
	cur Screen = none{}
)

// Set gives the menu its screen (nil: none).
func Set(s Screen) {
	if s == nil {
		s = none{}
	}
	mu.Lock()
	cur = s
	mu.Unlock()
}

// Get is the menu's screen (one that shows nothing until Set).
func Get() Screen {
	mu.Lock()
	defer mu.Unlock()
	return cur
}

type none struct{}

func (none) Show(bool)            {}
func (none) Refresh()             {}
func (none) Flash(string, string) {}
func (none) BackTo(string)        {}
func (none) Descend([]string)     {}
func (none) OpenKey(string)       {}
func (none) Blink(string)         {}
func (none) DialCancel(func())    {}

// BackItem is "<" (the column before), CloseItem "x" (back to the first
// column, or quit from it): every column's last two.
func BackItem() Item  { return Item{Key: "<", Back: true} }
func CloseItem() Item { return Item{Key: "x", Close: true} }
