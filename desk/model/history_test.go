package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/contacts"
	"github.com/svanichkin/saycore/core"
)

// A call in the history from someone in the book: Enter calls back (its
// column not opened), → opens it (the contact); in a system look, the line
// of the Call tab's history pressed calls back, its i opens the contact.
func TestHistoryAbout(t *testing.T) {
	core.LoadPrefs("", false, false)
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bob.vcf"), []byte("BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\nitem1.URL:say:[201::1]\nEND:VCARD\n"), 0o644)
	if _, err := contacts.WriteCall(filepath.Join(dir, "history"), contacts.Call{Peer: "201::1", At: time.Now(), Answered: true}); err != nil {
		t.Fatal(err)
	}
	startMenu(t, dir)
	m := NewMenu(nil)
	defer m.Stop()
	at(t, m, "history")
	m.Enter()
	for end := time.Now().Add(10 * time.Second); !top(m).Items[0].About; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the call from Bob: %+v", top(m).Items[0])
		}
	}
	call := top(m).Items[0].Key
	if !strings.HasPrefix(call, "call:201꞉꞉1/") {
		t.Fatalf("the call: %s", call)
	}
	at(t, m, call)
	m.Enter()
	if n := len(m.Columns()); n != 2 {
		t.Fatalf("Enter opened %d columns: it calls back", n)
	}
	m.Further()
	if cs := m.Columns(); len(cs) != 3 || cs[2].Keys[len(cs[2].Keys)-1] != call {
		t.Fatalf("→: not the contact: %d columns", len(cs))
	}

	// A system look: the history is a part of the Call tab, its calls the
	// lines of its page; a line pressed calls back, its i opens the contact.
	menus.SetLook(func() (bool, bool) { return false, true }, func(bool) {})
	t.Cleanup(func() { menus.SetLook(nil, nil) })
	w := NewWay(m)
	w.ChooseTab("contacts")
	w.Now(true)
	w.ChooseTab("call")
	w.Now(true)
	w.ChoosePart("history")
	s := w.Now(true)
	if w.Tab != "call" || w.Part != "history" {
		t.Fatalf("the history: tab %q, part %q", w.Tab, w.Part)
	}
	var line PageLine
	for _, l := range s.Lines {
		if l.Item.Key == call {
			line = l
		}
	}
	if !line.Item.About || !OpensFurther(line.Item) {
		t.Fatalf("the call's line: %+v", line.Item)
	}
	w.Press(line)
	if w.Now(true); len(m.Columns()) != 3 {
		t.Fatalf("a call pressed: %d columns, it calls back", len(m.Columns()))
	}
	w.Open(line)
	if cs := m.Columns(); len(cs) != 4 || cs[3].Keys[len(cs[3].Keys)-1] != call {
		t.Fatalf("its i: %d columns", len(cs))
	}
}
