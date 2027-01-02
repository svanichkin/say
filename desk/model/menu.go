// Package model is what the computer's GUI (desk) shows, its look aside:
// a window's state and what the user does in it, on Say's core through api
// alone (as a phone's app). A skin draws a model and hands it the user's
// keys and clicks; another skin draws the same model, which stays as it
// is when the skin changes.
package model

import (
	"encoding/json"
	"github.com/svanichkin/say/internal/uiprobe"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/svanichkin/saycore/api"
)

// Menu is Say's menu: the columns opened from the first one down, the item
// chosen in each, a field being typed in, a delete pressed once, what
// flashes or blinks. Its items are api's (found by their paths of keys);
// Own items end the first column (the window's own: Open Say, Quit).
type Menu struct {
	classic bool
	mu      sync.Mutex
	cols    []Column
	own     []Own
	cursor  int
	editing bool   // the chosen item is a field being typed in
	edit    string // what is typed in it
	armed   string // a delete pressed once (its path): it reads its Confirm
	flashes map[string]flash
	blink   map[string]time.Time // items blinking (a field to fill, Off), since
	needFor string               // the form whose empty fields blinked (a second try leaves)
	status  string               // a call being dialled: where it is
	dialing bool
	went    bool        // the core went to a part's place (goTo): the way shows it over the parts
	sounded string      // a sound marked under the lock, played after it
	typed   string      // letters typed outside a field: the word jumped to
	typedAt time.Time   // when the last of them was
	hidden  bool        // the view shows no menu (SetVisible): nothing hovered
	hoverAt string      // the item hovered (its path; "": none)
	turning atomic.Bool // drawn again soon (Turn)

	// What the model tells its window: drawn again; Show: the menu (true)
	// or a call being dialled (false); Close: the window closes (x on the
	// first column); Sound: a menu's sound by name (tones' MenuSounds).
	Changed func()
	Show    func(on bool)
	Close   func()
	Sound   func(name string)
	// ChooseFile shows the window's chooser of files of a kind ("image":
	// pictures) and gives the path chosen to done (not called: none
	// chosen). Nil: the path is typed in the field.
	ChooseFile func(kind string, done func(path string))
	// Chooses: the kinds ChooseFile has a chooser of (nil: all; a window's
	// files and folders, not the system's contacts or its settings).
	Chooses func(kind string) bool

	share func(file string) // the skin's sharing (SetShare; nil: none, an item that shares is done as any)

	lis       *menus.MenuListener // how it hears the menu (Listen)
	hovers    hoverQueue          // Hover and Unhover, one after another
	previewID uint64
	pic       picture // our video, while a column with Camera is open
	noClose   bool    // no x on the first column
	pointed   pointed // where the pointer was last (Point)
	asked     bool    // a view draws our video (Picture)
}

// pointed is the item the pointer was on, in the column on top then (its
// path).
type pointed struct {
	col string
	i   int
}

// Column is a column of the menu: its path (the keys from the first
// column), its items and the one chosen.
type Column struct {
	Keys  []string
	Items []menus.Item
	Cur   int
}

// Own is an item of the window's own at the first column's end.
type Own struct {
	Key, Text string
	Do        func()
}

type flash struct {
	text  string
	until time.Time
}

// How long a flash stays (an item's own after it is done; the core's, a
// reason it could not be done, longer: to be read), and how long items
// blink.
const (
	flashTime  = 1200 * time.Millisecond
	reasonTime = 3 * time.Second
	BlinkEvery = 90 * time.Millisecond
	BlinkTime  = 8 * BlinkEvery
)

// NewMenu is the menu at its first column, own items at its end; it hears
// the core's menu (menus.ListenMenu) beside other views (the tray's, the
// window's: each a model of its own).
func NewMenu(own []Own) *Menu { return newMenu(own, false) }

// NewClassicMenu builds the columns shared by the classic window and terminal.
func NewClassicMenu() *Menu { return newMenu(nil, true) }

func newMenu(own []Own, classic bool) *Menu {
	m := &Menu{classic: classic, own: own, flashes: map[string]flash{}, blink: map[string]time.Time{}}
	m.cols = []Column{m.columnAt(nil, "")}
	m.Listen()
	return m
}

// Listen makes the model hear the core's menu again (Stop: it heard no
// more while Say's window showed the menu instead); hearing it: nothing.
func (m *Menu) Listen() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.lis == nil {
		m.lis = menus.ListenMenu(events{m})
	}
}

// Stop: the model hears the core's menu no more (Say's window shows it
// instead: the classic skin's).
func (m *Menu) Stop() {
	m.mu.Lock()
	l := m.lis
	m.lis = nil
	m.asked = false
	stop := m.pic.stop
	m.pic = picture{}
	m.mu.Unlock()
	if l != nil {
		l.Stop()
	}
	stopPreview(stop)
}

// Use: the user acts in this model's view (a key, a click, the window
// shown): the menu's answers come to it.
func (m *Menu) Use() {
	m.mu.Lock()
	l := m.lis
	m.mu.Unlock()
	if l != nil {
		l.Use()
	}
}

// shown tells the core which column the model shows on top (its path).
func (m *Menu) shown(path string) {
	m.mu.Lock()
	l := m.lis
	m.mu.Unlock()
	if l != nil {
		l.Shown(path)
	}
}

// NoClose takes x off the first column (a phone's: nothing to close).
func (m *Menu) NoClose() {
	m.mu.Lock()
	m.noClose = true
	m.mu.Unlock()
	m.refresh()
}

// Columns is the menu as it is now (a copy): the first column first.
func (m *Menu) Columns() []Column {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.columnsLocked()
}
func (m *Menu) columnsLocked() []Column {
	out := make([]Column, len(m.cols))
	for i, c := range m.cols {
		out[i] = Column{Keys: append([]string(nil), c.Keys...), Items: cloneItems(c.Items), Cur: c.Cur}
	}
	return out
}

// Editing is the field being typed in (its key) and what is typed; ok
// false: none.
func (m *Menu) Editing() (key, text string, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.editing {
		return "", "", false
	}
	it, _ := m.currentLocked()
	return it.Key, m.edit, true
}

