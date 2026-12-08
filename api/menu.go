package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/svanichkin/say/tones"
	"strings"
	"sync"
	"time"

	"github.com/svanichkin/say/contacts"
	"github.com/svanichkin/say/core"
	"github.com/svanichkin/say/core/home"
	"github.com/svanichkin/say/core/menu"
	"github.com/svanichkin/say/device"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/network/tcp"
)

// Say's menu for the app (core/home, its model core/menu): the contacts,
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
	// Status: where a call made from the menu is (lines of words: dialling
	// whom, it rings there, connected, the line busy, the reason it failed).
	Status(text string)
}

// Item is how an item goes to the app (Menu): its key and text, what
// stands before it (a ✓ ticked, a green or red dot, a mark of its own in
// its colour), what it does (opens a column, does something, is a field),
// and how (danger: it deletes, confirm: what to ask first; off: not now).
type Item struct {
	Key        string  `json:"key"`
	Text       string  `json:"text,omitempty"`
	Start      bool    `json:"start,omitempty"`  // chosen when its column opens
	Bottom     bool    `json:"bottom,omitempty"` // under the line, with < and x (+)
	Tick       bool    `json:"tick,omitempty"`
	Online     bool    `json:"online,omitempty"`
	Offline    bool    `json:"offline,omitempty"`
	Here       bool    `json:"here,omitempty"` // this device itself (not called): a grey ●
	Mark       string  `json:"mark,omitempty"`
	MarkColour []int   `json:"markColour,omitempty"`
	Opens      bool    `json:"opens,omitempty"`  // Menu(its path) is its column
	Leaf       bool    `json:"leaf,omitempty"`   // opened: only entered (MenuEnter), nothing to show
	Does       bool    `json:"does,omitempty"`   // MenuDo does something
	Camera     bool    `json:"camera,omitempty"` // its column shows our camera (ghost mode's look)
	Hovers     bool    `json:"hovers,omitempty"` // MenuHover: heard as it is chosen (a voice)
	Flash      string  `json:"flash,omitempty"`  // shown for a moment after MenuDo
	Sound      string  `json:"sound,omitempty"`  // heard as it is done (MenuSound)
	Share      bool    `json:"share,omitempty"`  // MenuShare: a file for the system's sharing
	Danger     bool    `json:"danger,omitempty"`
	Confirm    string  `json:"confirm,omitempty"`
	Off        bool    `json:"off,omitempty"`
	Back       bool    `json:"back,omitempty"`    // "<": the column before (a native list has its own)
	Close      bool    `json:"close,omitempty"`   // "x": back to the first column
	CloseTo    string  `json:"closeTo,omitempty"` // "x": back to the column with this item instead (where a long way down began)
	Need       string  `json:"need,omitempty"`    // a group of which one is to be filled
	Filled     bool    `json:"filled,omitempty"`
	Apart      bool    `json:"apart,omitempty"` // a block of its own begins with it (set off from those before)
	Icon       string  `json:"icon,omitempty"`  // "phone" (a voice call), "video" (a video call), "ghost" (one in ghost mode): an app may draw it as a round button
	Short      string  `json:"short,omitempty"` // its name where there is little room (a tab's)
	Field      *Field  `json:"field,omitempty"`
	Avatar     *Avatar `json:"avatar,omitempty"`  // a person's picture, at the row's right
	Picture    bool    `json:"picture,omitempty"` // the item is its avatar alone, round, the column's width
}

// Avatar is a person's picture: Photo(UID, Tag, px) when Tag is set (it
// changes with the picture), else the Initials.
type Avatar struct {
	UID      string `json:"uid"`
	Tag      string `json:"tag,omitempty"`
	Initials string `json:"initials,omitempty"`
}

// Field is an item's editable value (MenuSet).
type Field struct {
	Value       string `json:"value"`
	Placeholder string `json:"placeholder,omitempty"`
	Suffix      string `json:"suffix,omitempty"`
	Submit      bool   `json:"submit,omitempty"` // MenuSet does it with the value, and the field is empty again
	Need        string `json:"need,omitempty"`
	Live        bool   `json:"live,omitempty"` // set as typed (an emptied one as it is left)
	// Choose: the value is a file's path of a kind ("image": a picture),
	// chosen by the app's own chooser as the item is entered (MenuSet).
	Choose string `json:"choose,omitempty"`
}

