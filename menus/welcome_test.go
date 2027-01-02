package menus

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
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
	// Done waits for both names, typed or filled in; an erased one is none.
	for _, n := range []struct {
		given, family string
		off           bool
	}{{"", "", true}, {"Ann", "", true}, {"", "Bell", true}, {" ", "Bell", true}, {"Ann", "Bell", false}, {"Ann", "", true}, {"Ann", "Bell", false}} {
		itemByKey(t, a.Root(), "given").Field.Set(n.given)
		itemByKey(t, a.Root(), "family").Field.Set(n.family)
		if off := itemByKey(t, a.Root(), "w:done").Off; off != n.off {
			t.Fatalf("Done, %q %q: off %v", n.given, n.family, off)
		}
	}
	if storage != "" { // and for the contacts' storage
		choose := func(key string) { itemByKey(t, itemByKey(t, a.Root(), "w:storage").Open(), key).Do() }
		if choose("s:none"); !itemByKey(t, a.Root(), "w:done").Off {
			t.Fatal("Done with the storage not chosen")
		}
		if choose("folder"); itemByKey(t, a.Root(), "w:done").Off {
			t.Fatal("Done off with all chosen")
		}
	}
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
	if got := keysOf(calls); got != "mode: mode:contacts mode:nobody exceptions < x" || !itemByKey(t, calls, "mode:contacts").Tick {
		t.Fatalf("our contacts: %s", got)
	}
	group := itemByKey(t, calls, "exceptions")
	if group.Text != lang.T(lang.PrivExceptions) || keysOf(group.Open()) != "never always < x" {
		t.Fatal(group.Text, keysOf(group.Open()))
	}
	calls = group.Open()
	if got := itemByKey(t, calls, "always").Text; got != lang.T(lang.PrivAlwaysAllow) {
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
	if got := itemByKey(t, group.Open(), "always").Text; got != lang.T(lang.PrivAlwaysAllow)+" 1" {
		t.Fatalf("always, one: %q", got)
	}
	if got := itemByKey(t, a.privacyMenu(contacts.PrivCalls, true), "exceptions").Text; got != lang.T(lang.PrivExceptions)+" 1" {
		t.Fatal(got)
	}
	done := itemByKey(t, a.Root(), "w:done")
	if done.Off {
		t.Fatal("Done off with both names and the storage chosen")
	}
	done.Do()
	me := a.Store().Snapshot().Me
	if me == nil || me.Given != "Ann" || me.Family != "Bell" || me.About != "hi" || (fill != "") != (me.Birthday == "1990-05-17") || !me.Has("200::1") {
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
// sections, the local network and P2P.
func TestProfile(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	if got := keysOf(a.profileMenu()); got != "me card < x" {
		t.Fatalf("the profile: %s", got)
	}
	if got := keysOf(itemByKey(t, a.settingsMenu(), "privacy").Open()); got != "priv:photo priv:about priv:birthday priv:calls lan p2p services < x" {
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

// fakePhone is an app's ways, for the tests.
type fakePhone struct {
	mu         sync.Mutex
	name, used string
}

func (p *fakePhone) FolderName() string { p.mu.Lock(); defer p.mu.Unlock(); return p.name }
func (p *fakePhone) UseFolder(uri string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.used, p.name = uri, map[bool]string{true: "Cards"}[uri != ""]
	return nil
}
func (p *fakePhone) OpenSettings() {}
func (p *fakePhone) at() string    { p.mu.Lock(); defer p.mu.Unlock(); return p.used }

// The folder of cards on a phone whose system gives the app alone a way to
// it: chosen in its own chooser, its name shown; then Say's own again.
func TestPhoneFolder(t *testing.T) {
	a := newWalled(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	if got := a.phoneFolderItems(); got != nil {
		t.Fatalf("no phone, and %s", keysOf(got))
	}
	p := &fakePhone{}
	SetPhone(p)
	defer SetPhone(nil)
	used := func(uri string) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); p.at() != uri; time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("not used: %q", uri)
			}
		}
	}
	items := a.phoneFolderItems()
	if keysOf(items) != "dir" || items[0].Field.Choose != "folder" || items[0].Field.Placeholder != lang.T(lang.HomeChooseFolder) {
		t.Fatalf("%s %+v", keysOf(items), items[0].Field)
	}
	items[0].Field.Submit("content://tree/1")
	used("content://tree/1")
	items = a.phoneFolderItems()
	if keysOf(items) != "dir dir:own" || items[0].Field.Placeholder != "Cards" {
		t.Fatalf("chosen: %s %+v", keysOf(items), items[0].Field)
	}
	items[1].Do()
	used("")
	if keysOf(a.phoneFolderItems()) != "dir" {
		t.Fatal("Say's own again, and the name still")
	}
}

// aBook is a phone's address book of one card, as the app gives it.
type aBook struct {
	mu      sync.Mutex
	written []string
}

func (b *aBook) Status() int         { return contacts.Granted }
func (b *aBook) Ask() bool           { return true }
func (b *aBook) Photo(string) []byte { return []byte{1, 2, 3} }
func (b *aBook) Follow(bool)         {}
func (b *aBook) Read() string {
	return `{"people":[{"id":"7","given":"Ann","family":"Bell","nick":"Annie","photo":true}]}`
}
func (b *aBook) Write(card string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.written = append(b.written, card)
	return `{"id":"7"}`
}

// The form filled in from a card of the system's book the contacts are
// kept in: that card is ours, no copy beside it, its nickname kept and its
// picture not written again. A process of its own: the book is the
// program's one for good.
func TestWallSameCard(t *testing.T) {
	if os.Getenv("SAY_BOOK") == "" {
		c := exec.Command(os.Args[0], "-test.run=^TestWallSameCard$")
		c.Env = append(os.Environ(), "SAY_BOOK=1")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return
	}
	b := &aBook{}
	contacts.SetSystemBook(b)
	a := newWalled(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	itemByKey(t, a.Root(), "w:start").Do()
	if _, err := a.Store().ConnectSystem(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200 && len(a.Store().Snapshot().All) == 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	card := filepath.Join(t.TempDir(), "chosen.vcf") // the window's file: no UID of the book's
	os.WriteFile(card, []byte("BEGIN:VCARD\nVERSION:3.0\nN:Bell;Ann;;;\nFN:Ann Bell\nNICKNAME:Annie\nEND:VCARD\n"), 0o644)
	itemByKey(t, a.Root(), "w:fill").Field.Submit(card)
	itemByKey(t, a.Root(), "w:done").Do()
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.written) == 0 {
		t.Fatal("our card not written")
	}
	for _, w := range b.written {
		if !strings.Contains(w, `"id":"7"`) || !strings.Contains(w, "Annie") || strings.Contains(w, `"image"`) {
			t.Fatalf("not the card it was filled in from: %s", w)
		}
	}
}

func TestPrivacyExceptions(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	for _, sec := range contacts.PrivSections {
		for mode, key := range map[string]string{contacts.ModeAll: "never", contacts.ModeNobody: "always", contacts.ModeContacts: "exceptions"} {
			itemByKey(t, a.privacyMenu(sec, true), "mode:"+mode).Do()
			rows := a.privacyMenu(sec, true)
			if got := keysOf(rows); got != "mode: mode:contacts mode:nobody "+key+" < x" {
				t.Fatal(sec, mode, got)
			}
			it := itemByKey(t, rows, key)
			if it.Text != lang.T(lang.PrivExceptions) || it.Name != it.Text || !it.Apart {
				t.Fatal(sec, mode, it.Text)
			}
			next := it.Open()
			if key == "exceptions" {
				if keysOf(next) != "never always < x" || next[0].Text == next[1].Text {
					t.Fatal(sec, keysOf(next))
				}
			} else if next[0].Field == nil {
				t.Fatal("expected people search", sec, mode)
			}
		}
	}
}

func TestPrivacyOnlySavedContacts(t *testing.T) {
	dir := t.TempDir()
	writeCard(t, filepath.Join(dir, "bob.vcf"), "BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nFN:Bob\nN:;Bob;;;\nURL;TYPE=Mac:say://[201::1]\nURL;TYPE=Phone:say://[201::2]\nEND:VCARD\n")
	a := newHome(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7777)
	eventually(t, "Bob read", func() bool { return len(a.Store().Snapshot().People) == 1 })
	const unknown = "202::2"
	if _, err := contacts.WriteCall(a.Store().HistoryDir(), contacts.Call{Peer: unknown, From: unknown, To: "200::1", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	for _, sec := range contacts.PrivSections {
		r := contacts.Rule{Mode: contacts.ModeContacts, Never: []string{contacts.Addressed(unknown)}, Always: []string{"BOB"}}
		if err := a.Store().SetPrivacy(sec, r); err != nil {
			t.Fatal(err)
		}
		group := itemByKey(t, a.privacyMenu(sec, true), "exceptions")
		if group.Text != lang.T(lang.PrivExceptions)+" 1" {
			t.Fatal(sec, group.Text)
		}
		for _, list := range []string{"never", "always"} {
			item := itemByKey(t, group.Open(), list)
			rows := item.Open()
			if got := keysOf(rows); got != "find p:BOB < x" || rows[1].Tick != (list == "always") {
				t.Fatal(sec, list, got)
			}
			rows[0].Field.Set(unknown)
			if got := keysOf(item.Open()); got != "find < x" {
				t.Fatal(sec, list, got)
			}
			item.Leave()
		}
		itemByKey(t, a.apartMenu(sec, "always"), "p:BOB").Do()
		if got := itemByKey(t, a.privacyMenu(sec, true), "exceptions").Text; got != lang.T(lang.PrivExceptions) {
			t.Fatal(sec, got)
		}
		if saved := a.Store().Privacy(sec); len(saved.Never) != 1 || saved.Never[0] != contacts.Addressed(unknown) {
			t.Fatal("lost existing restriction")
		}
	}
}
