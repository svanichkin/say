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

func itemByKey(t *testing.T, items []menu.Item, key string) menu.Item {
	t.Helper()
	for _, it := range items {
		if it.Key == key {
			return it
		}
	}
	t.Fatalf("no %s in %s", key, keysOf(items))
	return menu.Item{}
}

// The first start's steps, a wall: hello; our card's form (Next once it
// has a name; filled in from a card chosen in the system's window); where
// the contacts are kept (where the system has a book); the privacy's four
// sections; Next opens Say's menu, and it stays open at the next start.
func TestWall(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bob.vcf"), []byte("BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\nitem1.URL:say:[201::1]\nEND:VCARD\n"), 0o644)
	conf := filepath.Join(t.TempDir(), "c.json")
	a := newWalled(conf, dir, "200::1", 7777)
	if got := keysOf(a.Root()); got != "w:name w:line w:start x" {
		t.Fatalf("hello: %s", got)
	}
	itemByKey(t, a.Root(), "w:start").Do()
	fill, storage := "", ""
	if contacts.OSBookAvailable() {
		fill, storage = " w:fill", " w:storage"
	}
	// One page: the form, the contacts' storage, the privacy; Done.
	form := a.Root()
	if got := keysOf(form); got != "w:title photo given family about"+fill+storage+" w:privacy w:done x" || !itemByKey(t, form, "w:done").Off || fill != "" && !itemByKey(t, form, "w:fill").Apart {
		t.Fatalf("the page: %s", got)
	}
	if storage != "" { // the folder until the book is switched on
		book := itemByKey(t, form, "w:storage")
		if got := keysOf(book.Open()); got != "s:none os folder < x" || !itemByKey(t, book.Open(), "s:none").Tick || itemByKey(t, book.Open(), "folder").Tick || !book.Inline {
			t.Fatalf("the contacts' storage: %s", got)
		}
		itemByKey(t, book.Open(), "folder").Do() // the folder chosen: «Not chosen» no more
		if s := book.Open(); itemByKey(t, s, "s:none").Tick || !itemByKey(t, s, "folder").Tick {
			t.Fatalf("the folder chosen: %s", keysOf(s))
		}
	}
	if fill != "" { // a card chosen in the system's window: its file
		card := filepath.Join(t.TempDir(), "chosen.vcf")
		os.WriteFile(card, []byte("BEGIN:VCARD\nVERSION:3.0\nN:Ivanova;Anna;;;\nFN:Anna Ivanova\nBDAY:1990-05-17\nEND:VCARD\n"), 0o644)
		itemByKey(t, form, "w:fill").Field.Submit(card)
		if f := a.Root(); itemByKey(t, f, "given").Field.Value != "Anna" {
			t.Fatalf("filled in: %s", keysOf(f))
		}
		if _, err := os.Stat(card); err == nil {
			t.Fatal("the chosen card's file left")
		}
	}
	itemByKey(t, a.Root(), "given").Field.Set("Ann")
	itemByKey(t, a.Root(), "about").Field.Set("hi")
	// The privacy: its four modes alone (the people apart in Settings).
	priv := itemByKey(t, a.Root(), "w:privacy")
	if got := keysOf(priv.Open()); got != "priv:photo priv:about priv:birthday priv:calls < x" || !priv.Inline || priv.Note == "" {
		t.Fatalf("the privacy: %s", got)
	}
	if got := itemByKey(t, priv.Open(), "priv:calls").Text; got != lang.T(lang.PrivCalls)+" "+lang.T(lang.PrivAll) {
		t.Fatalf("calls: %q", got)
	}
	itemByKey(t, itemByKey(t, priv.Open(), "priv:calls").Open(), "mode:contacts").Do()
	if got := keysOf(itemByKey(t, priv.Open(), "priv:calls").Open()); got != "mode: mode:contacts mode:nobody < x" {
		t.Fatalf("calls, on the page: %s", got)
	}
	// Settings → Privacy: the people apart too.
	calls := a.privacyMenu(contacts.PrivCalls, true)
	if got := keysOf(calls); got != "mode: mode:contacts mode:nobody never always < x" || !itemByKey(t, calls, "mode:contacts").Tick {
		t.Fatalf("our contacts: %s", got)
	}
	if got := itemByKey(t, calls, "always").Text; got != lang.T(lang.PrivAlwaysAllow)+" "+lang.T(lang.PrivAdd) {
		t.Fatalf("always, none: %q", got)
	}
	never := itemByKey(t, calls, "never").Open()
	itemByKey(t, never, "p:BOB").Do()
	if r := a.Store().Privacy(contacts.PrivCalls); len(r.Never) != 1 || r.Never[0] != "BOB" {
		t.Fatalf("Bob never: %+v", r)
	}
	itemByKey(t, a.apartMenu(contacts.PrivCalls, "always"), "p:BOB").Do() // into the other list
	if r := a.Store().Privacy(contacts.PrivCalls); len(r.Never) != 0 || len(r.Always) != 1 {
		t.Fatalf("Bob always: %+v", r)
	}
	if got := itemByKey(t, a.privacyMenu(contacts.PrivCalls, true), "always").Text; got != lang.T(lang.PrivAlwaysAllow)+" 1" {
		t.Fatalf("always, one: %q", got)
	}
	if got := keysOf(a.privacyMenu(contacts.PrivPhoto, true)); got != "mode: mode:contacts mode:nobody never < x" {
		t.Fatalf("the photo: %s", got)
	}
	done := itemByKey(t, a.Root(), "w:done")
	if done.Off {
		t.Fatal("Done off with a name")
	}
	done.Do()
	me := a.Store().Snapshot().Me
	if me == nil || me.Given != "Ann" || me.About != "hi" || (fill != "") != (me.Birthday == "1990-05-17") || !me.Has("200::1") {
		t.Fatalf("our card: %+v", me)
	}
	if got := keysOf(a.Root()); got != "contacts dial history invite settings x" {
		t.Fatalf("after the steps: %s", got)
	}
	if again := newWalled(conf, dir, "200::1", 7777); again.walled() {
		t.Fatal("the steps again at the next start")
	}
}

// Settings → Profile: our card, which card is ours; → Privacy: the four
// sections.
func TestProfile(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	if got := keysOf(a.profileMenu()); got != "me card < x" {
		t.Fatalf("the profile: %s", got)
	}
	if got := keysOf(itemByKey(t, a.settingsMenu(), "privacy").Open()); got != "priv:photo priv:about priv:birthday priv:calls < x" {
		t.Fatalf("the privacy: %s", got)
	}
}

// Nothing of the network before the first start's steps are done: Walled
// says so, WaitWelcomed waits for them (and gives up with its context).
func TestWaitWelcomed(t *testing.T) {
	a := newWalled(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	was := menuApp
	menuApp = a
	defer func() { menuApp = was }()
	if !Walled() {
		t.Fatal("a new Say is not walled")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if err := WaitWelcomed(ctx); err == nil {
		t.Fatal("waited through the wall")
	}
	done := make(chan error, 1)
	go func() { done <- WaitWelcomed(context.Background()) }()
	a.Store().Welcome()
	select {
	case err := <-done:
		if err != nil || Walled() {
			t.Fatalf("after the wall: %v, walled %v", err, Walled())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("still waiting after the wall")
	}
}
