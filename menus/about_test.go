package menus

import (
	"strings"
	"testing"

	"github.com/svanichkin/saycore/contacts"
)

func TestAboutMicron(t *testing.T) {
	s, ok := editAboutLine("", 0, "", ">Привет\nдрузья")
	if !ok {
		t.Fatal(s)
	}
	s, ok = editAboutLine(s, 2, "", "`[Профиль`:/page/index.mu]")
	if !ok {
		t.Fatal(s)
	}
	got := aboutPreview(s)
	if len(got) != 3 || got[0].Text != "Привет" || got[2].Text != "Профиль" || got[2].Do != nil || got[2].Open != nil {
		t.Fatal(got)
	}
	if v, ok := editAboutLine(s, 1, "stale", "other"); ok || v != s {
		t.Fatal(v)
	}
	if v, ok := editAboutLine(s, 1, "друзья", strings.Repeat("я", contacts.AboutMax)); ok || v != s {
		t.Fatal(v)
	}
	if v, ok := editAboutLine(s, 1, "друзья", ""); !ok || strings.Contains(v, "друзья") {
		t.Fatal(v)
	}
}

func TestAboutCardRoundTrip(t *testing.T) {
	a := newHome(t.TempDir()+"/c.json", t.TempDir(), "200::1", 7777)
	uid, err := a.Store().CreateMe("", func(p *contacts.Person) { p.Given = "Anna" })
	if err != nil {
		t.Fatal(err)
	}
	about := itemByKey(t, a.personMenu(uid), "about")
	editor := itemByKey(t, about.Open(), "edit")
	itemByKey(t, editor.Open(), "mu:0").Field.Set(">Привет")
	itemByKey(t, editor.Open(), "mu:1").Field.Set("Hello")
	if got := a.Store().Snapshot().Me.About; got != ">Привет\nHello" {
		t.Fatalf("stored %q", got)
	}
	if got := itemByKey(t, about.Open(), "line:0"); got.Text != "Привет" || got.Do != nil {
		t.Fatal(got)
	}
	itemByKey(t, editor.Open(), "mu:0").Field.Set("")
	if got := a.Store().Snapshot().Me.About; got != "Hello" {
		t.Fatal(got)
	}
}
