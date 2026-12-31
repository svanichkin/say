package pageview

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/contacts"
	"github.com/svanichkin/saycore/core"
)

type events struct{ changed, asked atomic.Int32 }

func (e *events) Changed()          { e.changed.Add(1) }
func (e *events) Sound(string)      {}
func (e *events) Show(bool)         {}
func (e *events) Share(string)      {}
func (e *events) ChooseFile(string) {}
func (e *events) Ask(string)        { e.asked.Add(1) }

// start makes the menu in a system look, the bridge over it.
func start(t *testing.T) *events {
	t.Helper()
	core.LoadPrefs("", false, false)
	menus.SetLook(func() (bool, bool) { return false, true }, func(bool) {})
	t.Cleanup(func() { menus.SetLook(nil, nil); Stop() })
	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: welcomedConf(t), Contacts: t.TempDir(), Port: 7777}); err != nil {
		t.Fatal(err)
	}
	if err := menus.StartMenu(); err != nil {
		t.Fatal(err)
	}
	e := &events{}
	Start(e)
	return e
}

func shown(t *testing.T, w int) screen {
	t.Helper()
	var s screen
	if err := json.Unmarshal([]byte(Screen(w)), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func keysOf[T any](xs []T, key func(T) string) string {
	var out []string
	for _, x := range xs {
		out = append(out, key(x))
	}
	return strings.Join(out, " ")
}

// The tabs, each its sign by what it is; the Call tab's parts: the address
// to call (its page the call's, the field's words with it), the history
// and the invitation, whose one line shares the link.
func TestCallTab(t *testing.T) {
	e := start(t)
	s := shown(t, 800)
	if got := keysOf(s.Tabs, func(t tab) string { return t.Key + ":" + t.Icon }); got != "contacts:people call:phone settings:settings" {
		t.Fatalf("tabs %s", got)
	}
	Tab("call")
	s = shown(t, 800)
	if got := keysOf(s.Parts, func(p part) string { return p.Key + ":" + p.Icon }); got != "dial:phone history:clock invite:mail" {
		t.Fatalf("the Call tab's parts %s", got)
	}
	if len(s.Pages) != 1 || s.Pages[0].Kind != "dial" || s.Pages[0].Field == nil || s.Pages[0].Field.Placeholder == "" {
		t.Fatalf("the address's page %+v", s.Pages)
	}
	Part("invite")
	s = shown(t, 800)
	pg := s.Pages[len(s.Pages)-1]
	if s.Part != "invite" || len(pg.Lines) != 1 || pg.Lines[0].Kind != "act" || !pg.Lines[0].Item.Share {
		t.Fatalf("the invitation's page %+v", pg)
	}
	Press(pg.Place, 0) // no address of ours off the network: nothing to share (menus' TestCallTab shares it)
	if e.changed.Load() == 0 {
		t.Fatal("never told to draw again")
	}
}

// A form over a part (its +): the part's page under it, the form on top;
// back: the part's page alone.
func TestStack(t *testing.T) {
	start(t)
	s := shown(t, 800)
	if s.Tab != "contacts" || s.Part != "me" {
		t.Fatalf("first: tab %q part %q", s.Tab, s.Part)
	}
	Plus()
	s = shown(t, 800)
	if len(s.Pages) != 2 || s.Pages[0].Place == s.Pages[1].Place {
		t.Fatalf("the form over the part: %d pages", len(s.Pages))
	}
	if got := keysOf(s.Pages[1].Lines, func(l line) string { return l.Kind }); !strings.Contains(got, "field") {
		t.Fatalf("the form's lines %s", got)
	}
	Back()
	if s = shown(t, 800); len(s.Pages) != 1 {
		t.Fatalf("back: %d pages", len(s.Pages))
	}
}

// A form with something typed in it, not given yet (Typing): back asks
// first and stays; yes leaves it. Typed in no more (SetField), back asks
// nothing.
func TestTypingAsks(t *testing.T) {
	e := start(t)
	shown(t, 800)
	Plus()
	s := shown(t, 800)
	var path string
	for _, l := range s.Pages[1].Lines {
		if l.Kind == "field" && l.Item.Field != nil && l.Item.Field.Need != "" {
			b, _ := json.Marshal(append(append([]string{}, l.Keys...), l.Item.Key))
			path = string(b)
			break
		}
	}
	if path == "" {
		t.Fatal("the form has no field to fill")
	}
	Typing(path, "Ann")
	Back()
	if e.asked.Load() != 1 || len(shown(t, 800).Pages) != 2 {
		t.Fatalf("back with a name typed: asked %d", e.asked.Load())
	}
	Answer(true)
	if s = shown(t, 800); len(s.Pages) != 1 {
		t.Fatalf("given up: %d pages", len(s.Pages))
	}
}

// One column: a tab's parts shown first, a part chosen over them, back to
// them.
func TestAlone(t *testing.T) {
	start(t)
	shown(t, 800)
	Tab("settings")
	s := shown(t, 400)
	if !s.Alone {
		t.Fatal("400 points wide: not one column")
	}
	Tab("call")
	if s = shown(t, 400); !s.List {
		t.Fatal("another tab in one column: its page, not its parts")
	}
	Part("invite")
	if s = shown(t, 400); s.List || s.Part != "invite" {
		t.Fatalf("a part chosen: list %v, part %q", s.List, s.Part)
	}
	Back()
	if s = shown(t, 400); !s.List {
		t.Fatal("back: not the parts")
	}
}

// A line told by a place no longer shown does nothing.
func TestStale(t *testing.T) {
	start(t)
	shown(t, 800)
	Press("nowhere", 0)
	Set("nowhere", 3, "x", true)
	Choose("nowhere", 0, 1)
}

// The other look's place: the page shown, and shown again from it.
func TestAtGoTo(t *testing.T) {
	start(t)
	shown(t, 800)
	Tab("call")
	shown(t, 800) // the look draws between what is done (the way knows its tab by it)
	Part("invite")
	shown(t, 800)
	at := At()
	if at != `["call","invite"]` {
		t.Fatalf("at %s", at)
	}
	Tab("settings")
	shown(t, 800)
	GoTo(at)
	if s := shown(t, 800); s.Tab != "call" || s.Part != "invite" {
		t.Fatalf("back at %s: tab %q part %q", at, s.Tab, s.Part)
	}
}

// welcomedConf is a configuration's path whose contacts' settings have the
// first start's steps done.
func welcomedConf(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "c-contacts.json"), []byte(`{"welcomed":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(d, "c.json")
}

// The first start's steps: pages of their own in place of the tabs; a
// line pressed goes on to the next step; done, the tabs.
func TestWall(t *testing.T) {
	core.LoadPrefs("", false, false)
	menus.SetLook(func() (bool, bool) { return false, true }, func(bool) {})
	t.Cleanup(func() { menus.SetLook(nil, nil); Stop() })
	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: filepath.Join(t.TempDir(), "c.json"), Contacts: t.TempDir(), Port: 7777}); err != nil {
		t.Fatal(err)
	}
	if err := menus.StartMenu(); err != nil {
		t.Fatal(err)
	}
	Start(&events{})
	s := shown(t, 800)
	if len(s.Wall) != 1 || len(s.Tabs) != 0 {
		t.Fatalf("the steps: %d pages, tabs %v", len(s.Wall), s.Tabs)
	}
	at := -1
	for i, l := range s.Wall[0].Lines {
		if l.Item.Key == "w:start" {
			at = i
		}
	}
	if at < 0 || s.Wall[0].Kind != "hello" || s.Wall[0].Lines[0].Text != "Say: Private Video Call & Chat" {
		t.Fatalf("hello: %+v", s.Wall[0].Lines)
	}
	Press(s.Wall[0].Place, at)
	if next := shown(t, 800); len(next.Wall) != 1 || next.Wall[0].Kind != "lines" || next.Wall[0].Lines[0].Kind != "title" {
		t.Fatalf("not gone on: %+v", next.Wall)
	}
	// One page: the form, the contacts' storage (where there is a book: off,
	// the folder) and the privacy's four modes under their names, each
	// section's note under it; Done.
	var keys []string
	heads, feet := 0, 0
	for _, l := range shown(t, 800).Wall[0].Lines {
		keys = append(keys, l.Item.Key)
		if l.Head != "" {
			heads++
		}
		if l.Foot != "" {
			feet++
		}
		if l.Item.Key == "w:storage" && (l.Kind != "choice" || len(l.Choices) != 3 || l.Ticked != 0) {
			t.Fatalf("the contacts' storage: %+v", l)
		}
		if strings.HasPrefix(l.Item.Key, "priv:") && len(l.Choices) != 3 {
			t.Fatalf("a privacy's mode: %+v", l)
		}
	}
	book := 0
	if contacts.OSBookAvailable() {
		book = 1
	}
	if got := strings.Join(keys, " "); !strings.HasSuffix(got, "priv:photo priv:about priv:birthday priv:calls w:done") || heads != 1+book || feet != 1+book || book == 1 && !strings.Contains(got, "w:storage priv:") {
		t.Fatalf("the page: %s (heads %d, notes %d)", got, heads, feet)
	}
	Back() // nothing to go back to: the step stays
	if len(shown(t, 800).Wall) != 1 {
		t.Fatal("the steps left")
	}
}

func TestSyncPlus(t *testing.T) {
	start(t)
	shown(t, 800)
	Tab("settings")
	shown(t, 800)
	Part("sync")
	s := shown(t, 800)
	pg := s.Pages[len(s.Pages)-1]
	for i, l := range pg.Lines {
		if l.Item.Act != menus.ActAdd {
			continue
		}
		if l.Kind != "bar" || l.Item.Text != "" {
			t.Fatal("not a toolbar plus")
		}
		Press(pg.Place, i)
		s = shown(t, 800)
		if len(s.Pages) != 2 || s.Pages[1].Title == "" || At() != `["settings","sync","+"]` {
			t.Fatalf("plus opened %s: %+v", At(), s.Pages)
		}
		Back()
		shown(t, 800)
		if At() != `["settings","sync"]` {
			t.Fatal("back", At())
		}
		return
	}
	t.Fatal("missing +")
}

// A remote edit updates the stored card directly, without previewing or
// changing the local default. A phone can stay on the list throughout.
func TestContactListSyncedStyle(t *testing.T) {
	e := start(t)
	app, err := api.TheApp()
	if err != nil {
		t.Fatal(err)
	}
	store := app.Store()
	add := func(name, host string) string {
		uid, err := store.Update("", func(p *contacts.Person) {
			p.Given = name
			p.Devices = []contacts.Device{{Host: host, Port: 7777}}
		})
		if err != nil {
			t.Fatal(err)
		}
		return uid
	}
	bob := add("Bob", "201::2")
	ann := add("Ann", "201::3")
	row := func(uid string) part {
		t.Helper()
		for _, p := range shown(t, 390).Parts {
			if p.Key == "p:"+uid {
				return p
			}
		}
		t.Fatal("missing contact", uid)
		return part{}
	}
	edit := func(style string) {
		t.Helper()
		n := e.changed.Load()
		if _, err := store.Update(bob, func(p *contacts.Person) { p.SetLook([]byte(style)) }); err != nil {
			t.Fatal(err)
		}
		for deadline := time.Now().Add(3 * time.Second); e.changed.Load() == n; time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("no refresh after style edit")
			}
		}
	}
	before := row(bob)
	other := row(ann)
	edit(`{"form":"star"}`)
	star := row(bob)
	if star.Style == "" || star.Style == before.Style || star.Key != before.Key || *star.Item.Avatar != *before.Item.Avatar {
		t.Fatal("style-only update did not reach list independently of photo")
	}
	edit(`{"form":"heart"}`)
	if heart := row(bob); heart.Style == star.Style || heart.Style == "" {
		t.Fatal("second style unchanged")
	}
	if row(ann).Style != other.Style {
		t.Fatal("unrelated row changed")
	}
	edit("")
	if row(bob).Style != before.Style {
		t.Fatal("reset did not restore inherited style")
	}
}
