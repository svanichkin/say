package home_test

// The home screen's menus driven by keys through the old window's menu
// (package ui, which reaches the core through api): outside package home,
// whose own tests do not go through a screen.

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/svanichkin/say/contacts"
	"github.com/svanichkin/say/core/home"
	"github.com/svanichkin/say/core/menu"
	"github.com/svanichkin/say/keys"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/ui"
)

func pressKeys(t *testing.T, rs ...rune) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		for _, r := range rs {
			ui.KeyInput(r)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		buf := make([]byte, 1<<20)
		t.Fatalf("hung after %q:\n%s", rs, buf[:runtime.Stack(buf, true)])
	}
}

// Changing the folder: its path shows the folders it is among, it ticked;
// entering another (without folders: only chosen) chooses it.
func TestHomeChangeFolder(t *testing.T) {
	top := t.TempDir()
	old, other := filepath.Join(top, "Contacts"), filepath.Join(top, "Other")
	os.Mkdir(old, 0o755)
	os.Mkdir(other, 0o755)
	cfg := filepath.Join(t.TempDir(), "server.json")
	a := home.New(cfg, old, "200::1", 7777)
	ui.SetHome(a.Root, a.Paste, func() {})
	menu.Get().Show(true)
	defer func() { ui.SetHome(nil, nil, nil); menu.Get().Show(false) }()

	pressKeys(t, keys.Down, keys.Down, '\r') // settings (after contacts and an address to call)
	pressKeys(t, '\r')                       // the contacts' settings
	if contacts.OSBookAvailable() {
		pressKeys(t, keys.Down) // past the sources (at the folder, in use) to its path
	}
	pressKeys(t, '\r') // its path: the folders it is among, at it
	col := a.Browse(top)
	if col[0].Text != "Contacts" || !col[0].Tick || !col[0].Start {
		t.Fatalf("the folder in use among the others: %+v", col[0])
	}
	pressKeys(t, keys.Down, '\r') // Other: entering it chooses it
	if sn := a.Snapshot(); sn.Dir != other || sn.Source != "" {
		t.Fatalf("the folder is %q (%q), want %q", sn.Dir, sn.Source, other)
	}
	if col = a.Browse(top); col[1].Text != "Other" || !col[1].Tick || col[0].Tick {
		t.Fatalf("the tick did not move: %q, %q", col[0].Text, col[1].Text)
	}
	saved, _ := contacts.LoadSettings(contacts.SettingsPath(cfg))
	if saved.Dir != other {
		t.Fatalf("the settings file has %q", saved.Dir)
	}
}

// A new person: names, + opens a device (label, address); nothing written
// while the form is open, the card made as it is left (with a name and an
// address); the form starts afresh.
func TestNewPerson(t *testing.T) {
	dir := t.TempDir()
	a := home.New(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7777)
	ui.SetHome(a.Root, a.Paste, func() {})
	menu.Get().Show(true)
	defer func() { ui.SetHome(nil, nil, nil); menu.Get().Show(false) }()
	pressKeys(t, '\r') // contacts
	for range a.ContactsMenu()[:len(a.ContactsMenu())-3] {
		pressKeys(t, keys.Down)
	}
	pressKeys(t, '\r')                          // +: the form
	pressKeys(t, 'A', 'n', 'n', 'a', keys.Down) // the name, kept
	if got := home.KeysOf(a.NewPersonMenu()); got != "given family middle nick label:0 addr:0 < x" {
		t.Fatalf("the form: %s", got)
	}
	pressKeys(t, keys.Down, keys.Down, keys.Down) // the device's label, in the form
	pressKeys(t, 'h', 'o', 'm', 'e', keys.Down)
	for _, r := range "[201::5]:7001" {
		pressKeys(t, r)
	}
	pressKeys(t, keys.Down) // the address set: another pair to fill
	if len(a.Snapshot().People) != 0 {
		t.Fatal("written while the form is open")
	}
	home.Eventually(t, "another pair", func() bool {
		return home.KeysOf(a.NewPersonMenu()) == "given family middle nick label:0 addr:0 label:1 addr:1 < x"
	})
	if got := a.NewPersonMenu(); got[4].Field.Value != "home" || got[5].Field.Value != "[201::5]:7001" {
		t.Fatalf("the device in the form: %q %q", got[4].Field.Value, got[5].Field.Value)
	}
	pressKeys(t, keys.Left) // out of the form: made
	home.Eventually(t, "Anna written", func() bool { return len(a.Snapshot().People) == 1 })
	p := a.Snapshot().People[0]
	if p.Given != "Anna" || len(p.Devices) != 1 || p.Devices[0] != (contacts.Device{Label: "home", Host: "201::5", Port: 7001}) {
		t.Fatalf("Anna: %+v", p)
	}
	if got := home.KeysOf(a.NewPersonMenu()); got != "given family middle nick label:0 addr:0 < x" || a.NewPersonMenu()[0].Field.Value != "" {
		t.Fatalf("the form after: %s", got)
	}
}

