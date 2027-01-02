package model

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/contacts"
	"github.com/svanichkin/saycore/core"
)

// A narrow window's one column: begun narrow, the parts; narrowed, the tab
// shown keeps its page, another tab shows its parts, each tab its own; back,
// the parts; a part chosen over them, back to the parts; the other look told
// the parts' column at the part; told a part's page, shown over the parts;
// wide again, side by side.
func TestWayOneColumn(t *testing.T) {
	core.LoadPrefs("", false, false)
	startMenu(t, t.TempDir())
	m := NewMenu(nil)
	w := NewWay(m)
	w.ChooseTab("settings")
	w.Narrow(OneColumn - 1)
	if s := w.Now(true); !s.List {
		t.Fatal("begun narrow: no parts")
	}
	w.Narrow(OneColumn)
	w.ChooseTab("contacts")
	w.ChoosePart(w.Part)
	w.ChooseTab("settings")
	w.Narrow(OneColumn - 1)
	if s := w.Now(true); s.List || !s.Back {
		t.Fatalf("narrowed: the page not kept: list %v, back %v", s.List, s.Back)
	}
	w.ChooseTab("contacts")
	if s := w.Now(true); !s.List || w.Plus() {
		t.Fatalf("narrowed: another tab's page, not its parts (or unexpected +: %v)", w.Plus())
	}
	w.ChoosePart(w.Part)
	if w.Now(true); w.Plus() {
		t.Fatal("one column, a card shown: its + over it")
	}
	w.Back()
	w.ChooseTab("settings")
	if s := w.Now(true); s.List {
		t.Fatal("back on the tab: its page not kept")
	}
	w.Back()
	if s := w.Now(true); !s.List || s.Back || s.Title != ItemName(s.Columns[0].Items[s.Columns[0].Cur]) {
		t.Fatalf("back: list %v, back %v, title %q", s.List, s.Back, s.Title)
	}
	w.ChoosePart("interface")
	if s := w.Now(true); s.List || !s.Back {
		t.Fatalf("a part chosen: list %v, back %v", s.List, s.Back)
	}
	if nav := w.Navigation(); strings.Join(nav.Path, "/") != "settings/interface" {
		t.Fatalf("the part's place: %v", nav.Path)
	}
	w.Back()
	s := w.Now(true)
	if !s.List {
		t.Fatal("back from the part: no parts")
	}
	if nav := w.Navigation(); strings.Join(nav.Path, "/") != "settings" || nav.Selected != "interface" {
		t.Fatalf("the parts' place: %v at %q", nav.Path, nav.Selected)
	}
	if !w.Restore(Navigation{Path: []string{"settings", "device"}}) {
		t.Fatal("not restored")
	}
	if s := w.Now(true); s.List || w.Part != "device" {
		t.Fatalf("restored a part: list %v, part %q", s.List, w.Part)
	}
	w.Narrow(OneColumn)
	if s := w.Now(true); s.List || s.Back {
		t.Fatalf("wide: list %v, back %v", s.List, s.Back)
	}
}

// A say: link's address no one in the book has: the Call tab shown, its
// field the page (the core's address in it).
func TestWayDialTab(t *testing.T) {
	core.LoadPrefs("", false, false)
	startMenu(t, t.TempDir())
	m := NewMenu(nil)
	defer m.Stop()
	w := NewWay(m)
	events{m}.Navigate(`["dial"]`)
	s := w.Now(true)
	if w.Tab != "dial" || s.Kind != PageDial || s.From.Key != "dial" || s.From.Field == nil || len(s.Columns) != 1 {
		t.Fatalf("the Call tab: %+v (tab %q)", s, w.Tab)
	}
}

// A system look's Call tab: its parts the address to call and the
// invitation; the address's part is the call's page, the invitation's
// opens «Поделиться адресом».
func TestWayCallTab(t *testing.T) {
	core.LoadPrefs("", false, false)
	menus.SetLook(func() (bool, bool) { return false, true }, func(bool) {})
	t.Cleanup(func() { menus.SetLook(nil, nil) })
	startMenu(t, t.TempDir())
	m := NewMenu(nil)
	defer m.Stop()
	w := NewWay(m)
	events{m}.Navigate(`["call","dial"]`)
	s := w.Now(true)
	if w.Tab != "call" || w.Part != "dial" || s.Kind != PageDial || s.From.Key != "dial" || len(s.Lines) != 0 {
		t.Fatalf("the Call tab's address: %+v (tab %q, part %q)", s, w.Tab, w.Part)
	}
	var keys []string
	for _, it := range Parts(s.Columns) {
		keys = append(keys, it.Key)
	}
	if strings.Join(keys, " ") != "dial history invite" {
		t.Fatalf("the Call tab's parts: %v", keys)
	}
	w.ChoosePart("invite")
	if lines := w.Now(true).Lines; len(lines) == 0 || lines[0].Item.Key != "copy" || lines[0].Item.Share {
		t.Fatalf("without system sharing: %+v", lines)
	}
	m.SetShare(func(string) {})
	m.refresh()
	s = w.Now(true)
	if s.Kind == PageDial || len(s.Lines) == 0 || s.Lines[0].Item.Key != "share" || !s.Lines[0].Item.Share {
		t.Fatalf("the invitation's page: %+v", s.Lines)
	}
}