// Shown is what an item reads now, its mark aside (Mark): "<" and "x"
// for back and close, its flash, its Confirm while pressed once, a field's
// value (its placeholder while empty), else its text; gone: it blinks and
// is gone this moment (as the window's, every BlinkEvery).
func (m *Menu) Shown(col int, it menus.Item) (text string, gone bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.shownLocked(m.pathKey(col, it.Key), it)
}

func (m *Menu) shownLocked(key string, it menus.Item) (text string, gone bool) {
	f, flashing := m.flashes[key]
	switch {
	case it.Back, it.Close:
		text = Sign(it)
	case it.Confirm != "" && key != "" && m.armed == key: // no key: a column not open, shown beside
		text = it.Confirm
	case !it.Busy && flashing && time.Now().Before(f.until):
		text = f.text
	default:
		text = Reads(it)
	}
	since, ok := m.blink[key]
	el := time.Since(since)
	return text, ok && el < BlinkTime && int(el/BlinkEvery)%2 == 0
}

// Typed is what a field shows while chosen (no placeholder): what is being
// typed in it, else its value.
func (m *Menu) Typed(it menus.Item) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if cur, ok := m.currentLocked(); m.editing && ok && cur.Key == it.Key {
		return m.edit
	}
	if it.Field == nil {
		return ""
	}
	return it.Field.Value + it.Field.Suffix
}

// Trash is the delete's sign under the line (its first press reads "Delete
// forever", the second deletes): the font's own trash can. Copy is the sign
// of what copies: two squares.
const (
	Trash = "🗑"
	Copy  = "⧉"
)

// Turning is the sign of an item being made ready (Busy) at this moment, a
// disc half full that turns: who draws it asks for the next (Turn).
func Turning() string {
	return []string{"◐", "◓", "◑", "◒"}[time.Now().UnixMilli()/turnEvery.Milliseconds()%4]
}

const turnEvery = 150 * time.Millisecond

// Turn has the menu drawn again soon: something on it turns.
func (m *Menu) Turn() {
	if m.turning.CompareAndSwap(false, true) {
		time.AfterFunc(turnEvery, func() {
			m.turning.Store(false)
			m.changed()
		})
	}
}

// Sign is what an item without words reads, in every menu: "<" back, "x"
// close, "+" add, the trash can, the two squares of what copies (our
// card given away too; "": the item reads its text).
func Sign(it menus.Item) string {
	switch {
	case it.Back:
		return "<"
	case it.Close:
		return "x"
	case it.Text != "":
	case it.Act == menus.ActAdd:
		return "+"
	case it.Act == menus.ActDelete:
		return Trash
	case it.Act == ActEdit:
		return "✎"
	case it.Act == ActDone:
		return "✓"
	case it.Act == menus.ActQR:
		return "▦"
	case it.Act == menus.ActShare, it.Act == menus.ActCopy:
		return Copy
	}
	return ""
}

// Reads is what an item reads of itself: its sign, a field's value (its
// placeholder while empty), its text.
func Reads(it menus.Item) string {
	switch {
	case Sign(it) != "":
		return Sign(it)
	case Slides(it):
		return SlideReads(it, "─", "●")
	case it.Field != nil && it.Field.Value == "":
		return it.Field.Placeholder
	case it.Field != nil:
		return it.Field.Value + it.Field.Suffix
	}
	return it.Text
}

// Mark is the mark before an item's text: ✓ for a switch on, x for one off,
// ✓ for a tick and what saves, ● for what is there, not, or being asked ("": none).
func Mark(it menus.Item) string {
	switch {
	case it.State == menus.SwitchOff:
		return "x"
	case it.State == menus.SwitchOn, it.Act == menus.ActSave, it.Tick:
		return "✓"
	case it.Online, it.Offline, it.Asking:
		return "●"
	}
	return ""
}

// NavFrom is the first of the items under the line (+, <, x) at a
// column's end (-1: none).
func NavFrom(items []menus.Item) int {
	n := -1
	for i := len(items) - 1; i >= 0 && (items[i].Bottom || items[i].Back || items[i].Close); i-- {
		n = i
	}
	if n == 0 {
		return -1 // only the line's items: no line
	}
	return n
}

// Status is where a call being dialled is (dialing false: none).
func (m *Menu) Status() (text string, dialing bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status, m.dialing
}

// Next is the column the chosen item opens, shown beside it before it is
// opened (ok false: it opens none, or none now: a field typed in, an item
// not to be chosen; a folder without folders shows nothing).
func (m *Menu) Next() (c Column, ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	it, ok := m.currentLocked()
	if !ok || m.editing || !it.Opens || it.Off {
		return Column{}, false
	}
	keys := append(append([]string(nil), m.cols[len(m.cols)-1].Keys...), it.Key)
	c = m.columnAt(keys, "")
	if it.Leaf && onlyNav(c.Items) {
		c.Items, c.Cur = nil, 0
	}
	return c, true
}

// Whole reports whether the camera shown (Camera) is shown whole: a picture
// is taken from it.
func (m *Menu) Whole() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, c := range m.cols {
		if c.Cur < len(c.Items) && c.Items[c.Cur].Whole {
			return true
		}
	}
	return false
}

// Camera reports whether a column opened from an item with Camera is open
// (ghost mode's Appearance: our video over it).
func (m *Menu) Camera() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cameraWantedLocked()
}

// SetVisible: the view shows the menu (true) or not (a call, the call's
// status, the panel closed, the window hidden or minimized): what the cursor
// is on is heard only while it shows (Hover), and our camera is on only then.
func (m *Menu) SetVisible(on bool) {
	m.mu.Lock()
	m.hidden = !on
	m.mu.Unlock()
	m.hover()
	m.camera()
}

// ---- what the user does ----

// Up and Down move the cursor in the column on top.
func (m *Menu) Up()   { m.move(-1) }
func (m *Menu) Down() { m.move(1) }

func (m *Menu) move(d int) {
	m.Use()
	m.mu.Lock()
	set := m.setFieldLocked()
	top := &m.cols[len(m.cols)-1]
	from := top.Cur
	top.Cur = step(top.Items, top.Cur, d)
	m.armed = ""
	moved := top.Cur != from
	if moved {
		m.soundLocked("move")
	}
	m.mu.Unlock()
	m.selectionChanged(set)
}

