package pageview

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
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
	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: filepath.Join(t.TempDir(), "c.json"), Contacts: t.TempDir(), Port: 7777}); err != nil {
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
	if len(s.Pages) != 1 || !s.Pages[0].Dial || s.Pages[0].Field == nil || s.Pages[0].Field.Placeholder == "" {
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
