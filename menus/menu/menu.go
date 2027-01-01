// Package menu is Say's menu as a model, whoever draws it: its items (a
// tree: an item opens a column of its own), and the commands the menu's
// code gives the screen that shows it (Screen). A terminal may draw it as
// columns, a tray as a menu of its own, a phone as native lists.
package menu

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Item is a line of the menu.
type Item struct {
	FrameKey string // optional decorative seed, never a navigation key
	Key      string // keeps the item chosen when the menu is built again ("": Text)
	Text     string
	Start    bool // chosen when its column opens
	Bottom   bool // apart at the column's end, with back and close (Act's)
	Tick     bool // the one chosen of its kind
	// How Say is connected (the diagnostics' lines; of people it is not
	// known): a dot, green, red, or grey while it is being asked.
	Online  bool
	Offline bool
	Asking  bool
	// State: the item is a switch, On or Off ("": not one).
	State string
	// Act: what an item without words does (ActAdd, ActDelete, ActShare, ActCopy),
	// or one with them that keeps what was made (ActSave): the app has its own sign
	// for each ("": none of them).
	Act string

	Open func() []Item // opens a column of its own (also to show it: no side effects)
	// Camera: while the column it opens is open (and those opened from
	// it), our camera's picture stands over the middle column.
	Camera bool
	Whole  bool   // with Camera: the camera's whole frame (a picture is taken from it)
	Enter  func() // done as the column is opened by the user
	// Hover is done when the cursor comes onto the item (keys, a click, the
	// menu built again), Unhover when it leaves; both outside the menu's
	// lock (a voice heard as it is chosen in a list).
	Hover   func()
	Unhover func()
	Leave   func() // done as the column it opened is closed (under the menu's lock: no menu calls)
	// Leaf: a column with nothing but < and x is not opened, only Enter
	// done (a folder without folders).
	Leaf   bool
	Direct bool // Open by pressing the row itself, without a separate button.
	// About: Do is what it is for and Open tells about it (a call in the
	// history: Do calls, Open is the contact): Enter does it, → opens; a
	// system look's button at its row's end, which opens, reads i, not ….
	About bool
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
	// Note: under the section it opens in its place (Inline), what it is
	// for, in small words (a system look's section footer).
	Note string
	// View: where a system look shows it on a person's card, which is read
	// until its edit button is pressed: "read" only while it is read, "edit"
	// only while it is edited ("": both). Say's own look, which has no such
	// button, shows it always.
	View string
	// Short: its name where there is little room (a tab's), "": Text.
	Short string
	// Name: its name alone, where Text tells what is chosen after it
	// ("Вид Системный": "Вид"); "": Text.
	Name string
	// Inline: a system look may show the column it opens in its place, as
	// the system's own choice (its items ticked: one of them) or switches
	// (menus.Item.Inline): a column with no camera, nothing done as it is
	// entered or left.
	Inline bool
	// Pop: a system look shows what the column it opens does in a menu at
	// the row's … (menus.Item.InPlace "menu"), the row itself pressed doing
	// nothing; Say's own look opens the column.
	Pop bool
	// Scale: its column is its values in order, one ticked (a knob's):
	// a system look may show it as a slider over them in its place.
	Scale bool
	// Icon: its icon at the right ("phone": a voice call, "video": a video
	// call, "ghost": one in ghost mode, an app may draw them as round
	// buttons; "copy": it copies).
	Icon string
	// Avatar: a person's picture at the row's right (a contact).
	Avatar *Avatar
	// Picture: the item is its Avatar alone, round, as wide as the column
	// (a person's card's first: their picture), the plate behind it as any
	// item's; Text is what it is named where it is not drawn.
	Picture bool
	QRTag   string // invitation image shown above this action’s column
	HoverQR bool   // display the QR only while this row is selected
	// Role: what the item is on a page of its own of a system look's, the
	// first start's (RoleHello, RoleTitle, RoleWords, RoleNext; "": a line as
	// any other). Say's own look shows it a line all the same.
	Role string
	// Danger: it deletes. Confirm: what it reads after a first
	// press, which does nothing more; a second press does it. Moving off
	// it, or the menu, takes the first press back.
	Danger  bool
	Confirm string
	// Share: the item hands a file to the system's sharing (AirDrop,
	// Messages, Mail): its name and contents (SharedFile writes it). A
	// screen without one does the item's Do instead.
	Share func() (name string, data []byte)
	// Link: the item hands a link to the system's sharing, as text,
	// instead of a file (an invitation, a device's say: link); a screen
	// without one does its Do (the link copied).
	Link func() string
	// Wait makes ready what Do, Share or Link gives, where that takes its
	// time, then does then (at once where it is ready); while it does, Busy:
	// the item cannot be pressed, a screen shows it turning. nil: always ready.
	Wait func(then func())
	Busy bool
	// Off: it cannot be done now (a call while we are off the network): Enter
	// makes it blink instead.
	Off   bool
	Back  bool // the column before
	Close bool // back to the first column, or quit Say from it
	// CloseTo: Close goes back to the column with this item (where a long
	// way down, the folders, began) instead of the first one.
	CloseTo string
}