// Choose puts the cursor on item i of the column on top (the pointer came
// onto it).
func (m *Menu) Choose(i int) {
	m.Use()
	m.mu.Lock()
	top := &m.cols[len(m.cols)-1]
	if i == top.Cur || !choosable(top.Items, i) {
		m.mu.Unlock()
		return
	}
	set := m.setFieldLocked()
	top.Cur = i
	m.armed = ""
	m.soundLocked("move") // the pointer moved onto it: heard as the keys' move
	m.mu.Unlock()
	m.selectionChanged(set)
}

// A field may update a draft without notifying any other view. Rebuild
// the snapshot before the next keystroke can start from the old value.
func (m *Menu) selectionChanged(set func()) {
	m.playSound()
	if set != nil {
		set()
		m.refresh()
		return
	}
	m.hover()
	m.changed()
}

// SetShare is the skin's sharing of a file (AirDrop, Messages: the
// system's; nil: none, an item that shares done as any: its Do).
func (m *Menu) SetShare(f func(file string)) {
	m.mu.Lock()
	m.share = f
	m.mu.Unlock()
}

// Point is the pointer on item i of the column on top (moved): it is
// chosen as the pointer comes onto it. A column just opened under the
// pointer keeps its own item chosen (Start) until the pointer leaves the
// one it was on.
func (m *Menu) Point(i int) {
	m.mu.Lock()
	top := m.cols[len(m.cols)-1]
	at := pointed{strings.Join(top.Keys, "\x00"), i}
	was := m.pointed
	m.pointed = at
	m.mu.Unlock()
	if at.col == was.col && i != was.i {
		m.Choose(i)
	}
}

// Click chooses and activates an action. A classic text field takes
// focus without submitting or advancing to the next row.
func (m *Menu) Click(i int) {
	m.mu.Lock()
	items := m.cols[len(m.cols)-1].Items
	ok := choosable(items, i)
	focus := ok && m.classic && Types(items[i]) && !m.choosesLocked(items[i].Field.Choose)
	m.mu.Unlock()
	if !ok {
		return
	}
	m.Choose(i)
	if !focus {
		m.Enter()
	}
}

// Away is a click on nothing of the menu: what was typed in the field is
// set, a first press taken back.
func (m *Menu) Away() {
	m.Use()
	m.mu.Lock()
	set := m.setFieldLocked()
	m.armed = ""
	m.mu.Unlock()
	if set != nil {
		set()
		m.refresh()
	}
	m.changed()
}

// ClickIn is a click on item i of column col, the columns shown side by
// side: on top, chosen and entered; to its left, back to that column at
// the item (a form to fill blinks first); the one to its right (Next),
// the chosen item opened, at the item.
func (m *Menu) ClickIn(col, i int) {
	m.mu.Lock()
	n := len(m.cols)
	m.mu.Unlock()
	switch {
	case col == n-1:
		m.Click(i)
	case col == n:
		m.Enter()
		m.mu.Lock()
		if len(m.cols) == n+1 && choosable(m.cols[n].Items, i) {
			m.cols[n].Cur = i
		}
		m.mu.Unlock()
		m.hover()
		m.changed()
	case col >= 0 && col < n-1:
		m.Use()
		m.mu.Lock()
		set := m.setFieldLocked()
		var leave []func()
		if m.mayLeaveLocked() {
			for len(m.cols) > col+1 {
				leave = append(leave, m.popLocked())
			}
			if choosable(m.cols[col].Items, i) {
				m.cols[col].Cur = i
			}
			m.soundLocked("back")
		}
		m.mu.Unlock()
		m.playSound()
		if set != nil {
			set()
		}
		for _, f := range leave {
			f()
		}
		m.refresh()
	}
}

// Open shows the column at keys in place of the one shown, as a click in a
// view that has the first columns side by side (tabs, a tab's parts, the
// part chosen): the columns on the way to it stay open, the others are left
// (a form to fill blinks first), the new ones entered. An item on the way
// that opens none is only chosen. heard: with one sound (not where the view
// itself goes on to a tab's part). It reports whether the column is shown.
func (m *Menu) Open(keys []string, heard bool) bool {
	m.Use()
	m.mu.Lock()
	d := 0
	for d < len(keys) && d+1 < len(m.cols) && m.cols[d+1].Keys[d] == keys[d] {
		d++
	}
	if d == len(keys) && len(m.cols) == d+1 {
		m.mu.Unlock()
		return true
	}
	if len(m.cols) > d+1 && !m.mayLeaveLocked() {
		m.mu.Unlock()
		m.playSound()
		return false
	}
	set := m.setFieldLocked()
	m.armed = ""
	var leave []func()
	for len(m.cols) > d+1 {
		leave = append(leave, m.popLocked())
	}
	m.mu.Unlock()
	if set != nil {
		set()
	}
	for _, f := range leave {
		f()
	}
	if len(leave) > 0 {
		m.refresh() // what was set or left may have changed the column under it
	}
	name := "open"
	for d < len(keys) {
		add, ok := m.openNext(keys[d])
		if !ok {
			break
		}
		if add {
			name = "add"
		}
		d++
	}
	if heard {
		m.sound(name)
	}
	m.refresh()
	return d == len(keys)
}

// openNext chooses item key of the column on top and opens its column (ok
// false: it opens none); add: the item adds (+).
func (m *Menu) openNext(key string) (add, ok bool) {
	m.mu.Lock()
	top := &m.cols[len(m.cols)-1]
	i := slices.IndexFunc(top.Items, func(it menus.Item) bool { return it.Key == key })
	if !choosable(top.Items, i) {
		m.mu.Unlock()
		return false, false
	}
	top.Cur = i
	it := top.Items[i]
	if !it.Opens || it.Off || it.Busy || it.Field != nil {
		m.mu.Unlock()
		return false, false
	}
	path := m.pathLocked(key)
	col := m.columnAt(append(append([]string(nil), top.Keys...), key), "")
	ok = !it.Leaf || !onlyNav(col.Items)
	if ok {
		m.cols = append(m.cols, col)
	}
	m.mu.Unlock()
	if ok {
		m.shown(path) // first: a way down the core opens on entering goes from here
	}
	menus.MenuEnter(path)
	return it.Act == menus.ActAdd, ok
}

