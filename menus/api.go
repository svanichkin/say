package menus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/callmenu"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/api"
)

var (
	menuMu  sync.Mutex
	menuApp *homeApp
)

// StartMenu makes the menu over Say's data (api.StartApp, after
// api.Configure; data made anew, a menu made anew): the contacts, who of
// them is online, the calls made from it. What an app hears of it:
// ListenMenu.
func StartMenu() error {
	loadSounds(api.SettingsFile())
	d, err := api.StartApp(kindLabel(), changed) // not under menuMu: what it tells is drawn (Menu)
	if err != nil {
		return err
	}
	menuMu.Lock()
	if menuApp == nil || menuApp.App != d {
		menuApp = over(d)
		menuApp.SetHooks(menuHooks)
		sharePreferencesLocked()
	}
	menuMu.Unlock()
	changed() // the screens shown before the menu was made build it now
	return nil
}

// changed is told as the data change: the wall's waiters told it is over
// (WaitWelcomed), then the screens drawn.
func changed() {
	if a, err := theMenu(); err == nil {
		a.noteWall()
		a.keptFaceToCard()
	}
	menu.Refresh()
}

// WaitWelcomed waits until the first start's steps are done (at once when
// they were before, or with no menu made), or ctx is: until
// then Say does not go into the network (no node, no peers, no relay, none
// of the permissions it needs asked). The store may find them done by
// itself (a card of ours there once the system's book is read).
func WaitWelcomed(ctx context.Context) error {
	a, err := theMenu()
	if err != nil {
		return nil // no menu: no steps to wait for
	}
	a.noteWall()
	select {
	case <-a.wallOver:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// WaitWall is WaitWelcomed for the phones' apps (no context there).
func WaitWall() { _ = WaitWelcomed(context.Background()) }

// theMenu is the menu (StartMenu's).
func theMenu() (*homeApp, error) {
	menuMu.Lock()
	a := menuApp
	menuMu.Unlock()
	if a == nil {
		return nil, errors.New("say: no menu (StartMenu)")
	}
	return a, nil
}

// Say's menu for an app (home, its model menus/menu): the contacts,
// an address to call, our addresses, the settings, ghost mode. The app
// draws it as it likes (native lists); an item is found by its path, the
// keys from the first column down, a JSON array of strings ("[]": the
// first column). The menu is built again from the first column at each
// call (an item opening its column changes nothing), so a path stays good
// while its items are there.

// MenuEvents is what the app hears of the menu.
type MenuEvents interface {
	// Changed: the menu is not what it was (the contacts, who of them is
	// online, a switch turned): what is shown is to be asked again.
	Changed()
	// Navigate: show the column at path (a JSON array of keys): a form's
	// new part, made and entered at once, or back where a way down began.
	Navigate(path string)
	// Flash: text in place of the item key for a moment (copied, a reason
	// it could not be done).
	Flash(key, text string)
	// Blink: the item key did not do what was asked (what was typed in it
	// is not an address).
	Blink(key string)
	// Show: the menu (true) or the call's status (false: a call dialled).
	Show(on bool)
	// Dialled: where a call made from the menu is has changed (Dialing).
	Dialled()
}

// A switch's states (Item.State), and what an item does, for the app's
// sign of it (Item.Act); what it is on a page of its own (Item.Role).
const (
	SwitchOn    = menu.On
	SwitchOff   = menu.Off
	ActAdd      = menu.ActAdd    // makes a new one
	ActDelete   = menu.ActDelete // deletes (its Confirm after a first press)
	ActShare    = menu.ActShare  // gives our card away (MenuShare, or copied)
	ActQR       = menu.ActQR
	ActCopy     = menu.ActCopy // copies (a device's address)
	ActSave     = menu.ActSave // keeps what was made (its words are there)
	RoleSection = menu.RoleSection
	RoleHello   = menu.RoleHello // a welcome's name (Item.Role)
	RoleTitle   = menu.RoleTitle // a page's own name
	RoleWords   = menu.RoleWords // what is said under it
	RoleNext    = menu.RoleNext  // the page's one button
)

// Item is how an item goes to the app (Menu): its key and text, what it is
// (the one ticked, online or not, a switch on or off), what it does (opens a column, does something, is a field),
// and how (danger: it deletes, confirm: what to ask first; off: not now).
type Item struct {
	FrameKey string      `json:"frameKey,omitempty"` // optional decorative seed, never a navigation key
	Key      string      `json:"key"`
	Text     string      `json:"text,omitempty"`
	Start    bool        `json:"start,omitempty"`  // chosen when its column opens
	Bottom   bool        `json:"bottom,omitempty"` // apart at the column's end, with back and close
	Tick     bool        `json:"tick,omitempty"`
	Online   bool        `json:"online,omitempty"`
	Offline  bool        `json:"offline,omitempty"`
	Asking   bool        `json:"asking,omitempty"` // being asked whether it is there, not known yet
	State    string      `json:"state,omitempty"`  // a switch: "on" or "off"
	Act      string      `json:"act,omitempty"`    // what one without words does: "add", "delete", "share", "copy"; or "save": the app's sign for it
	Opens    bool        `json:"opens,omitempty"`  // Menu(its path) is its column
	Direct   bool        `json:"direct,omitempty"`
	Leaf     bool        `json:"leaf,omitempty"`   // opened: only entered (MenuEnter), nothing to show
	Does     bool        `json:"does,omitempty"`   // MenuDo does something
	About    bool        `json:"about,omitempty"`  // Does is what it is for, its column tells about it (menu.Item.About)
	Camera   bool        `json:"camera,omitempty"` // its column shows our camera (ghost mode's look)
	Whole    bool        `json:"whole,omitempty"`  // and its whole frame (a picture is taken from it)
	Hovers   bool        `json:"hovers,omitempty"` // MenuHover: heard as it is chosen (a voice)
	Flash    string      `json:"flash,omitempty"`  // shown for a moment after MenuDo
	Sound    string      `json:"sound,omitempty"`  // what is done, for the sound the app plays: on, off, tick, set, copied, add, delete
	Share    bool        `json:"share,omitempty"`  // MenuShare: a file, or a link (https://…), for the system's sharing
	Danger   bool        `json:"danger,omitempty"`
	Confirm  string      `json:"confirm,omitempty"`
	Off      bool        `json:"off,omitempty"`
	Busy     bool        `json:"busy,omitempty"`    // pressed, what it gives being made (MenuReady): a turning sign in place of its own, no press
	Back     bool        `json:"back,omitempty"`    // "<": the column before (a native list has its own)
	Close    bool        `json:"close,omitempty"`   // "x": back to the first column
	CloseTo  string      `json:"closeTo,omitempty"` // "x": back to the column with this item instead (where a long way down began)
	Need     string      `json:"need,omitempty"`    // a group of which one is to be filled
	Filled   bool        `json:"filled,omitempty"`
	Apart    bool        `json:"apart,omitempty"` // a block of its own begins with it (set off from those before)
	View     string      `json:"view,omitempty"`  // on a person's card: "read" shown only while it is read, "edit" only while edited (menu.Item.View)
	Icon     string      `json:"icon,omitempty"`  // "phone" (a voice call), "video" (a video call), "ghost" (one in ghost mode): an app may draw it as a round button
	Short    string      `json:"short,omitempty"` // its name where there is little room (a tab's)
	Field    *Field      `json:"field,omitempty"`
	Avatar   *api.Avatar `json:"avatar,omitempty"` // a person's picture, at the row's right
	QRTag    string      `json:"qrTag,omitempty"`
	HoverQR  bool        `json:"hoverQR,omitempty"`
	Picture  bool        `json:"picture,omitempty"` // the item is its avatar alone, round, the column's width
	Name     string      `json:"name,omitempty"`    // its name alone (Text tells what is chosen after it)
	Note     string      `json:"note,omitempty"`    // under its section in place: what it is for (menu.Item.Note)
	Role     string      `json:"role,omitempty"`    // what it is on a page of its own: RoleHello, RoleTitle, RoleWords, RoleNext (menu.Item.Role)
	Enters   bool        `json:"enters,omitempty"`  // MenuEnter does something as its column (or its section in place) is shown
	// InPlace: the column it opens may be shown in its place, Items its
	// items (done by their paths under it): "choice", one of them, the one
	// ticked chosen (the system's picker); "scale", such values in order
	// (a slider over them); "section", its items under its
	// name (those ticked one after another a choice of their own, one in
	// place within it a section after it); "menu", what it does, in a menu
	// at its row's … (menu.Item.Pop); "": a column of its own.
	InPlace string `json:"inline,omitempty"` // not Inline: an Objective-C word (gomobile)
	Items   []Item `json:"items,omitempty"`
	More    []Item `json:"more,omitempty"` // a choice's: what its column does besides (set apart after them: Записать), done by their paths
}

// LookPlace is where the look is chosen (Settings → Интерфейс → its
// choice): a look chosen, the other goes on there.
func LookPlace() []string { return []string{"settings", "interface", "skin"} }

// Opens reports whether key, an item of the column at keys, has a page
// of its own: it opens a column, or it is a field (the Call tab's).
func Opens(keys []string, key string) bool {
	col, err := column(keys)
	if err != nil {
		return false
	}
	it, ok := find(col, key)
	return ok && (it.Open != nil || it.Field != nil)
}

// InPlaceOf is keys (a column's, from the first) as a look that shows the
// columns marked Inline in their place has them: those left out.
func InPlaceOf(keys []string) []string {
	for len(keys) > 0 {
		col, err := column(keys[:len(keys)-1])
		if err != nil {
			break
		}
		if it, ok := find(col, keys[len(keys)-1]); !ok || !it.Inline {
			break
		}
		keys = keys[:len(keys)-1]
	}
	return keys
}

// inlineOf is how the column it opens may be shown in its place
// (Item.InPlace), and its items without < and x: only one marked Inline;
// a choice when each is done with a tap (no column of its own, no field,
// not a switch, nothing it deletes) and one of them is ticked, those under
// the line (+, −) left out: the column's own, not choices; else a section.
func inlineOf(it menu.Item) (kind string, items, more []menu.Item) {
	if it.Pop && it.Open != nil {
		for _, c := range it.Open() {
			if !c.Back && !c.Close {
				items = append(items, c)
			}
		}
		return "menu", items, nil
	}
	if !it.Inline && !it.Scale || it.Open == nil {
		return "", nil, nil
	}
	var col, choices []menu.Item
	choice, ticked := true, 0
	for _, c := range it.Open() {
		if c.Back || c.Close || c.Picture { // the picture stands over the page already
			continue
		}
		col = append(col, c)
		switch {
		case c.Bottom:
			continue
		case c.Apart && len(choices) > 0 || len(more) > 0: // what it does besides, set apart after them
			if c.Do == nil || c.Open != nil || c.Field != nil {
				choice = false
			}
			more = append(more, c)
			continue
		}
		choices = append(choices, c)
		choice = choice && c.Do != nil && c.Open == nil && c.Field == nil && c.State == "" && c.Act == "" && !c.Danger
		if c.Tick {
			ticked++
		}
	}
	switch {
	case len(col) == 0:
		return "", nil, nil
	case choice && ticked == 1 && it.Scale:
		return "scale", choices, nil
	case choice && ticked == 1:
		return "choice", choices, more
	case it.Scale:
		return "", nil, nil // not values to slide over: its column
	}
	return "section", col, nil
}

// Field is an item's editable value (MenuSet).
type Field struct {
	Value       string `json:"value"`
	Placeholder string `json:"placeholder,omitempty"`
	Suffix      string `json:"suffix,omitempty"`
	Submit      bool   `json:"submit,omitempty"` // MenuSet does it with the value, and the field is empty again
	Need        string `json:"need,omitempty"`
	Live        bool   `json:"live,omitempty"`    // set as typed (an emptied one as it is left)
	Typed       bool   `json:"typed,omitempty"`   // set as typed, an emptied one too
	Preview     bool   `json:"preview,omitempty"` // what is typed told as it is typed (MenuPreview), set on Enter
	// Choose: the value is a file's path of a kind ("image": a picture),
	// chosen by the app's own chooser as the item is entered (MenuSet).
	Choose string `json:"choose,omitempty"`
	// Card: a line of a person's card, read until the card's one edit button
	// (its title's) is pressed.
	Card bool `json:"card,omitempty"`
	// Max: the value is a number from 0 to Max, a slider's (Step at a time,
	// MenuSet with each as it moves), the Placeholder its name; 0: typed.
	Max  int `json:"max,omitempty"`
	Step int `json:"step,omitempty"`
}

var menuHooks screenHooks // the app's own in the settings (SetLook, SetSettings)

// SetLook offers in the settings («Интерфейс») the choice of the app's
// look: Say's own (classic) or the system's. look says which is on
// (shown false: no choice to offer now), set is the one chosen.
func SetLook(look func() (classic, shown bool), set func(classic bool)) {
	menuMu.Lock()
	defer menuMu.Unlock()
	menuHooks.Look, menuHooks.SetLook = look, set
	if menuApp != nil {
		menuApp.SetHooks(menuHooks)
	}
}

// LookFailed restores the check mark and reports a failed switch in
// either the inline picker or the column containing the chosen item.
func LookFailed(key string, err error) {
	menu.Refresh()
	if m := menu.Get(); m != nil {
		m.Flash(key, err.Error())
		m.Flash("skin", err.Error())
	}
}

// Menu is the column at path (JSON: an array of Item).
func Menu(path string) (string, error) {
	keys, err := parsePath(path)
	if err != nil {
		return "", err
	}
	col, err := column(keys)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(itemsOf(col))
	return string(b), err
}

// itemsOf is a column as it goes to the app: an item done heard as
// DoSound says.
func itemsOf(col []menu.Item) []Item {
	out := make([]Item, 0, len(col))
	for _, it := range col {
		o := itemOf(it)
		if it.Do != nil {
			o.Sound = menu.DoSound(it, col)
		}
		out = append(out, o)
	}
	return out
}

// MenuEnter is the item at path opened by the user (its Enter: the
// system's contacts asked for, a folder chosen).
func MenuEnter(path string) error {
	it, err := itemAt(path)
	if err == nil && it.Enter != nil {
		it.Enter()
	}
	return err
}

// MenuDo does the item at path (Enter on it in Say's menu).
func MenuDo(path string) error {
	it, err := itemAt(path)
	if err != nil {
		return err
	}
	if it.Do == nil {
		return fmt.Errorf("say: %s does nothing", path)
	}
	it.Do()
	go menu.Refresh() // what it changed (a tick moved) told to the app's screen
	return nil
}

// MenuReady does then once what the item at path gives (MenuDo, MenuShare)
// is ready: at once, or later, out of the caller's thread, the item Busy
// meanwhile (pressed again: nothing).
func MenuReady(path string, then func()) {
	if it, err := itemAt(path); err == nil && it.Wait != nil {
		it.Wait(then)
		return
	}
	then()
}

// MenuShare is what the item at path gives the system's sharing: a link,
// as text (its Link: https://…, say://…), else the file it shares (its
// Share), written for it: its path (menu.SharedFile, from "/").
func MenuShare(path string) (string, error) {
	it, err := itemAt(path)
	if err != nil {
		return "", err
	}
	if it.Link != nil {
		if l := it.Link(); l != "" {
			return l, nil
		}
		return "", fmt.Errorf("say: %s has no link now", path)
	}
	return menu.SharedFile(it)
}

// OpenURL opens a say: link (say://[201::1]:7777): a person in the book
// with that address, their card (""); else its address in the Call tab's
// field, that tab shown (the address for a look with a field of its own: a
// phone's, the system looks').
func OpenURL(link string) (string, error) {
	a, err := theMenu()
	if err != nil {
		return "", err
	}
	d, known, err := a.OpenLink(link)
	if err != nil || known {
		return "", err
	}
	return d.Shown(), nil
}

// OpenCard takes the card in the file at path (a .vcf opened in the app)
// among the pending ones, only what a contact needs, and opens it there.
func OpenCard(path string) error {
	a, err := theMenu()
	if err != nil {
		return err
	}
	return a.OpenCard(path)
}

// MenuSet gives the field at path what was typed.
func MenuSet(path, value string) error {
	it, err := itemAt(path)
	if err != nil {
		return err
	}
	switch f := it.Field; {
	case f == nil:
		return fmt.Errorf("say: %s is no field", path)
	case f.Submit != nil:
		f.Submit(value)
	case f.Set != nil:
		f.Set(value)
	}
	return nil
}

// MenuPreview tells the field at path what is being typed in it (its
// Preview), nothing kept; the value it had when the typing is given up.
func MenuPreview(path, value string) error {
	it, err := itemAt(path)
	if err != nil {
		return err
	}
	if it.Field == nil || it.Field.Preview == nil {
		return fmt.Errorf("say: %s previews nothing", path)
	}
	it.Field.Preview(value)
	return nil
}

// MenuPaste is text pasted outside a field: an address, how to call it
// asked (not an address: nothing).
func MenuPaste(text string) error {
	a, err := theMenu()
	if err != nil {
		return err
	}
	a.Paste(strings.TrimSpace(text))
	return nil
}

// MenuHover and MenuUnhover: the item at path chosen and left (a voice
// heard while it is chosen).
func MenuHover(path string) error {
	return withItem(path, func(it menu.Item) func() { return it.Hover })
}
func MenuUnhover(path string) error {
	return withItem(path, func(it menu.Item) func() { return it.Unhover })
}

// MenuLeave: the column the item at path opened is closed.
func MenuLeave(path string) error {
	return withItem(path, func(it menu.Item) func() { return it.Leave })
}

func withItem(path string, f func(menu.Item) func()) error {
	it, err := itemAt(path)
	if err == nil {
		if g := f(it); g != nil {
			g()
		}
	}
	return err
}

func parsePath(path string) ([]string, error) {
	var keys []string
	if path == "" {
		return nil, nil
	}
	if err := json.Unmarshal([]byte(path), &keys); err != nil {
		return nil, fmt.Errorf("say: menu path %q: %w", path, err)
	}
	return keys, nil
}

// column is the column at keys, built from the first one down.
func column(keys []string) ([]menu.Item, error) {
	menuMu.Lock()
	a := menuApp
	menuMu.Unlock()
	if a == nil {
		return nil, errors.New("say: no menu (StartMenu)")
	}
	col := a.Root()
	for i, k := range keys {
		it, ok := find(col, k)
		if !ok || it.Open == nil {
			return nil, fmt.Errorf("say: no column at %q", keys[:i+1])
		}
		col = it.Open()
	}
	return col, nil
}

// itemAt is the item at path (its column's, by the last key).
func itemAt(path string) (menu.Item, error) {
	keys, err := parsePath(path)
	if err != nil {
		return menu.Item{}, err
	}
	if len(keys) == 0 {
		return menu.Item{}, errors.New("say: no item at the menu's top")
	}
	col, err := column(keys[:len(keys)-1])
	if err != nil {
		return menu.Item{}, err
	}
	it, ok := find(col, keys[len(keys)-1])
	if !ok {
		return menu.Item{}, fmt.Errorf("say: no item at %s", path)
	}
	return it, nil
}

func find(col []menu.Item, key string) (menu.Item, bool) {
	for _, it := range col {
		if it.ID() == key {
			return it, true
		}
	}
	return menu.Item{}, false
}

func itemOf(it menu.Item) Item {
	out := Item{Key: it.ID(), FrameKey: it.FrameKey, Text: it.Text, Start: it.Start, Bottom: it.Bottom, Tick: it.Tick,
		Online: it.Online, Offline: it.Offline, Asking: it.Asking, State: it.State, Act: it.Act, Opens: it.Open != nil, Leaf: it.Leaf, Direct: it.Direct,
		Does: it.Do != nil, About: it.About && it.Do != nil && it.Open != nil, Camera: it.Camera, Whole: it.Whole, Hovers: it.Hover != nil, Flash: it.Flash,
		Danger: it.Danger, Confirm: it.Confirm, Off: it.Off, Busy: it.Busy, Back: it.Back, Close: it.Close, CloseTo: it.CloseTo,
		Need: it.Need, Filled: it.Filled, Apart: it.Apart, View: it.View, Icon: it.Icon, Short: it.Short, Picture: it.Picture, QRTag: it.QRTag, HoverQR: it.HoverQR, Share: it.Share != nil || it.Link != nil,
		Name: it.Name, Note: it.Note, Role: it.Role, Enters: it.Enter != nil}
	if kind, col, more := inlineOf(it); kind != "" {
		out.InPlace, out.Items = kind, itemsOf(col)
		if len(more) > 0 {
			out.More = itemsOf(more)
		}
	}
	if f := it.Field; f != nil {
		out.Field = &Field{Value: f.Value, Placeholder: f.Placeholder, Suffix: f.Suffix, Submit: f.Submit != nil, Need: f.Need, Live: f.Live, Typed: f.Typed, Preview: f.Preview != nil, Choose: f.Choose, Card: f.Card, Max: f.Max, Step: f.Step}
	}
	if a := it.Avatar; a != nil {
		out.Avatar = &api.Avatar{UID: a.UID, Tag: a.Tag, Initials: a.Initials}
	}
	return out
}

// MenuListener is a view hearing the menu (ListenMenu): a phone's native
// lists, a model of Say's own (the tray's, the window's). Several may
// listen at once: that the menu changed goes to every one, the menu's
// answers to what the user did (a flash, a blink, a column opened) to the
// one the user acts in (Use).
type MenuListener struct{ s *listener }

// listener is a MenuListener as the menu's screen (core/menu): its
// commands as MenuEvents, a column to show as its path.
type listener struct {
	ev     MenuEvents
	remove func()
	mu     sync.Mutex
	shown  []string // the column it shows on top (Shown): where Navigate's are from
}

// ListenMenu makes ev hear the menu (in use, while none other is, until
// another is used: one that listens alone needs no Use); Stop ends it.
func ListenMenu(ev MenuEvents) *MenuListener {
	l := &listener{ev: ev}
	l.remove = menu.Add(l)
	return &MenuListener{l}
}

// Use: the user acts in this view (a key, a click, an item done): the
// menu's answers come to it.
func (m *MenuListener) Use() { menu.Use(m.s) }

// Stop: the view hears the menu no more (a phone's look changed).
func (m *MenuListener) Stop() { m.s.remove() }

// Shown tells the menu which column the view shows on top (its path):
// where the menu's own moves (Navigate) start from.
func (m *MenuListener) Shown(path string) error {
	keys, err := parsePath(path)
	if err == nil {
		m.s.setShown(keys)
	}
	return err
}

func (l *listener) Show(on bool)           { l.ev.Show(on) }
func (l *listener) Refresh()               { l.ev.Changed() }
func (l *listener) Flash(key, text string) { l.ev.Flash(key, text) }
func (l *listener) Blink(key string)       { l.ev.Blink(key) }
func (l *listener) Dialled()               { l.ev.Dialled() }

// DialCancel: the app cancels a call being dialled by HangUp (the menu's
// own, home.App.CancelDial).
func (l *listener) DialCancel(func()) {}

// OpenKey: the item key of the column shown, opened.
func (l *listener) OpenKey(key string) { l.navigate(append(l.shownNow(), key)) }

// Descend: the items keys, from the column shown, opened one by one.
func (l *listener) Descend(keys []string) { l.navigate(append(l.shownNow(), keys...)) }

// GoTo: the column at keys, from the first column.
func (l *listener) GoTo(keys []string) { l.navigate(keys) }

// BackTo: the nearest column, from the one shown up, with the item key.
func (l *listener) BackTo(key string) {
	at := l.shownNow()
	for i := len(at); i >= 0; i-- {
		if col, err := column(at[:i]); err == nil {
			if _, ok := find(col, key); ok {
				l.navigate(at[:i])
				return
			}
		}
	}
	l.navigate(nil)
}

func (l *listener) navigate(keys []string) {
	if keys == nil {
		keys = []string{}
	}
	l.setShown(keys) // shown from now: a next step goes on from it (BackTo, then Descend)
	b, _ := json.Marshal(keys)
	l.ev.Navigate(string(b)) // first: the column shown goes before what changed in it is drawn (no new item seen a moment before)
	l.ev.Changed()
}

func (l *listener) setShown(keys []string) {
	l.mu.Lock()
	l.shown = append([]string(nil), keys...)
	l.mu.Unlock()
}

func (l *listener) shownNow() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.shown...)
}