// A page slides as it goes deeper (1) or back (-1); another part beside it,
// another tab or the same page again do not (0). One column: the parts,
// a part over them, back to them, the same.
func TestWaySlide(t *testing.T) {
	core.LoadPrefs("", false, false)
	startMenu(t, t.TempDir())
	m := NewMenu(nil)
	defer m.Stop()
	w := NewWay(m)
	w.ChooseTab("settings")
	w.ChoosePart("interface")
	was := w.Now(true)
	step := func(name string, want int, do func()) {
		t.Helper()
		do()
		now := w.Now(true)
		if got := Slide(was, now); got != want {
			t.Fatalf("%s: slide %d, want %d (depth %d → %d)", name, got, want, was.Depth, now.Depth)
		}
		was = now
	}
	step("the same page", 0, func() {})
	step("another part", 0, func() { w.ChoosePart("look") })
	step("deeper", 1, func() { m.Open([]string{"settings", "look", "ghost"}, false) })
	step("back", -1, func() { w.Back() })
	step("another tab", 0, func() { w.ChooseTab("contacts") })
	w.ChooseTab("settings")
	w.ChoosePart("interface")
	w.Narrow(OneColumn - 1)
	was = w.Now(true)
	step("the parts", -1, func() { w.Back() })
	step("a part over them", 1, func() { w.ChoosePart("device") })
}

// One column, the parts shown: the core going to a part (a link, a card)
// shows it over them.
func TestWayWentIn(t *testing.T) {
	core.LoadPrefs("", false, false)
	startMenu(t, t.TempDir())
	m := NewMenu(nil)
	defer m.Stop()
	w := NewWay(m)
	w.ChooseTab("settings")
	w.Narrow(OneColumn - 1)
	if s := w.Now(true); !s.List {
		t.Fatal("begun narrow: no parts")
	}
	events{m}.Navigate(`["settings","device"]`)
	if s := w.Now(true); s.List || w.Part != "device" {
		t.Fatalf("gone to a part: list %v, part %q", s.List, w.Part)
	}
}