// Enter does the item chosen: a field typed in (or what was typed set, or
// done), a column opened, an item done (a delete pressed twice), < and x.
func (m *Menu) Enter() {
	m.Use()
	m.mu.Lock()
	it, ok := m.currentLocked()
	if !ok {
		m.mu.Unlock()
		return
	}
	path := m.pathLocked(it.Key)
	top := &m.cols[len(m.cols)-1]
	var act func()
	switch {
	case it.Busy: // pressed already
	case it.Share && m.share != nil:
		share := m.share
		act = func() {
			menus.MenuReady(path, func() {
				if !m.stillAt(path) || m.isHidden() {
					return // left meanwhile
				}
				if file, err := menus.MenuShare(path); err == nil {
					share(file)
				}
			})
		}
		m.soundLocked("open")
	case it.Field != nil && m.choosesLocked(it.Field.Choose) && !m.editing:
		choose, kind := m.ChooseFile, it.Field.Choose
		act = func() { choose(kind, func(v string) { menus.MenuSet(path, v) }) }
		m.soundLocked("open")
	case it.Field != nil && it.Field.Submit:
		// A field that does something with its value (an address called):
		// done with what was typed, or what it holds; empty again.
		v := strings.TrimSpace(it.Field.Value)
		if m.editing {
			v = strings.TrimSpace(m.edit)
		}
		m.editing, m.edit = false, ""
		act = func() { menus.MenuSet(path, v) }
		m.soundLocked("set")
	case it.Field != nil: // set, and on to the next line
		act = m.setFieldLocked()
		top.Cur = step(top.Items, top.Cur, 1)
		m.soundLocked("set")
	case it.Back:
		if m.mayLeaveLocked() {
			act = m.popLocked()
			m.soundLocked("back")
		}
	case it.Close:
		act = m.closeLocked(it.CloseTo)
	case m.ownLocked(it.Key) != nil:
		act = m.ownLocked(it.Key)
	case it.Off: // not to be chosen (this device): not opened either
		m.blinkLocked(path)
	case it.About: // what it is for; → opens what tells about it (Further)
		m.armed = ""
		m.soundLocked(it.Sound)
		act = func() { menus.MenuDo(path) }
	case it.Opens:
		keys := append(append([]string(nil), top.Keys...), it.Key)
		col := m.columnAt(keys, "")
		if it.Leaf && onlyNav(col.Items) {
			act = func() { menus.MenuEnter(path) }
			break
		}
		m.cols = append(m.cols, col)
		if it.Act == menus.ActAdd {
			m.soundLocked("add")
		} else {
			m.soundLocked("open")
		}
		act = func() {
			m.shown(path) // first: a way down the core opens on entering goes from here
			menus.MenuEnter(path)
		}
	case it.Does && it.Confirm != "" && m.armed != path:
		m.armed = path // pressed once: it reads its Confirm
		m.soundLocked("arm")
	case it.Does:
		m.armed = ""
		act = func() {
			menus.MenuReady(path, func() {
				if m.stillAt(path) {
					m.done(path, it)
				}
			})
		}
	}
	m.mu.Unlock()
	m.playSound()
	if act != nil {
		act()
	}
	m.refresh()
}

// Further opens the chosen item's column (→ on one About: Enter does it).
func (m *Menu) Further() {
	m.Use()
	m.mu.Lock()
	it, ok := m.currentLocked()
	m.mu.Unlock()
	if !ok || !it.Opens || it.Off || it.Busy {
		return
	}
	if _, opened := m.openNext(it.Key); opened {
		m.mu.Lock()
		m.soundLocked("open")
		m.mu.Unlock()
		m.playSound()
	}
	m.refresh()
}

// stillAt: the column with the item at path is the one on top.
func (m *Menu) stillAt(path string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	top := m.cols[len(m.cols)-1]
	return slices.ContainsFunc(top.Items, func(it menus.Item) bool { return m.pathLocked(it.Key) == path })
}

func (m *Menu) isHidden() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hidden
}

// done does the item at path: its sound, its flash.
func (m *Menu) done(path string, it menus.Item) {
	m.mu.Lock()
	m.soundLocked(it.Sound)
	m.flashLocked(path, it)
	m.mu.Unlock()
	m.playSound()
	menus.MenuDo(path)
}

// flashLocked shows the item's flash for a moment after it is done.
func (m *Menu) flashLocked(path string, it menus.Item) {
	if it.Flash != "" {
		m.flashes[path] = flash{it.Flash, time.Now().Add(flashTime)}
		time.AfterFunc(flashTime+50*time.Millisecond, m.changed)
	}
}

// Back leaves the column on top (Esc, ←), what was typed in its field set:
// a form with fields to fill blinks them first.
func (m *Menu) Back() {
	m.Use()
	m.mu.Lock()
	leave := len(m.cols) > 1 && m.mayLeaveLocked() // with what is typed
	set := m.setFieldLocked()
	m.armed = ""
	var pop func()
	if leave {
		pop = m.popLocked()
		m.soundLocked("back")
	}
	m.mu.Unlock()
	m.playSound()
	if set != nil {
		set()
	}
	if pop != nil {
		pop()
	}
	m.refresh()
}

// Type is a character typed: into the field chosen (typed in at once), or
// a jump to the item that starts with it.
func (m *Menu) Type(r rune) {
	m.Use()
	m.mu.Lock()
	m.armed = ""
	it, ok := m.currentLocked()
	switch {
	case !ok:
	case Slides(it): // nothing is typed in it
	case it.Field != nil:
		m.editLocked(it, string(r), false)
		m.soundLocked("type")
	default:
		m.jumpLocked(r)
	}
	preview := m.previewLocked(it, ok)
	m.mu.Unlock()
	m.playSound()
	preview()
	m.changed()
}

// previewLocked is what tells the field chosen (it, ok: currentLocked's)
// what is being typed in it, where it previews (menus.Field.Preview);
// nothing to do otherwise.
func (m *Menu) previewLocked(it menus.Item, ok bool) func() {
	if !ok || it.Field == nil || !it.Field.Preview || !m.editing {
		return func() {}
	}
	path, v := m.pathLocked(it.Key), strings.TrimSpace(m.edit)
	return func() { menus.MenuPreview(path, v) }
}

