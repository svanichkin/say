// Package menu is Say's menu as a model, whoever draws it: its items (a
// tree: an item opens a column of its own), and the commands the menu's
// code gives the screen that shows it (Screen). Say's terminal and window
// draw it as columns (package ui, its rules in CLAUDE.md «Интерфейс»), the
// tray as a menu of its own, a phone as native lists.
package menu

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
)

// Item is a line of the menu.
type Item struct {
	Key     string // keeps the item chosen when the menu is built again ("": Text)
	Text    string
	Start   bool // chosen when its column opens
	Bottom  bool // with < and x, under the line (+)
	Tick    bool // the one chosen of its kind: a green ✓ before it
	Online  bool // a person whose Say answers: a green ● before them
	Offline bool // asked, and nothing answered: a red ●
	Here    bool // this device itself (not called): a grey ●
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
	// Apart: a block of its own begins with it (a device's fields in a
	// form): a screen may set it off from those before.
	Apart bool
	// Short: its name where there is little room (a tab's), "": Text.
	Short string
	// Icon: its icon at the right ("phone": a voice call, "video": a video
	// call, "ghost": one in ghost mode, an app may draw them as round
	// buttons; "copy": it copies, menu.Clipboard's sign).
	Icon string
	// Avatar: a person's picture at the row's right (a contact).
	Avatar *Avatar
	// Picture: the item is its Avatar alone, round, as wide as the column
	// (a person's card's first: their picture), the plate behind it as any
	// item's; Text is what it is named where it is not drawn.
	Picture bool
	// Danger: it deletes; red as x. Confirm: what it reads after a first
	// press, which does nothing more; a second press does it. Moving off
	// it, or the menu, takes the first press back.
	Danger  bool
	Confirm string
	// Share: the item hands a file to the system's sharing (AirDrop,
	// Messages, Mail): its name and contents (SharedFile writes it). A
	// screen without one does the item's Do instead.
	Share func() (name string, data []byte)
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
	// Live: what is typed is set as it is typed (a native field's every
	// change; an emptied one only as it is left), not only on Enter.
	Live bool
	// Choose: the value is a file's path, of a kind ("image": a picture):
	// a screen with a chooser of its own shows it as the item is entered
	// and submits the path chosen; one without opens the item (its Open:
	// the folders and the files to choose from) as a line of Placeholder.
	Choose string
}

// ID is the item's key: Key, or its Text without one.
func (it Item) ID() string {
	if it.Key != "" {
		return it.Key
	}
	return it.Text
}

// The marks' colours (CLAUDE.md, Интерфейс 7): green on, red off; orange
// the x item's (it closes, hangs up, cancels).
var (
	Green  = [3]int{40, 200, 70}
	Red    = [3]int{230, 40, 40}
	Orange = [3]int{245, 140, 30}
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
	// Status: where a call made from the menu is (lines of words: dialling
	// whom, it rings there, connected, the line busy, the reason it failed).
	Status(text string)
}

// Several screens may show the menu at once (Say's window and its tray,
// a phone's app): each is added (Add). The one the user acted in last is
// in use (Use): what an action asks of its screen goes there (Get); that
// the menu is to be built again goes to every one (Refresh).
var (
	mu      sync.Mutex
	screens []Screen
	cur     Screen = none{}
)

// Add gives the menu a screen; the first one added is in use until another
// is used. remove takes it away.
func Add(s Screen) (remove func()) {
	mu.Lock()
	defer mu.Unlock()
	screens = append(screens, s)
	if len(screens) == 1 {
		cur = s
	}
	return func() {
		mu.Lock()
		defer mu.Unlock()
		for i, x := range screens {
			if x == s {
				screens = append(screens[:i], screens[i+1:]...)
				break
			}
		}
		if cur == s {
			cur = none{}
			if len(screens) > 0 {
				cur = screens[0]
			}
		}
	}
}

// Use: the user acts in s (a key, a click, an item done): what the menu's
// code asks of a screen from now on goes to s.
func Use(s Screen) {
	mu.Lock()
	defer mu.Unlock()
	for _, x := range screens {
		if x == s {
			cur = s
			return
		}
	}
}

// Get is the screen in use (one that shows nothing while there is none).
func Get() Screen {
	mu.Lock()
	defer mu.Unlock()
	return cur
}

// Refresh: every screen builds the menu again (the contacts, who of them
// is online, a setting changed).
func Refresh() {
	mu.Lock()
	all := append([]Screen(nil), screens...)
	mu.Unlock()
	for _, s := range all {
		s.Refresh()
	}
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
func (none) Status(string)        {}

// BackItem is "<" (the column before), CloseItem "x" (back to the first
// column, or quit from it): every column's last two.
func BackItem() Item  { return Item{Key: "<", Back: true} }
func CloseItem() Item { return Item{Key: "x", Close: true} }

// Avatar is a person's picture: their card's (UID, Tag naming the picture
// as it is; "" none: Initials instead). Photo gives it.
type Avatar struct {
	UID, Tag, Initials string
}

var photos atomic.Pointer[func(uid string, w, h int) image.Image]

// SetPhotos is where the cards' pictures are had (the contacts' store).
func SetPhotos(f func(uid string, w, h int) image.Image) { photos.Store(&f) }

// Photo is the picture of the avatar's card, w x h pixels (nil: none: its
// initials are shown).
func Photo(a *Avatar, w, h int) image.Image {
	f := photos.Load()
	if a == nil || a.Tag == "" || f == nil {
		return nil
	}
	return (*f)(a.UID, w, h)
}

// Trash is the delete's text under the line (red; its first press reads
// "Delete forever", the second deletes): the font's own trash can.
const Trash = "🗑"

// Clipboard is the text under the line of what copies (our card: a
// screen without sharing copies its file; the system's looks show their
// share icon instead): two squares, the copy icon's in every look.
const Clipboard = "⧉"

// DoSound is the sound of an item done (Enter on it) in its column:
// deleting (−, its second press), adding (+), a switch (its ✓ turned off,
// its x on), copied (Flash), a new tick among ticked items, else a
// field-like "set" (tones' MenuSounds).
func DoSound(it Item, col []Item) string {
	switch {
	case it.Danger:
		return "delete"
	case it.Bottom && it.Text == "+":
		return "add"
	case it.Mark == "✓":
		return "off"
	case it.Mark == "x" && !it.Close:
		return "on"
	case it.Flash != "":
		return "copied"
	}
	for _, o := range col {
		if o.Tick {
			return "tick"
		}
	}
	return "set"
}

// SharedFile writes the file an item shares (its Share) for the system's
// sharing or the clipboard: its path, in a folder of Say's own in the
// system's temporary one, made again every time.
func SharedFile(it Item) (string, error) {
	if it.Share == nil {
		return "", errors.New("menu: the item shares nothing")
	}
	name, data := it.Share()
	dir := filepath.Join(os.TempDir(), "say-share")
	os.RemoveAll(dir) // what was shared before
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	file := filepath.Join(dir, strings.NewReplacer("/", "-", "\\", "-", ":", "-").Replace(name))
	return file, os.WriteFile(file, data, 0o600)
}
