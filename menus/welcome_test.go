package menus

import (
	"os"
	"path/filepath"
	"testing"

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

// The first start's steps, a wall: hello, the folder (the system's book
// not given), who we are (a card of the book chosen), who gets our
// picture; Done opens Say's menu, and it stays open at the next start.
func TestWall(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bob.vcf"), []byte("BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\nEND:VCARD\n"), 0o644)
	conf := filepath.Join(t.TempDir(), "c.json")
	a := newWalled(conf, dir, "200::1", 7777)
	if got := keysOf(a.Root()); got != "w:name w:line w:start x" {
		t.Fatalf("hello: %s", got)
	}
	itemByKey(t, a.Root(), "w:start").Do()
	book := a.Root()
	if itemByKey(t, book, "dir").Text != tilde(dir) || itemByKey(t, book, "w:go").Do == nil {
		t.Fatalf("the folder: %s", keysOf(book))
	}
	itemByKey(t, book, "w:go").Do()
	me := a.Root()
	if me[0].Key != "w:who" || me[1].Key != "w:find" || me[2].Key != "p:BOB" || itemByKey(t, me, "+").Open == nil {
		t.Fatalf("who we are: %s", keysOf(me))
	}
	me[1].Field.Preview("ali")
	if got := keysOf(a.Root()); got != "w:who w:find + x" {
		t.Fatalf("no Ali: %s", got)
	}
	me[1].Field.Set("sm b")
	if me = a.Root(); me[2].Key != "p:BOB" || me[1].Field.Value != "sm b" {
		t.Fatalf("Bob Smith by «sm b»: %s", keysOf(me))
	}
	me[2].Do()
	if sn := a.Store().Snapshot(); sn.Me == nil || sn.Me.UID != "BOB" {
		t.Fatalf("ours: %+v", sn.Me)
	}
	photo := a.Root()
	if itemByKey(t, photo, "photo").Text != lang.T(lang.WelcomePhoto)+" "+lang.T(lang.WelcomePhotoAll) {
		t.Fatalf("the picture: %s", keysOf(photo))
	}
	itemByKey(t, a.photoToMenu(), "to:"+contacts.PhotoContacts).Do()
	if a.Store().Snapshot().PhotoTo != contacts.PhotoContacts || itemByKey(t, a.Root(), "photo").Text != lang.T(lang.WelcomePhoto)+" "+lang.T(lang.WelcomePhotoContacts) {
		t.Fatal("to contacts: not kept")
	}
	itemByKey(t, a.Root(), "w:done").Do()
	if got := keysOf(a.Root()); got != "contacts dial history invite settings x" {
		t.Fatalf("after the steps: %s", got)
	}
	if again := newWalled(conf, dir, "200::1", 7777); again.walled() {
		t.Fatal("the steps again at the next start")
	}
}

// A card known as ours: «Is this you?», Yes to the picture's step; another
// asked for: the cards to choose from.
func TestWallIsThisYou(t *testing.T) {
	a := newWalled(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	if _, err := a.Store().CreateMe("", func(p *contacts.Person) { p.Given = "Sergey" }); err != nil {
		t.Fatal(err)
	}
	a.wallTo(wallMe)
	you := a.Root()
	if you[0].Key != "w:you" || itemByKey(t, you, "w:me").Text != "Sergey" {
		t.Fatalf("is this you: %s", keysOf(you))
	}
	itemByKey(t, you, "w:other").Do()
	if got := a.Root(); got[0].Key != "w:who" {
		t.Fatalf("another: %s", keysOf(got))
	}
	a.wallTo(wallMe)
	itemByKey(t, a.Root(), "w:yes").Do()
	if itemByKey(t, a.Root(), "w:done").Do == nil {
		t.Fatal("not at the picture's step")
	}
}

// Settings → Profile: our card, who gets our picture, which card is ours.
func TestProfile(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	if got := keysOf(a.profileMenu()); got != "me photo card < x" {
		t.Fatalf("the profile: %s", got)
	}
}