// unpreviewLocked is what gives a preview up as the typing stops with
// nothing set: the field's value previewed again.
func (m *Menu) unpreviewLocked() func() {
	it, ok := m.currentLocked()
	if !ok || it.Field == nil || !it.Field.Preview || !m.editing {
		return func() {}
	}
	path, v := m.pathLocked(it.Key), it.Field.Value
	return func() { menus.MenuPreview(path, v) }
}

// Backspace takes the last character typed back; outside a field it goes
// back a column.
func (m *Menu) Backspace() {
	m.Use()
	m.mu.Lock()
	it, ok := m.currentLocked()
	if !ok || !Types(it) {
		m.mu.Unlock()
		m.Back()
		return
	}
	m.armed = ""
	if m.editLocked(it, "", true) {
		m.soundLocked("type")
	}
	preview := m.previewLocked(it, ok)
	m.mu.Unlock()
	m.playSound()
	preview()
	m.changed()
}

// Paste is text pasted: into the field chosen, else an address to call.
func (m *Menu) Paste(s string) {
	m.Use()
	m.mu.Lock()
	it, ok := m.currentLocked()
	field := ok && Types(it)
	preview := func() {}
	if field {
		m.editLocked(it, strings.ReplaceAll(strings.TrimSpace(s), "\n", " "), false)
		preview = m.previewLocked(it, ok)
	}
	m.mu.Unlock()
	preview()
	if !field {
		menus.MenuPaste(s)
	}
	m.changed()
}

// ToFirst goes back to the first column, every column left (the window
// shown again from the start).
func (m *Menu) ToFirst() {
	m.Use()
	m.mu.Lock()
	set := m.setFieldLocked()
	var leave []func()
	for len(m.cols) > 1 {
		leave = append(leave, m.popLocked())
	}
	m.armed = ""
	m.mu.Unlock()
	if set != nil {
		set()
	}
	for _, f := range leave {
		f()
	}
	m.refresh()
}

// ---- a field typed in natively (the system skin's) ----

// LookupDial uses the current dial field so both desktop layouts keep the
// same opt-in, warning and navigation as the shared address menu.
func (m *Menu) LookupDial(raw string, ghost bool) {
	raw = strings.TrimSpace(raw)
	if ghost || !menus.CanLookupService(raw) {
		return
	}
	cs := m.Columns()
	if len(cs) == 0 || len(cs) > 2 {
		return
	}
	m.SetField(append(slices.Clone(cs[len(cs)-1].Keys), "dial"), raw, true)
}

// SetField sets the field at keys to v; one that does something with its
// value (an address called) only when done (Return).
func (m *Menu) SetField(keys []string, v string, done bool) {
	m.Use()
	if len(keys) == 0 {
		return
	}
	m.mu.Lock()
	col := m.columnAt(keys[:len(keys)-1], "")
	m.mu.Unlock()
	for _, it := range col.Items {
		if it.Key != keys[len(keys)-1] || it.Field == nil {
			continue
		}
		if it.Field.Submit {
			if !done && it.Field.Preview {
				menus.MenuPreview(pathOf(keys), v)
				return
			}
			if !done || strings.TrimSpace(v) == "" {
				return
			}
			v = strings.TrimSpace(v)
		} else if v == it.Field.Value {
			return
		}
		menus.MenuSet(pathOf(keys), v)
		if done || !it.Field.Typed { // not at each letter
			m.sound("set")
		}
		m.refresh() // the menu as it is with it now (a form asked whether it is filled)
	}
}

func (m *Menu) sound(name string) {
	m.mu.Lock()
	m.soundLocked(name)
	m.mu.Unlock()
	m.playSound()
}

func pathOf(keys []string) string {
	if len(keys) == 0 {
		return "[]"
	}
	b, _ := json.Marshal(keys)
	return string(b)
}

// ---- the menu's own answers (menus.MenuEvents) ----

type events struct{ m *Menu }

func (e events) Changed() { e.m.refresh() }

// Navigate: the core opened a column itself (a form's new part) or went
// back where a way down began.
func (e events) Navigate(path string) {
	var keys []string
	if json.Unmarshal([]byte(path), &keys) != nil {
		return
	}
	e.m.goTo(keys)
}

// Go shows the column at keys (from the first column down), each column
// at the next one's item, their Enter not done; the core told where.
func (m *Menu) Go(keys []string) {
	m.goTo(keys)
	m.shown(pathOf(keys))
}

func (m *Menu) goTo(keys []string) {
	m.mu.Lock()
	unpreview := m.unpreviewLocked()
	m.editing, m.edit, m.armed = false, "", ""
	m.cols = m.columnsFor(keys, "")
	m.went = len(keys) > 1
	m.mu.Unlock()
	unpreview()
	m.hover()
	m.changed()
}

// wentIn tells once whether the core went to a part's place since asked.
func (m *Menu) wentIn() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	went := m.went
	m.went = false
	return went
}

func (e events) Flash(key, text string) {
	m := e.m
	m.mu.Lock()
	m.flashes[m.pathLocked(key)] = flash{text, time.Now().Add(reasonTime)}
	m.mu.Unlock()
	time.AfterFunc(reasonTime+50*time.Millisecond, m.changed)
	m.changed()
}

func (e events) Blink(key string) {
	m := e.m
	m.mu.Lock()
	m.blinkLocked(m.pathLocked(key))
	m.mu.Unlock()
	m.playSound()
}

func (e events) Show(on bool) {
	m := e.m
	m.mu.Lock()
	m.dialing = !on
	if on {
		m.status = ""
	}
	show := m.Show
	m.mu.Unlock()
	if show != nil {
		show(on)
	}
	m.hover()
	m.changed()
}

func (e events) Dialled() {
	m := e.m
	d, _ := dialing() // kept as it reads: a reason stays a moment after the call is dialled no more
	m.mu.Lock()
	m.status = d.Text()
	m.mu.Unlock()
	m.changed()
}

// ---- inside ----