// Clipboard is the app's clipboard: what the menu copies (an address:
// Copy; our card's file: CopyFile, pasted as that file).
type Clipboard interface {
	Copy(text string)
	CopyFile(path string)
}

// SetClipboard gives the menu's copies to c (nil: none). The core has no
// clipboard of its own: every app gives its.
func SetClipboard(c Clipboard) {
	if c == nil {
		menu.SetClipboard(nil)
		return
	}
	menu.SetClipboard(c)
}

// GhostMode is the switch of ghost mode's name, beside an app's own call
// buttons (CallAddress's inGhost).
func GhostMode() string { return lang.T(lang.HomeGhost) }

// MenuSoundsOn reports whether the menu's sounds are on (the settings'
// switch): the app plays its own for what is done (an Item's Sound).
func MenuSoundsOn() bool { return MenuSounds() }

// CallMenu is our view's menu in a call (peer false) or the peer view's
// (JSON: an array of Item: the switches, and hanging up, which closes).
func CallMenu(peer bool) (string, error) {
	col := callmenu.Self()
	if peer {
		col = callmenu.Peer()
	}
	b, err := json.Marshal(itemsOf(col))
	return string(b), err
}

// CallMenuDo does the item key of either view's menu; CallMenu then tells
// what it changed.
func CallMenuDo(key string) error {
	if !callmenu.Do(key) {
		return fmt.Errorf("say: no %q in the call's menus", key)
	}
	return nil
}

// Walled reports whether the first start's steps are not done: the menu's
// first column is they alone (a system look shows them as pages of their
// own, no tabs).
func Walled() bool {
	a, err := theMenu()
	return err == nil && a.walled()
}
