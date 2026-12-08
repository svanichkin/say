package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/svanichkin/say/api"
	"github.com/svanichkin/say/core"
)

func keysOf(c Column) string {
	var ks []string
	for _, it := range c.Items {
		ks = append(ks, it.Key)
	}
	return strings.Join(ks, " ")
}

func top(m *Menu) Column { cs := m.Columns(); return cs[len(cs)-1] }

func at(t *testing.T, m *Menu, key string) {
	t.Helper()
	c := top(m)
	for i, it := range c.Items {
		if it.Key == key {
			m.Choose(i)
			return
		}
	}
	t.Fatalf("no %q in %s", key, keysOf(c))
}

// The menu through api: the first column with the window's own items
// before x; down into the settings and the network, a switch turned, back
// up; x on the first column closes the window.
func TestMenu(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bob.vcf"), []byte("BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\nitem1.URL:say:[201::1]\nitem1.X-ABLabel:home\nEND:VCARD\n"), 0o644)
	core.LoadPrefs("", false, false)
	startMenu(t, dir)
	closed, quit := false, false
	m := NewMenu([]Own{{Key: "quit", Text: "Quit", Do: func() { quit = true }}})
	m.Close = func() { closed = true }
	if got := keysOf(top(m)); !strings.HasSuffix(got, "settings quit x") {
		t.Fatalf("the first column: %s", got)
	}
	at(t, m, "settings")
	m.Enter()
	at(t, m, "net")
	m.Enter()
	if got := keysOf(top(m)); got != "lan p2p < x" {
		t.Fatalf("the network: %s", got)
	}
	lan := core.LAN()
	at(t, m, "lan")
	m.Enter()
	if core.LAN() == lan {
		t.Fatal("Local network not turned")
	}
	if it := top(m).Items[top(m).Cur]; it.Key != "lan" || (it.Mark == "✓") != core.LAN() {
		t.Fatalf("after the turn: %+v", it)
	}
	m.Back()
	m.Back()
	if n := len(m.Columns()); n != 1 {
		t.Fatalf("%d columns after two backs", n)
	}
	at(t, m, "quit")
	m.Enter()
	if !quit {
		t.Fatal("Quit not done")
	}
	at(t, m, "x")
	m.Enter()
	if !closed {
		t.Fatal("x on the first column did not close")
	}
}

// A person's devices, and Edit, its − asking twice (its Confirm read
// after the first press); a field typed in and set as it is left.
func TestMenuForm(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bob.vcf"), []byte("BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\nitem1.URL:say:[201::1]\nitem1.X-ABLabel:home\nEND:VCARD\n"), 0o644)
	startMenu(t, dir)
	m := NewMenu(nil)
	at(t, m, "contacts")
	m.Enter()
	at(t, m, "p:BOBBob Smith")
	m.Enter()
	at(t, m, "del") // − under Bob's devices
	m.Enter()
	if text, _ := m.Shown(len(m.Columns())-1, top(m).Items[top(m).Cur]); text == "🗑" {
		t.Fatal("− pressed once does not read its Confirm")
	}
	m.Up() // moving off takes the first press back
	at(t, m, "del")
	if text, _ := m.Shown(len(m.Columns())-1, top(m).Items[top(m).Cur]); text != "🗑" {
		t.Fatalf("after moving off it reads %q", text)
	}
	m.Back()
	at(t, m, "+") // a new person's form
	m.Enter()
	at(t, m, "given")
	for _, r := range "Rob" {
		m.Type(r)
	}
	m.Down() // leaving the field sets it
	js, _ := api.Menu(`["contacts","+"]`)
	if !strings.Contains(js, `"value":"Rob"`) {
		t.Fatalf("the name typed: %s", js)
	}
}

// The contacts folder's path: entered, the folders are shown down to ours
// at once (the first press); x in them goes back to the path, not to the
// first column.
func TestFolderPathDescends(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "people", "contacts")
	os.MkdirAll(dir, 0o755)
	core.LoadPrefs("", false, false)
	startMenu(t, dir)
	m := NewMenu(nil)
	at(t, m, "settings")
	m.Enter()
	at(t, m, "contacts")
	m.Enter()
	if !strings.Contains(keysOf(top(m)), "dir") {
		t.Skip("no folder's path here (the system's book in use)")
	}
	at(t, m, "dir")
	m.Enter()
	n := len(m.Columns())
	if n < 6 { // first, settings, contacts, the root, and the folders down to ours
		t.Fatalf("entered the path: %d columns", n)
	}
	at(t, m, "x")
	m.Enter()
	if !strings.Contains(keysOf(top(m)), "dir") {
		t.Fatalf("x went to %s, not back to the path", keysOf(top(m)))
	}
}

// A column opened under the pointer keeps its Start item chosen until the
// pointer goes onto another item.
func TestPointKeepsStart(t *testing.T) {
	m := &Menu{cols: []Column{{Keys: []string{"a"}, Items: []api.Item{{Key: "x"}, {Key: "y"}, {Key: "z"}}, Cur: 0}}}
	m.Point(1) // the pointer as the column came: on y
	if m.cols[0].Cur != 0 {
		t.Fatalf("chosen %d as the column came, want 0", m.cols[0].Cur)
	}
	m.Point(1)
	if m.cols[0].Cur != 0 {
		t.Fatalf("chosen %d on the same item, want 0", m.cols[0].Cur)
	}
	m.Point(2)
	if m.cols[0].Cur != 2 {
		t.Fatalf("chosen %d, want 2", m.cols[0].Cur)
	}
}

// startMenu makes the menu anew, its cards in dir.
func startMenu(t *testing.T, dir string) {
	t.Helper()
	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: filepath.Join(t.TempDir(), "c.json"), Contacts: dir, Port: 7777}); err != nil {
		t.Fatal(err)
	}
	if err := api.StartMenu(); err != nil {
		t.Fatal(err)
	}
}