// Remove page headings before calculating cursor positions and dividers.
// The items belong to this column, decoded from its own menu response.
func (m *Menu) visibleItems(items []menus.Item) []menus.Item {
	// A pairing code has one action. Only advertise sharing when the
	// current window can hand the code to a system share sheet.
	for i := range items {
		it := &items[i]
		if it.Key == "copy-code" && it.Share {
			it.Share = !m.classic && m.share != nil
			if it.Share {
				it.Icon, it.Text, it.Flash = "share", lang.T(lang.SyncShareCode), ""
			}
		}
	}
	if !m.classic {
		return items
	}
	return slices.DeleteFunc(items, func(it menus.Item) bool {
		return it.Role == menus.RoleSection || it.Role == menus.RoleTitle
	})
}

// columnAt is the column at keys, at the item key (else its Start item);
// the first column with the own items at its end, before x.
func (m *Menu) columnAt(keys []string, at string) Column {
	b, _ := json.Marshal(keys)
	if keys == nil {
		b = []byte("[]")
	}
	var items []menus.Item
	if js, err := menus.Menu(string(b)); err == nil {
		json.Unmarshal([]byte(js), &items)
	}
	items = m.visibleItems(items)
	shown := items[:0:0]
	for _, it := range items {
		// Invitations already have a separate clipboard action.
		if it.Icon == "share" && it.Share && m.share == nil {
			continue
		}
		// A file to choose with no chooser here: a line of its
		// placeholder opening the core's folders and files.
		if it.Field != nil && it.Field.Choose != "" && it.Opens && !m.choosesLocked(it.Field.Choose) {
			it.Text, it.Field = it.Field.Placeholder, nil
		}
		shown = append(shown, it)
	}
	items = shown
	if len(keys) == 0 && len(m.own) > 0 {
		at := len(items)
		for at > 0 && (items[at-1].Close || items[at-1].Back || items[at-1].Bottom) {
			at--
		}
		var own []menus.Item
		for i, o := range m.own {
			own = append(own, menus.Item{Key: o.Key, Text: o.Text, Does: true, Apart: i == 0}) // a block of their own
		}
		items = append(items[:at:at], append(own, items[at:]...)...)
	}
	if len(keys) == 0 && m.noClose {
		kept := items[:0:0]
		for _, it := range items {
			if !it.Close {
				kept = append(kept, it)
			}
		}
		items = kept
	}
	c := Column{Keys: append([]string{}, keys...), Items: items}
	for i, it := range items {
		if at != "" && it.Key == at || at == "" && it.Start {
			c.Cur = i
			break
		}
	}
	c.Cur = nearest(items, c.Cur)
	return c
}

// refresh builds every column again from its path, each at the item it was
// on (by its key); a column whose item is gone closes.
func (m *Menu) refresh() {
	m.mu.Lock()
	before := m.navigationLocked()
	var cols []Column
	for i, c := range m.cols {
		key := ""
		if c.Cur >= 0 && c.Cur < len(c.Items) {
			key = c.Items[c.Cur].Key
		}
		if i > 0 {
			parent := cols[i-1]
			if !hasOpener(parent.Items, c.Keys[len(c.Keys)-1]) {
				break
			}
		}
		n := m.columnAt(c.Keys, key)
		if key != "" && !hasItem(n.Items, key) {
			n.Cur = nearest(n.Items, min(c.Cur, max(0, len(n.Items)-1)))
		}
		cols = append(cols, n)
	}
	m.cols = cols
	unpreview := func() {}
	if m.editing {
		if it, ok := m.currentLocked(); !ok || it.Field == nil || it.Key != before.Selected || !slices.Equal(before.Path, cols[len(cols)-1].Keys) {
			m.editing, m.edit, m.cursor = false, "", 0
			// the field typed in is gone: its preview given up (an error if
			// it previews nothing, or is no more: nothing to give up)
			path := pathOf(append(slices.Clone(before.Path), before.Selected))
			unpreview = func() { menus.MenuPreview(path, "") }
		}
	}
	m.mu.Unlock()
	unpreview()
	m.hover()
	m.changed()
}

func hasOpener(items []menus.Item, key string) bool {
	for _, it := range items {
		if it.Key == key && it.Opens {
			return true
		}
	}
	return false
}

func (m *Menu) currentLocked() (menus.Item, bool) {
	top := m.cols[len(m.cols)-1]
	if top.Cur < 0 || top.Cur >= len(top.Items) {
		return menus.Item{}, false
	}
	return top.Items[top.Cur], true
}

// pathLocked is the path (JSON) of item key in the column on top.
func (m *Menu) pathLocked(key string) string {
	keys := append(append([]string(nil), m.cols[len(m.cols)-1].Keys...), key)
	b, _ := json.Marshal(keys)
	return string(b)
}

// pathKey is the path of item key in column col.
func (m *Menu) pathKey(col int, key string) string {
	if col < 0 || col >= len(m.cols) {
		return ""
	}
	keys := append(append([]string(nil), m.cols[col].Keys...), key)
	b, _ := json.Marshal(keys)
	return string(b)
}

// setFieldLocked ends typing in the field chosen: what sets it (nil: none,
// or nothing changed).
func (m *Menu) setFieldLocked() func() {
	if !m.editing {
		return nil
	}
	m.editing = false
	it, ok := m.currentLocked()
	v := strings.TrimSpace(m.edit)
	m.edit = ""
	if !ok || it.Field == nil || it.Field.Submit || v == it.Field.Value {
		return nil
	}
	path := m.pathLocked(it.Key)
	return func() { menus.MenuSet(path, v) }
}

// popLocked closes the column on top: what tells the core (its Leave).
func (m *Menu) popLocked() func() {
	top := m.cols[len(m.cols)-1]
	m.cols = m.cols[:len(m.cols)-1]
	m.armed = ""
	b, _ := json.Marshal(top.Keys)
	parent := m.cols[len(m.cols)-1].Keys
	pb, _ := json.Marshal(parent)
	if parent == nil {
		pb = []byte("[]")
	}
	return func() {
		menus.MenuLeave(string(b))
		m.shown(string(pb))
	}
}

