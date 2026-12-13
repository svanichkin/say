package menus

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/contacts"
)

// The menus' items done as a screen does them (Open, Enter, Do, a field's
// Set or Submit, Leave), no screen between: what a screen makes of keys is
// its own (desk/model).

func item(t *testing.T, col []menu.Item, key string) menu.Item {
	t.Helper()
	for _, it := range col {
		if it.ID() == key {
			return it
		}
	}
	t.Fatalf("no %q in %s", key, keysOf(col))
	return menu.Item{}
}

// Changing the folder: its path shows the folders it is among, it ticked;
// entering another (without folders: only chosen) chooses it.
func TestChangeFolder(t *testing.T) {
	top := t.TempDir()
	old, other := filepath.Join(top, "Contacts"), filepath.Join(top, "Other")
	os.Mkdir(old, 0o755)
	os.Mkdir(other, 0o755)
	cfg := filepath.Join(t.TempDir(), "server.json")
	a := newHome(cfg, old, "200::1", 7777)
	col := a.browse(top)
	if col[0].Text != "Contacts" || !col[0].Tick || !col[0].Start {
		t.Fatalf("the folder in use among the others: %+v", col[0])
	}
	if it := item(t, col, "dir:Other"); !it.Leaf || it.Enter == nil {
		t.Fatalf("a folder without folders: %+v", it)
	} else {
		it.Enter() // only chosen
	}
	if sn := a.Store().Snapshot(); sn.Dir != other || sn.Source != "" {
		t.Fatalf("the folder is %q (%q), want %q", sn.Dir, sn.Source, other)
	}
	if col = a.browse(top); col[1].Text != "Other" || !col[1].Tick || col[0].Tick {
		t.Fatalf("the tick did not move: %q, %q", col[0].Text, col[1].Text)
	}
	saved, _ := contacts.LoadSettings(contacts.SettingsPath(cfg))
	if saved.Dir != other {
		t.Fatalf("the settings file has %q", saved.Dir)
	}
	if it := col[len(col)-1]; !it.Close || it.CloseTo != "dir" {
		t.Fatalf("x of the folders: %+v, want back to the path", it)
	}
}

// A new person: names, + opens a device (label, address); nothing written
// while the form is open, the card made as it is left (with a name and an
// address); the form starts afresh.
func TestNewPerson(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	plus := item(t, a.contactsMenu(), "+")
	plus.Enter()
	item(t, plus.Open(), "given").Field.Set("Anna")
	if got := keysOf(a.newPersonMenu()); got != "photo given family middle nick label:0 addr:0 < x" {
		t.Fatalf("the form: %s", got)
	}
	item(t, a.newPersonMenu(), "label:0").Field.Set("home")
	item(t, a.newPersonMenu(), "addr:0").Field.Set("[201::5]:7001")
	if len(a.Store().Snapshot().People) != 0 {
		t.Fatal("written while the form is open")
	}
	eventually(t, "another pair", func() bool {
		return keysOf(a.newPersonMenu()) == "photo given family middle nick label:0 addr:0 label:1 addr:1 < x"
	})
	if got := a.newPersonMenu(); got[5].Field.Value != "home" || got[6].Field.Value != "[201::5]:7001" {
		t.Fatalf("the device in the form: %q %q", got[5].Field.Value, got[6].Field.Value)
	}
	plus.Leave() // out of the form: made
	eventually(t, "Anna written", func() bool { return len(a.Store().Snapshot().People) == 1 })
	p := a.Store().Snapshot().People[0]
	if p.Given != "Anna" || len(p.Devices) != 1 || p.Devices[0] != (contacts.Device{Label: "home", Host: "201::5", Port: 7001}) {
		t.Fatalf("Anna: %+v", p)
	}
	plus.Enter()
	if got := keysOf(a.newPersonMenu()); got != "photo given family middle nick label:0 addr:0 < x" || a.newPersonMenu()[1].Field.Value != "" {
		t.Fatalf("the form after: %s", got)
	}
}

// An address typed in the first column and done: how to call it, and the
// first way calls it; not an address, nothing is.
func TestDialTyped(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	called := make(chan contacts.Device, 1)
	a.SetDial(func(ctx context.Context, ds []contacts.Device) error { called <- ds[0]; return nil })
	dial := item(t, a.Root(), "dial")
	dial.Field.Submit("nonsense")
	dial.Field.Submit("[201::7]:7002")
	select {
	case d := <-called:
		t.Fatalf("called %+v before the way to call was chosen", d)
	case <-time.After(200 * time.Millisecond):
	}
	typed, ok := a.typedItem()
	if !ok || typed.Open == nil {
		t.Fatalf("no way to call the address typed: %+v", typed)
	}
	typed.Open()[0].Do() // «Позвонить»
	select {
	case d := <-called:
		if d.Host != "201::7" || d.Port != 7002 {
			t.Fatalf("called %+v", d)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("not called")
	}
}

// − under the line: the font's trash can, red, reading "Delete forever"
// after a first press (the screen's: its Confirm).
func TestDeleteItem(t *testing.T) {
	it := deleteItem(nil)
	if it.Act != menu.ActDelete || !it.Danger || !it.Bottom || it.Confirm != lang.T(lang.HomeDeleteForever) {
		t.Fatalf("the delete: %+v", it)
	}
}