// An address typed on the home screen and Enter is called; not an address,
// nothing is.
func TestDialTyped(t *testing.T) {
	a := home.New(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	called := make(chan contacts.Device, 1)
	a.SetDial(func(ctx context.Context, ds []contacts.Device) error { called <- ds[0]; return nil })
	ui.SetHome(a.Root, a.Paste, func() {})
	menu.Get().Show(true)
	defer func() { ui.SetHome(nil, nil, nil); menu.Get().Show(false) }()
	pressKeys(t, keys.Down) // the address field: typed in at once
	for _, r := range "nonsense" {
		pressKeys(t, r)
	}
	pressKeys(t, '\r')
	select {
	case d := <-called:
		t.Fatalf("called %+v", d)
	case <-time.After(200 * time.Millisecond):
	}
	for _, r := range "[201::7]:7002" {
		pressKeys(t, r)
	}
	pressKeys(t, '\r') // how to call it: a column of three
	select {
	case d := <-called:
		t.Fatalf("called %+v before the way to call was chosen", d)
	case <-time.After(200 * time.Millisecond):
	}
	pressKeys(t, '\r') // «Позвонить»
	select {
	case d := <-called:
		if d.Host != "201::7" || d.Port != 7002 {
			t.Fatalf("called %+v", d)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("not called")
	}
}

// − under the line, red, reads "Delete forever" after a first press (the
// menu's Confirm) and deletes on the second; moving off takes the first
// press back.
func TestDeleteTwice(t *testing.T) {
	deleted := 0
	ui.SetHome(func() []menu.Item {
		return []menu.Item{{Key: "a", Text: "A"}, home.DeleteItem(func() { deleted++ }), menu.BackItem(), menu.CloseItem()}
	}, nil, func() {})
	menu.Get().Show(true)
	defer func() { ui.SetHome(nil, nil, nil); menu.Get().Show(false) }()
	it := home.DeleteItem(nil)
	if it.Text != menu.Trash || !it.Danger || !it.Bottom || it.Confirm != lang.T(lang.HomeDeleteForever) {
		t.Fatalf("the delete: %+v", it)
	}
	pressKeys(t, keys.Down, '\r')
	if deleted != 0 {
		t.Fatal("deleted on the first press")
	}
	pressKeys(t, keys.Up, keys.Down, '\r') // moved off and back: a first press again
	if deleted != 0 {
		t.Fatal("deleted after moving off")
	}
	pressKeys(t, '\r')
	if deleted != 1 {
		t.Fatalf("deleted %d after the second press", deleted)
	}
}

// The menu's commands go to Say's home screen, which the tests drive.
func TestMain(m *testing.M) {
	menu.Add(ui.Menu())
	os.Exit(m.Run())
}

// An item off (a device asked and not answering) is not done by Enter.
func TestOffItemNotDone(t *testing.T) {
	called := false
	plain := menu.Item{Key: "plain", Text: "Call", Off: true, Do: func() { called = true }}
	ui.SetHome(func() []menu.Item { return []menu.Item{plain, menu.BackItem(), menu.CloseItem()} }, nil, func() {})
	menu.Get().Show(true)
	defer func() { ui.SetHome(nil, nil, nil); menu.Get().Show(false) }()
	pressKeys(t, '\r')
	if called {
		t.Fatal("an offline device was called")
	}
}
