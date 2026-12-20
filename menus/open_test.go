package menus

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A say: link (as cards keep it, as a URL, escaped): a device in the book
// opens the person's card; an address no one in the book has, the Call
// tab's field with that tab shown; not an address: nothing.
func TestOpenLink(t *testing.T) {
	dir := t.TempDir()
	writeCard(t, filepath.Join(dir, "bob.vcf"), "BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nFN:Bob\nitem1.URL:say:[201::1]\nEND:VCARD\n")
	a := newHome(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7777)
	ev := &menuEvents{}
	l := ListenMenu(ev)
	defer l.Stop()
	l.Use()
	for _, link := range []string{"say:[201::1]", "say://[201::1]:7777", "say:%5B201%3A%3A1%5D", "SAY:201::1"} {
		d, known, err := a.OpenLink(link)
		if err != nil || !known || d.Host != "201::1" || d.Port != 7777 {
			t.Fatalf("%s: %+v %v %v", link, d, known, err)
		}
		if got := ev.navigated[len(ev.navigated)-1]; got != `["contacts","p:BOB"]` {
			t.Fatalf("%s opened %s, not Bob's card", link, got)
		}
	}
	// The settings shown: their own "contacts" is not the Contacts tab.
	if err := l.Shown(`["settings"]`); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.OpenLink("say:[201::1]"); err != nil {
		t.Fatal(err)
	}
	if got := ev.navigated[len(ev.navigated)-1]; got != `["contacts","p:BOB"]` {
		t.Fatalf("from the settings a link opened %s, not Bob's card", got)
	}
	if a.dialedNow() != "" {
		t.Fatalf("the Call tab's field after a link to a person: %q", a.dialedNow())
	}
	d, known, err := a.OpenLink("say://[202::5]:7001")
	if err != nil || known || d.Host != "202::5" || d.Port != 7001 {
		t.Fatalf("an address not in the book: %+v %v %v", d, known, err)
	}
	if got := ev.navigated[len(ev.navigated)-1]; got != `["dial"]` {
		t.Fatalf("an address not in the book opened %s, not the Call tab", got)
	}
	if a.dialedNow() != d.Shown() {
		t.Fatalf("the Call tab's field: %q, want %q", a.dialedNow(), d.Shown())
	}
	if dial := item(t, a.Root(), "dial"); dial.Field.Value != "[202::5]:7001" {
		t.Fatalf("the Call tab's field: %q", dial.Field.Value)
	}
	if _, _, err := a.OpenLink("say:nothing"); err == nil {
		t.Fatal("not an address taken")
	}
}

// A card's file opened in Say waits among the new cards, under its first
// Say address, with only what a contact needs; one without a Say address
// is not taken.
func TestOpenCard(t *testing.T) {
	cfg := t.TempDir()
	a := newHome(filepath.Join(cfg, "c.json"), t.TempDir(), "200::1", 7777)
	file := filepath.Join(t.TempDir(), "carol.vcf")
	os.WriteFile(file, []byte("BEGIN:VCARD\nVERSION:3.0\nN:Lee;Carol;;;\nFN:Carol Lee\nNICKNAME:cc\nTEL:+1 555\nEMAIL:c@l.ee\n"+
		"item1.URL:say:[203::7]\nitem1.X-ABLabel:phone\nitem2.URL:https://example.com\nEND:VCARD\n"), 0o644)
	if err := a.OpenCard(file); err != nil {
		t.Fatal(err)
	}
	sn := a.Store().Snapshot()
	if len(sn.Pending) != 1 || sn.Pending[0].From != "203::7" || sn.Pending[0].Nick != "cc" || len(sn.Pending[0].Devices) != 1 {
		t.Fatalf("pending: %+v", sn.Pending)
	}
	kept, _ := filepath.Glob(filepath.Join(cfg, "*-pending", "*.vcf"))
	if len(kept) != 1 {
		t.Fatalf("kept: %v", kept)
	}
	for _, f := range kept {
		data, _ := os.ReadFile(f)
		for _, not := range []string{"TEL", "EMAIL", "example.com"} {
			if strings.Contains(string(data), not) {
				t.Fatalf("%s kept:\n%s", not, data)
			}
		}
	}
	none := filepath.Join(t.TempDir(), "none.vcf")
	os.WriteFile(none, []byte("BEGIN:VCARD\nVERSION:3.0\nFN:Nobody\nTEL:1\nEND:VCARD\n"), 0o644)
	if err := a.OpenCard(none); err == nil {
		t.Fatal("a card without a Say address taken")
	}
}

// A card of a name in the book, though it holds the name otherwise (FN
// alone): adding to that contact comes first, a new contact after it; the
// first taken, one person has both addresses.
func TestPendingSameNameFirst(t *testing.T) {
	book := t.TempDir()
	os.WriteFile(filepath.Join(book, "e.vcf"), []byte("BEGIN:VCARD\nVERSION:3.0\nUID:E1\nN:Денисюк;Евгений;;;\nFN:Евгений Денисюк\nitem1.URL:say:[204::1]\nEND:VCARD\n"), 0o644)
	a := newHome(filepath.Join(t.TempDir(), "c.json"), book, "200::1", 7777)
	file := filepath.Join(t.TempDir(), "card.vcf")
	os.WriteFile(file, []byte("BEGIN:VCARD\nVERSION:3.0\nFN:Евгений Денисюк\nitem1.URL:say:[204::2]\nEND:VCARD\n"), 0o644)
	if err := a.OpenCard(file); err != nil {
		t.Fatal(err)
	}
	sn := a.Store().Snapshot()
	if len(sn.Pending) != 1 {
		t.Fatalf("pending: %+v", sn.Pending)
	}
	items := a.pendingCardMenu(sn.Pending[0])
	if len(items) < 2 || items[0].Key != "into:E1" || items[1].Key != "confirm" {
		t.Fatalf("items: %v", keysOf(items))
	}
	items[0].Do()
	sn = a.Store().Snapshot()
	if p := sn.ByUID("E1"); len(sn.People) != 1 || p == nil || !p.Has("204::2") || !p.Has("204::1") {
		t.Fatalf("people: %+v", sn.People)
	}
}