// A label alone cannot save a new contact from history.
func TestWayAsksBeforeLosing(t *testing.T) {
	core.LoadPrefs("", false, false)
	dir := t.TempDir()
	if _, err := contacts.WriteCall(filepath.Join(dir, "history"), contacts.Call{Peer: "201::5", Answered: true, At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	startMenu(t, dir)
	m := NewMenu(nil)
	defer m.Stop()
	w := NewWay(m)
	asked, give := 0, false
	w.Ask = func(yes func()) {
		asked++
		if give {
			yes()
		}
	}
	menus.SetLook(func() (bool, bool) { return false, true }, func(bool) {})
	t.Cleanup(func() { menus.SetLook(nil, nil) })
	m.refresh()
	w.ChooseTab("call")
	w.Now(true)
	w.ChoosePart("history")
	openContact := func() {
		for _, l := range w.Now(true).Lines {
			if l.Item.About {
				w.Open(l)
				return
			}
		}
		t.Fatal("missing answered call")
	}
	openContact()
	depth := len(m.Columns())
	if m.Unfinished() {
		t.Fatal("nothing typed: unfinished")
	}
	m.SetField(append(m.Columns()[depth-1].Keys, "label"), "phone", false)
	for end := time.Now().Add(time.Second); !m.Unfinished() && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		m.refresh() // the label heard
	}
	if !m.Unfinished() {
		t.Fatal("a label, no name: not unfinished")
	}
	w.Back()
	if asked != 1 || len(m.Columns()) != depth {
		t.Fatalf("kept: asked %d, columns %d (was %d)", asked, len(m.Columns()), depth)
	}
	give = true
	w.Back()
	if asked != 2 || len(m.Columns()) >= depth {
		t.Fatalf("given up: asked %d, columns %d (was %d)", asked, len(m.Columns()), depth)
	}
	openContact()
	w.Back()
	if asked != 2 || len(m.Columns()) >= depth {
		t.Fatalf("nothing typed: asked %d, columns %d", asked, len(m.Columns()))
	}
}

// The first start's steps: a page alone, whatever the width: no tabs' part,
// no +, the step's name over it; the page opened from it goes back to it;
// over, the menu's tabs.
func TestWayWall(t *testing.T) {
	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: filepath.Join(t.TempDir(), "c.json"), Contacts: t.TempDir(), Port: 7777}); err != nil {
		t.Fatal(err)
	}
	if err := menus.StartMenu(); err != nil {
		t.Fatal(err)
	}
	m := NewMenu([]Own{{Key: "open", Text: "Open Say"}, {Key: "quit", Text: "Quit"}}) // Windows' and Linux' own
	defer m.Stop()
	w := NewWay(m)
	w.Narrow(OneColumn)
	kinds := func(s Shown) string {
		ks, _ := Rows(s.Lines)
		return fmt.Sprint(ks[0], ks[1], ks[len(ks)-1], len(ks))
	}
	press := func(key string) Shown {
		t.Helper()
		for _, l := range w.Now(true).Lines {
			if l.Item.Key == key {
				w.Press(l)
				return w.Now(true)
			}
		}
		t.Fatalf("no line %s", key)
		return Shown{}
	}
	hello := w.Now(true)
	if !hello.Wall || !w.Alone() || w.Plus() || hello.List || hello.Back || hello.Kind != PageHello || kinds(hello) != fmt.Sprint(RowTitle, RowWords, RowNext, 3) {
		t.Fatalf("the hello: %+v", hello)
	}
	page := press("w:start")
	for i := 0; i < 100 && page.Place == hello.Place; i++ { // done apart
		time.Sleep(10 * time.Millisecond)
		page = w.Now(true)
	}
	if !page.Wall || page.Place == hello.Place || page.Kind != PageLines || page.Back {
		t.Fatalf("the page: %+v", page)
	}
	if ks, _ := Rows(page.Lines); ks[0] != RowTitle || ks[1] != RowPicture || ks[len(ks)-1] != RowNext { // nothing of the window's own after it
		t.Fatalf("the page's lines: %v", ks)
	}
	for _, key := range []string{"w:done", "about"} {
		if !slices.ContainsFunc(page.Lines, func(l PageLine) bool { return l.Item.Key == key }) {
			t.Fatalf("the page has no %s", key)
		}
	}
	startMenu(t, t.TempDir()) // welcomed
	m2 := NewMenu(nil)
	defer m2.Stop()
	w2 := NewWay(m2)
	w2.Narrow(OneColumn)
	if s := w2.Now(true); s.Wall || w2.Alone() || len(Tabs(s.Columns[0])) < 2 {
		t.Fatal("welcomed: no tabs")
	}
}

func TestDialServiceConsent(t *testing.T) {
	core.LoadPrefs("", false, false)
	if testing.Short() {
		t.Skip("starts a Yggdrasil node")
	}
	dir := t.TempDir()
	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: welcomedConf(t), Contacts: dir, ContactsFixed: true, NoLAN: true, NoDirect: true, Key: filepath.Join(dir, "key.json"), Port: 7777}); err != nil {
		t.Fatal(err)
	}
	defer api.Stop()
	if err := menus.StartMenu(); err != nil {
		t.Fatal(err)
	}
	if err := api.Start(); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(3 * time.Second); !menus.CanLookupService("202::11") && time.Now().Before(end); {
		time.Sleep(time.Millisecond * 10)
	}
	if !menus.CanLookupService("202::11") {
		t.Fatal("test address unavailable")
	}
	m := NewMenu(nil)
	defer m.Stop()
	w := NewWay(m)
	menus.SetLook(func() (bool, bool) { return false, true }, func(bool) {})
	t.Cleanup(func() { menus.SetLook(nil, nil) })
	m.refresh()
	w.ChooseTab("call")
	w.Now(true)
	w.ChoosePart("dial")
	if s := w.Now(true); s.Kind != PageDial {
		t.Fatalf("dial missing %v", w.Navigation())
	}
	m.LookupDial("202::11", true)
	m.LookupDial("invalid", false)
	if w.Now(true).Kind != PageDial {
		t.Fatal("ghost or invalid lookup opened a service")
	}
	m.LookupDial("202::11", false)
	for end := time.Now().Add(time.Second); len(m.Columns()) < 3 && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}

	s := w.Now(true)
	for _, line := range s.Lines {
		if line.Item.Key == "service:notice" {
			return
		}
	}
	t.Fatalf("missing service warning %v", w.Navigation())
}
