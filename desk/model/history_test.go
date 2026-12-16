package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/saycore/contacts"
	"github.com/svanichkin/saycore/core"
)

// A call in the history from someone in the book: Enter calls back (its
// column not opened), → opens it (the contact); a system look's part
// pressed calls back, its i opens the contact.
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

	w := NewWay(m)
	w.ChooseTab("contacts")
	w.ChooseTab("history")
	w.Now(true)
	if len(m.Columns()) != 2 {
		t.Fatalf("the history's tab opened its call: %d columns", len(m.Columns()))
	}
	w.ChoosePart(call)
	if w.Now(true); len(m.Columns()) != 2 || w.Part != call {
		t.Fatalf("a call pressed: %d columns, part %s", len(m.Columns()), w.Part)
	}
	w.AboutPart(call)
	if w.Now(true); len(m.Columns()) != 3 {
		t.Fatalf("its i: %d columns", len(m.Columns()))
	}
}