// closeLocked is x: back to the first column, or the window closed from it.
func (m *Menu) closeLocked(to string) func() {
	if len(m.cols) == 1 {
		m.soundLocked("close")
		return m.Close
	}
	if !m.mayLeaveLocked() {
		return nil
	}
	var leave []func()
	for len(m.cols) > 1 && !(to != "" && hasItem(m.cols[len(m.cols)-1].Items, to)) { // to the first, or back to where to is
		leave = append(leave, m.popLocked())
	}
	m.soundLocked("close")
	return func() {
		for _, f := range leave {
			f()
		}
	}
}

func (m *Menu) ownLocked(key string) func() {
	if len(m.cols) != 1 {
		return nil
	}
	for _, o := range m.own {
		if o.Key == key {
			return o.Do
		}
	}
	return nil
}

// mayLeaveLocked reports whether the column on top may be left: yes, unless
// it is a form with a group of fields none filled (Need) and this is the
// first try, which makes them blink instead.
func (m *Menu) mayLeaveLocked() bool {
	need, form := m.unfilledLocked()
	if len(need) == 0 || m.needFor == form {
		m.needFor = ""
		return true
	}
	m.needFor = form
	for _, k := range need {
		m.blinkLocked(m.pathLocked(k))
	}
	return false
}

// unfilledLocked is the column on top's fields of the groups to fill that
// are empty (their keys; none: it may be left), the column a form by its
// path.
func (m *Menu) unfilledLocked() (need []string, form string) {
	top := m.cols[len(m.cols)-1]
	cur, _ := m.currentLocked()
	filled := map[string]bool{}
	group := func(it menus.Item) string {
		if it.Field != nil {
			return it.Field.Need
		}
		return it.Need
	}
	for _, it := range top.Items {
		g := group(it)
		if g == "" {
			continue
		}
		if it.Field == nil {
			filled[g] = filled[g] || it.Filled
			continue
		}
		filled[g] = filled[g] || m.valueLocked(it, cur.Key) != ""
	}
	for _, it := range top.Items {
		if g := group(it); g != "" && !filled[g] {
			need = append(need, it.Key)
		}
	}
	return need, strings.Join(top.Keys, "/")
}

// valueLocked is field it's value as it is now (what is being typed in the
// one chosen, cur).
func (m *Menu) valueLocked(it menus.Item, cur string) string {
	if m.editing && it.Key == cur {
		return strings.TrimSpace(m.edit)
	}
	return it.Field.Value
}

// Unfinished reports whether the column on top is a form not filled as it
// must be (a group to fill empty) with something typed in it: left, what is
// typed is lost (a system look asks first, then Discard). A person's card
// is none: its lines are written as they are left.
func (m *Menu) Unfinished() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.cols) < 2 {
		return false
	}
	need, form := m.unfilledLocked()
	if len(need) == 0 || m.needFor == form {
		return false
	}
	cur, _ := m.currentLocked()
	typed := false
	for _, it := range m.cols[len(m.cols)-1].Items {
		if it.Field != nil && it.Field.Card {
			return false
		}
		if it.Field != nil && it.Field.Max == 0 && m.valueLocked(it, cur.Key) != "" {
			typed = true
		}
	}
	return typed
}

// Discard: the form on top (Unfinished) is left at the next try, what is
// typed in it lost.
func (m *Menu) Discard() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.cols) > 1 {
		_, m.needFor = m.unfilledLocked()
	}
}

// blinkLocked makes the item at path blink (and the window drawn while it
// does).
func (m *Menu) blinkLocked(path string) {
	m.soundLocked("no")
	m.blink[path] = time.Now()
	go func() {
		t := time.NewTicker(45 * time.Millisecond)
		defer t.Stop()
		end := time.After(BlinkTime + 50*time.Millisecond)
		for {
			select {
			case <-t.C:
				m.changed()
			case <-end:
				m.changed()
				return
			}
		}
	}()
}

// jumpLocked moves to the next item whose text starts with what was typed
// (letters typed within a second make a word; one letter again: the next
// item with it).
func (m *Menu) jumpLocked(r rune) {
	now := time.Now()
	if now.Sub(m.typedAt) > time.Second {
		m.typed = ""
	}
	m.typedAt = now
	m.typed += strings.ToLower(string(r))
	top := &m.cols[len(m.cols)-1]
	n := len(top.Items)
	from := top.Cur
	if utf8.RuneCountInString(m.typed) == 1 {
		from++
	}
	for d := 0; d < n; d++ {
		i := (from + d) % n
		if choosable(top.Items, i) && strings.HasPrefix(strings.ToLower(top.Items[i].Text), m.typed) {
			if top.Cur != i {
				m.soundLocked("move")
			}
			top.Cur = i
			return
		}
	}
}

// hover tells the core the cursor left the item it was on and came onto
// the one chosen (a voice heard while it is chosen), once it moved: a key,
// a click, the menu built again, the menu shown or not. They are done one
// after another, in the order the cursor moved, outside the caller.
func (m *Menu) hover() {
	m.mu.Lock()
	now := ""
	if it, ok := m.currentLocked(); ok && it.Hovers && !m.hidden && !m.dialing {
		now = m.pathLocked(it.Key)
	}
	was := m.hoverAt
	m.hoverAt = now
	m.mu.Unlock()
	if was == now {
		return
	}
	if was != "" {
		m.hovers.add(func() { menus.MenuUnhover(was) })
	}
	if now != "" {
		m.hovers.add(func() { menus.MenuHover(now) })
	}
}