var (
	menuMu   sync.Mutex
	menuApp  *home.App
	menuStop context.CancelFunc
)

// StartMenu makes the menu, once, from Configure's settings (Menu,
// Contacts, Port): who of the contacts is online asked now and then, the
// cards given in calls, once the node is started too (Start, before it or
// after). What the app hears of it: ListenMenu.
func StartMenu() error {
	a, err := openMenu()
	if err != nil || a == nil {
		return err
	}
	useDial(a)
	menuOnline()
	return nil
}

// menuOnline puts the menu on the node, once both are there (StartMenu and
// Start, in either order): our address on it, the relay for
// waking phones, Diagnostics' check, the cards given in calls, who of the
// contacts is online asked now and then.
func menuOnline() {
	t, err := transport()
	if err != nil {
		return
	}
	menuMu.Lock()
	a := menuApp
	if a == nil || menuStop != nil {
		menuMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	menuStop = cancel
	menuMu.Unlock()
	if self := t.LocalAddr(); self != "" {
		a.SetSelf(self)
	}
	a.SetRelayDial(t.DialTCP)
	a.SetNetCheck(func(ctx context.Context) error { return t.WaitReady(ctx, 10*time.Second) }) // Settings → Diagnostics
	tcp.SetCards(a.Store().MyCard, func(host string, card []byte) { a.Store().Received(host, card) })
	go func() {
		// Asked once the node has found the network: before, every
		// contact would look offline.
		if t.WaitReady(ctx, onlineWait) != nil && ctx.Err() != nil {
			return
		}
		a.WatchPresence(ctx, func(host string, port int) bool {
			return tcp.Probe(host, port, t.DialTCP, home.PresenceTimeout)
		})
	}()
	menu.Refresh() // the screens shown before the menu was made build it now
}

// onlineWait: who is online is asked once the node is up, or after so long.
const onlineWait = 30 * time.Second

// openMenu makes the menu (nil: it was made).
func openMenu() (*home.App, error) {
	s := configured()
	if s == nil {
		return nil, errors.New("say: not configured")
	}
	menuMu.Lock()
	defer menuMu.Unlock()
	if menuApp != nil {
		return nil, nil
	}
	if s.Menu == "" || (s.ContactsFixed && s.Contacts == "") {
		return nil, errors.New("say: no folder for the menu")
	}
	contactsDir := s.Contacts
	if s.ContactsFixed {
		contacts.FixFolder(contactsDir) // the app's own folder: no other is chosen
		contactsDir = ""
	}
	a := home.New(s.Menu, contactsDir, "", s.Port)
	menuApp = a
	a.SetHooks(menuHooks)
	prefsRefresh.Do(func() { core.OnPrefs(menu.Refresh) }) // a switch turned in one screen: every one drawn again
	return a, nil
}

var prefsRefresh sync.Once

var menuHooks home.Hooks // the app's own in the settings (SetLook)

// SetLook offers in the settings («Интерфейс») the choice of the app's
// look: Say's own (classic) or the system's. look says which is on
// (shown false: no choice to offer now), set is the one chosen.
func SetLook(look func() (classic, shown bool), set func(classic bool)) {
	menuMu.Lock()
	defer menuMu.Unlock()
	menuHooks = home.Hooks{Look: look, SetLook: set}
	if menuApp != nil {
		menuApp.SetHooks(menuHooks)
	}
}

// MenuScreen: s draws the menu itself (Say's window or terminal: ui's),
// in use while no other is (UseMenuScreen); remove ends it.
func MenuScreen(s menu.Screen) (remove func()) { return menu.Add(s) }

// UseMenuScreen: the user acts in s (MenuScreen's): the menu's answers
// come to it.
func UseMenuScreen(s menu.Screen) { menu.Use(s) }

// useDial makes a's calls from the menu (one device, or a person's at
// once): a phone asleep woken by the relay first, as Say's (core.Calls;
// taking calls, ListenOn, made them).
func useDial(a *home.App) {
	a.SetDial(func(ctx context.Context, ds []contacts.Device) error {
		c := takingCalls()
		if c == nil {
			return errors.New("say: not taking calls (Listen)")
		}
		ring := &core.Ringer{}
		ring.Start() // from the first moment of «Вызов» to the answer, or the end
		defer ring.End()
		status := func(e core.DialEvent) {
			if e.Step == core.DialConnected {
				ring.End() // answered: the call's sound
			}
			dialStatus(e)
		}
		notePeer(ds[0].Host)
		defer noteDial(nil)
		status(core.DialEvent{Step: core.DialCalling, Target: core.PeerAddr(ds[0].Host, ds[0].Port), Attempt: 1})
		woken := a.ToWake(ctx, ds) // each phone asleep woken by the relay
		for i, d := range ds {
			if woken[i] {
				go c.Wake(ctx, a.Store().Snapshot().Self, d.Host)
			}
		}
		return c.DialAll(ctx, ds, woken, status)
	})
}

// Redial calls host by Say's command line: dialled again while the line
// drops, until hung up (HangUp); then the menu.
func Redial(host string, port int) error {
	a, err := app()
	if err != nil {
		return err
	}
	a.Place(contacts.Device{Host: host, Port: port}, func(ctx context.Context, d contacts.Device) error {
		c := takingCalls()
		if c == nil {
			return errors.New("say: not taking calls (ListenOn)")
		}
		var ring core.TryRing
		defer ring.End()
		defer noteDial(nil)
		return c.Redial(ctx, d.Host, d.Port, func(e core.DialEvent) {
			ring.On(e.Step)
			dialStatus(e)
		})
	})
	return nil
}

// dialStatus: the call being dialled is at e: the menu's screen in use
// shows it (a phone's app, the tray's: MenuEvents.Status; Say's window:
// its «Вызов»).
func dialStatus(e core.DialEvent) {
	noteDial(&e)
	menu.Get().Status(core.DialText(e))
}

// stopMenu stops asking who is online (Stop).
func stopMenu() {
	menuMu.Lock()
	defer menuMu.Unlock()
	if menuStop != nil {
		menuStop()
		menuStop = nil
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

// MenuShare is the file the item at path shares (its Share), written for
// the system's sharing: its path (menu.SharedFile).
func MenuShare(path string) (string, error) {
	it, err := itemAt(path)
	if err != nil {
		return "", err
	}
	return menu.SharedFile(it)
}

// OpenURL opens a say: link (say:[201::1]:7777): a person in the book
// with that address, their card (""); else the address, as it is typed,
// for the app to offer a call to (its own field).
func OpenURL(link string) (string, error) {
	a, err := app()
	if err != nil {
		return "", err
	}
	d, known, err := a.ShowAddress(link)
	if err != nil || known {
		return "", err
	}
	return d.Shown(), nil
}

// OfferCall offers in the menu the ways to call addr (a say: link's
// address not in the book, OpenURL's): the contacts, then the ways.
func OfferCall(addr string) error {
	a, err := app()
	if err != nil {
		return err
	}
	host, port, err := contacts.ParseAddr(addr)
	if err != nil {
		return err
	}
	a.OfferCall(contacts.Device{Host: host, Port: port})
	return nil
}

// LookupName is the address of a person in the book by name (`say
// <name>`), as typed.
func LookupName(name string) (string, bool) {
	a, err := app()
	if err != nil {
		return "", false
	}
	d, ok := a.Lookup(name)
	return d.Addr(), ok
}

// PortraitOf is the picture of whoever is at host in the book (nil: no
// one; a call's portraits in Say's window).
func PortraitOf(host string) *menu.Avatar {
	a, err := app()
	if err != nil {
		return nil
	}
	_, _, av := a.PersonAt(host)
	return av
}

// OpenCard takes the card in the file at path (a .vcf opened in the app)
// among the pending ones, only what a contact needs, and opens it there.
func OpenCard(path string) error {
	a, err := app()
	if err != nil {
		return err
	}
	return a.OpenCard(path)
}

// app is the menu's app (StartMenu's).
func app() (*home.App, error) {
	menuMu.Lock()
	a := menuApp
	menuMu.Unlock()
	if a == nil {
		return nil, errors.New("say: no menu (StartMenu)")
	}
	return a, nil
}

// MenuRoot is the menu's first column, in Say's menu code (core/menu): a
// screen that draws the menu itself builds it from here (Say's window on a
// phone: say/ui's home screen; nil: no menu yet).
func MenuRoot() []menu.Item {
	a, err := app()
	if err != nil {
		return nil
	}
	return a.Root()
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

// MenuPaste is text pasted outside a field: an address, how to call it
// asked (not an address: nothing).
func MenuPaste(text string) error {
	a, err := app()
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
	out := Item{Key: it.ID(), Text: it.Text, Start: it.Start, Bottom: it.Bottom, Tick: it.Tick,
		Online: it.Online, Offline: it.Offline, Here: it.Here, Mark: it.Mark, Opens: it.Open != nil, Leaf: it.Leaf,
		Does: it.Do != nil, Camera: it.Camera, Hovers: it.Hover != nil, Flash: it.Flash,
		Danger: it.Danger, Confirm: it.Confirm, Off: it.Off, Back: it.Back, Close: it.Close, CloseTo: it.CloseTo,
		Need: it.Need, Filled: it.Filled, Apart: it.Apart, Icon: it.Icon, Short: it.Short, Picture: it.Picture, Share: it.Share != nil}
	if it.Mark != "" {
		out.MarkColour = it.MarkColour[:]
	}
	if f := it.Field; f != nil {
		out.Field = &Field{Value: f.Value, Placeholder: f.Placeholder, Suffix: f.Suffix, Submit: f.Submit != nil, Need: f.Need, Live: f.Live, Choose: f.Choose}
	}
	if a := it.Avatar; a != nil {
		out.Avatar = &Avatar{UID: a.UID, Tag: a.Tag, Initials: a.Initials}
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
func (l *listener) Status(text string)     { l.ev.Status(text) }

// DialCancel: the app cancels a call being dialled by HangUp (the menu's
// own, home.App.CancelDial).
func (l *listener) DialCancel(func()) {}

// OpenKey: the item key of the column shown, opened.
func (l *listener) OpenKey(key string) { l.navigate(append(l.shownNow(), key)) }

// Descend: the items keys, from the column shown, opened one by one.
func (l *listener) Descend(keys []string) { l.navigate(append(l.shownNow(), keys...)) }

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

// SetClipboard gives the menu's copies to c (nil: none).
func SetClipboard(c Clipboard) {
	if c == nil {
		device.SetClipboard(nil)
		device.SetFileClipboard(nil)
		return
	}
	device.SetClipboard(c.Copy)
	device.SetFileClipboard(c.CopyFile)
}

// GhostMode is the switch of ghost mode's name, beside an app's own call
// buttons (CallAddress's inGhost).
func GhostMode() string { return lang.T(lang.HomeGhost) }

// The ways to call (CallAddress): a voice call, a video call.
const (
	WayVoice = int(home.Voice)
	WayVideo = int(home.Video)
)

// CallAddress calls an address typed in the app's own field (its call
// buttons), the way way (WayVoice, WayVideo), in ghost mode or not; not an
// address: an error.
func CallAddress(addr string, way int, inGhost bool) error {
	menuMu.Lock()
	app := menuApp
	menuMu.Unlock()
	if app == nil {
		return errors.New("the menu is not started")
	}
	return app.CallAddress(addr, home.Way(way), inGhost)
}

// notePush tells the menu's Diagnostics how the registration went.
func notePush(err error) {
	menuMu.Lock()
	app := menuApp
	menuMu.Unlock()
	if app != nil {
		app.NotePush(err)
	}
}

var menuSounds = sync.OnceValue(func() map[string][]int16 {
	m := map[string][]int16{}
	for _, s := range tones.MenuSounds {
		m[s.Name] = s.Make()
	}
	return m
})

// MenuSound plays the menu's sound name (an Item's Sound; "open", "back",
// "move", "set", "type" and the others of tones' MenuSounds) over
// whatever plays, while the menu's sounds are on.
func MenuSound(name string) {
	if pcm := menuSounds()[name]; pcm != nil && core.MenuSounds() {
		device.PlayEffect(pcm, tones.Rate)
	}
}