// What an item is on a page of its own (Item.Role).
const (
	RoleSection = "section" // heading above the next block on a native page
	RoleHello   = "hello"   // a welcome's name: its page is one, Say's icon over it, all in its middle
	RoleTitle   = "title"   // the page's name, large, in the middle over its lines
	RoleWords   = "words"   // what is said under the name
	RoleNext    = "next"    // the page's one button, wide, at its end: Enter presses it
)

// Field is an editable line: its value, or the placeholder (faint) while
// it is empty.
type Field struct {
	Value       string
	Placeholder string
	Set         func(v string) // Enter: the value typed
	Suffix      string         // after the value when it is not being edited (a tick)
	// Max: the value is a number from 0 to Max, moved on a slider, Step at a
	// time, each set at once; its name is the Placeholder (0: typed).
	Max, Step int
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
	// Typed: every change is set as it is typed, an emptied one too (a form
	// whose button waits for it).
	Typed bool
	// Preview: what is being typed, as it is typed, kept by no one (the lines
	// it changes show it); Set still on Enter. Given up: the value it had
	// previewed again ("" where the field itself is gone).
	Preview func(v string)
	// Choose: the value is a file's path, of a kind ("image": a picture):
	// a screen with a chooser of its own shows it as the item is entered
	// and submits the path chosen; one without opens the item (its Open:
	// the folders and the files to choose from) as a line of Placeholder.
	Choose string
	// Card: a line of a person's card: a screen with controls of its own
	// shows it as words until the card's edit button is pressed.
	Card bool
}

// ID is the item's key: Key, or its Text without one.
func (it Item) ID() string {
	if it.Key != "" {
		return it.Key
	}
	return it.Text
}

// A switch's states (Item.State).
const (
	On  = "on"
	Off = "off"
)

// SwitchOf is a switch's state.
func SwitchOf(on bool) string {
	if on {
		return On
	}
	return Off
}

// What an item does, for the app's sign of it (Item.Act).
const (
	ActAdd    = "add"    // makes a new one (a person, a device, a voice)
	ActDelete = "delete" // deletes: Danger, its Confirm after a first press
	ActShare  = "share"  // gives our card away (Item.Share; its Do copies the file)
	ActQR     = "qrcode" // opens a QR page
	ActCopy   = "copy"   // copies what its column is about (a device's address)
	ActSave   = "save"   // keeps what was made (a picture taken)
)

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
	// GoTo builds the menu again and shows the column at keys, from the
	// first column down (their Enter not done): a place named whole, not
	// found from the column shown (keys like "contacts" are in two places).
	GoTo(keys []string)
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
	// Dialled: where a call made from the menu is has changed.
	Dialled()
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
func (none) GoTo([]string)        {}
func (none) OpenKey(string)       {}
func (none) Blink(string)         {}
func (none) DialCancel(func())    {}
func (none) Dialled()             {}

// BackItem is the way back (the column before), CloseItem the way out (back
// to the first column, or quit from it): every column's last two.
func BackItem() Item  { return Item{Key: "<", Back: true} }
func CloseItem() Item { return Item{Key: "x", Close: true} }

// Avatar is a person's picture: their card's (UID, Tag naming the picture
// as it is; "" none: Initials instead). menus.Photo gives it.
type Avatar struct {
	UID, Tag, Initials string
}

// DoSound is what doing an item is (Enter on it) in its column, for the
// sound the app plays: "delete", "add", a switch turned "off" or "on",
// "copied" (Flash), a new "tick" among ticked items, else "set".
func DoSound(it Item, col []Item) string {
	switch {
	case it.Danger:
		return "delete"
	case it.Act == ActAdd:
		return "add"
	case it.State == On:
		return "off"
	case it.State == Off:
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