// HoversDone waits for the Hover and Unhover told so far to be done.
func (m *Menu) HoversDone() {
	for {
		m.hovers.mu.Lock()
		idle := !m.hovers.running
		m.hovers.mu.Unlock()
		if idle {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

// hoverQueue does what is added one at a time, in order, in a goroutine of
// its own (none while there is nothing).
type hoverQueue struct {
	mu      sync.Mutex
	fns     []func()
	running bool
}

func (q *hoverQueue) add(f func()) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.fns = append(q.fns, f)
	if !q.running {
		q.running = true
		go q.run()
	}
}

func (q *hoverQueue) run() {
	for {
		q.mu.Lock()
		if len(q.fns) == 0 {
			q.running = false
			q.mu.Unlock()
			return
		}
		f := q.fns[0]
		q.fns = q.fns[1:]
		q.mu.Unlock()
		f()
	}
}

// The menu's sounds: marked under the lock, played after it.
func (m *Menu) soundLocked(name string) { m.sounded = name }

func (m *Menu) playSound() {
	m.mu.Lock()
	name := m.sounded
	m.sounded = ""
	m.mu.Unlock()
	if name != "" && m.Sound != nil {
		m.Sound(name)
	}
}

func (m *Menu) changed() {
	m.camera()
	if m.Changed != nil {
		m.Changed()
	}
}

// ---- our video over a column opened from an item with Camera (ghost
// mode's Appearance) ----

// PictureEvery is how often our video is drawn at most (the tray draws on
// the CPU).
const PictureEvery = time.Second / 15

// Picture is our video while a column opened from an item with Camera is
// on top: its latest frame (RGBA, mirrored); want: the column wants it
// (none come yet: ok false).
// Our video is watched only for a view that asks for it here (one that
// draws it in a picture of its own: the tray's).
func (m *Menu) Picture() (w, h int, rgba []byte, want, ok bool) {
	m.mu.Lock()
	if m.lis == nil { // a late paint after the view went away
		m.mu.Unlock()
		return
	}
	first := !m.asked
	m.asked = true
	w, h, rgba, want, ok = m.pic.w, m.pic.h, m.pic.rgba, m.cameraWantedLocked(), m.pic.rgba != nil
	m.mu.Unlock()
	if first && want {
		m.camera()
	}
	return
}

// cameraWantedLocked reports whether a column was opened from an item with
// Camera.
func (m *Menu) cameraWantedLocked() bool {
	for _, c := range m.cols[:len(m.cols)-1] {
		if c.Cur < len(c.Items) && c.Items[c.Cur].Camera {
			return true
		}
	}
	return false
}

// watchSelf gives our video's frames until stopped (a test has no camera).
var watchSelf = api.WatchSelf

// camera watches our video while it is wanted, and stops when it is not.
func (m *Menu) camera() {
	m.mu.Lock()
	want := m.lis != nil && m.asked && !m.hidden && m.cameraWantedLocked()
	if !want {
		stop := m.pic.stop
		m.pic = picture{}
		m.mu.Unlock()
		stopPreview(stop)
		return
	}
	if m.pic.id != 0 {
		m.mu.Unlock()
		return
	}
	m.previewID++
	id := m.previewID
	m.pic.id = id
	m.mu.Unlock()

	// A watcher may deliver its first frame synchronously, or finish
	// subscribing after this menu has been closed and opened again.
	stop := watchSelf(func(w, h int, rgba []byte) { m.frame(id, w, h, rgba) })
	uiprobe.PreviewStart.Inc()
	m.mu.Lock()
	if m.pic.id == id {
		m.pic.stop = stop
		stop = nil
	}
	m.mu.Unlock()
	stopPreview(stop)
}

func stopPreview(stop func()) {
	if stop != nil {
		stop() // outside the lock: a frame being told waits for it
		uiprobe.PreviewStop.Inc()
	}
}

// frame is our video's frame: kept, drawn (PictureEvery at most).
func (m *Menu) frame(id uint64, w, h int, rgba []byte) {
	m.mu.Lock()
	if m.pic.id != id || time.Since(m.pic.at) < PictureEvery {
		m.mu.Unlock()
		return
	}
	m.pic.w, m.pic.h, m.pic.rgba, m.pic.at = w, h, rgba, time.Now()
	m.mu.Unlock()
	if m.Changed != nil {
		m.Changed()
	}
}

type picture struct {
	id   uint64
	w, h int
	rgba []byte
	at   time.Time
	stop func()
}

// onlyNav reports whether items are only < and x.
func onlyNav(items []menus.Item) bool {
	for _, it := range items {
		if !it.Back && !it.Close {
			return false
		}
	}
	return true
}

func firstOr(keys []string, def string) string {
	if len(keys) > 0 {
		return keys[0]
	}
	return def
}

// Acts reports whether there is anything to do with the item: only such
// are chosen. A line that only tells something (Diagnostics'), or cannot be
// done now (Off: a call to a device not there), is not.
func Acts(it menus.Item) bool {
	return it.Back || it.Close || it.Field != nil || !it.Off && (it.Opens || it.Does || it.Share || it.Hovers || it.Camera)
}

func choosable(items []menus.Item, i int) bool { return i >= 0 && i < len(items) && Acts(items[i]) }

// step is the next item to be chosen from i on, down (d 1) or up (-1); i
// when there is none.
func step(items []menus.Item, i, d int) int {
	for n := i + d; n >= 0 && n < len(items); n += d {
		if Acts(items[n]) {
			return n
		}
	}
	return i
}

// nearest is i, or where i is not to be chosen, the next below it that is,
// or above.
func nearest(items []menus.Item, i int) int {
	if choosable(items, i) {
		return i
	}
	if n := step(items, i, 1); n != i {
		return n
	}
	return step(items, i, -1)
}

// OpensFurther reports whether the item opens a column of its own (not a
// field typed in, nor one not to be chosen, nor the line's own items) and
// has room for a button. The scanner icon belongs on that button.
func OpensFurther(it menus.Item) bool {
	return it.Opens && !it.Direct && !it.Leaf && it.Field == nil && !it.Off && !it.Back && !it.Close && !it.Bottom && (it.Icon == "" || it.Icon == "scan-qr") && it.Avatar == nil
}

// Chosen reports whether the item is one of a column of choices that is
// drawn from the left (not a field, nor the line's own items) where any is
// ticked or switched.
func Chosen(it menus.Item) bool {
	return it.Field == nil && !it.Back && !it.Close && !it.Bottom
}

// hasItem reports whether one of items has key.
func hasItem(items []menus.Item, key string) bool {
	for _, it := range items {
		if it.Key == key {
			return true
		}
	}
	return false
}

// choosesLocked: the window has a chooser of the kind ("": none asked).
func (m *Menu) choosesLocked(kind string) bool {
	return kind != "" && m.ChooseFile != nil && (m.Chooses == nil || m.Chooses(kind))
}
