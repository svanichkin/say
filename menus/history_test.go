package menus

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/contacts"
)

// The history: a line a call, the newest first, ↙ for one that came, ↗ for
// one made; its name in the book, else its address; when, how long or not
// answered. Enter calls back; → is the contact, the card waiting from the
// address, or a new contact with it.
func TestHistoryMenu(t *testing.T) {
	dir := t.TempDir()
	writeCard(t, filepath.Join(dir, "bob.vcf"), "BEGIN:VCARD\nVERSION:3.0\nUID:bob\nFN:Bob\nN:;Bob;;;\nURL;TYPE=Mac:say://[201::1]\nEND:VCARD\n")
	a := newHome(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7000)
	eventually(t, "Bob read", func() bool { return len(a.Store().Snapshot().People) == 1 })

	if got := a.historyMenu(); got[0].Key != "none" || got[0].Text != lang.T(lang.HomeHistoryNone) {
		t.Fatalf("no calls: %+v", got[0])
	}
	h := a.Store().HistoryDir()
	at := time.Now().Add(-time.Hour)
	if _, err := contacts.WriteCall(h, contacts.Call{Peer: "201::1", From: "201::1", To: "200::1", At: at, Duration: 252 * time.Second, Answered: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := contacts.WriteCall(h, contacts.Call{Peer: "202::2", From: "200::1", To: "202::2", At: at.Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	items := a.historyMenu()
	if got := keysOf(items); !strings.HasPrefix(got, "call:202꞉꞉2/") || !strings.Contains(got, " call:201꞉꞉1/") || !strings.HasSuffix(got, " < x") {
		t.Fatalf("the calls: %s", got)
	}
	made, came := items[0], items[1]
	if made.Do == nil || made.Open == nil || !made.About || made.Enter == nil || made.Leave == nil {
		t.Fatalf("a call to an address not in the book: %+v", made)
	}
	made.Enter() // a new contact, the address on it
	if f := fieldOf(made.Open(), "addr:0"); f == nil || f.Value != "202::2" {
		t.Fatalf("the new contact's address: %+v", f)
	}
	a.newDraft("person")()
	if came.Do == nil || came.Open == nil || !came.About {
		t.Fatalf("a call from Bob: calls back, tells of Bob: %+v", came)
	}
	if _, ok := readAttrs(t, h); ok {
		if !strings.HasPrefix(came.Text, "↙ Bob  ") || !strings.HasSuffix(came.Text, " · 4:12") ||
			!strings.HasPrefix(made.Text, "↗ 202::2  ") || !strings.HasSuffix(made.Text, " · "+lang.T(lang.HomeNotAnswered)) {
			t.Fatalf("the lines: %q, %q", came.Text, made.Text)
		}
	}
	if got := keysOf(came.Open()); !strings.Contains(got, "<") {
		t.Fatalf("Bob's contact: %s", got)
	}
	// Their card came in the call: → is it, to be confirmed.
	a.Store().Received("202::2", []byte("BEGIN:VCARD\nVERSION:3.0\nFN:Cy\nN:;Cy;;;\nURL;TYPE=Mac:say://[202::2]\nEND:VCARD\n"))
	eventually(t, "Cy's card waits", func() bool { return a.pendingAt("202::2") != nil })
	if got := keysOf(a.historyMenu()[0].Open()); !strings.HasPrefix(got, "confirm ") {
		t.Fatalf("the card waiting: %s", got)
	}
	if d := a.deviceAt("202::2"); d.Port != contacts.DefaultPort {
		t.Fatalf("an address alone: %+v", d)
	}
}

// readAttrs reports whether the history's files take attributes here (the
// way of a call is known only then).
func readAttrs(t *testing.T, dir string) (string, bool) {
	for _, c := range contacts.ReadCalls(dir) {
		if c.From != "" {
			return c.From, true
		}
	}
	return "", false
}

func TestWhenOf(t *testing.T) {
	now := time.Date(2026, 12, 16, 21, 0, 0, 0, time.Local)
	for at, want := range map[time.Time]string{
		now.Add(-time.Hour):                           "20:00",
		time.Date(2026, 3, 1, 9, 5, 0, 0, time.Local): "01.03 09:05",
		time.Date(2025, 3, 1, 9, 5, 0, 0, time.Local): "01.03.2025 09:05",
	} {
		if got := whenOf(at, now); got != want {
			t.Errorf("whenOf(%v) = %q, want %q", at, got, want)
		}
	}
}

// The history's folder in the contacts' settings: chosen, kept.
func TestHistoryFolderItem(t *testing.T) {
	dir := t.TempDir()
	a := newHome(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7000)
	it, ok := a.historyFolderItem()
	if !ok || it.Field == nil || it.Field.Value != tilde(filepath.Join(dir, "history")) {
		t.Fatalf("the history's folder: %+v", it)
	}
	other := filepath.Join(t.TempDir(), "calls")
	it.Field.Submit(other)
	if a.Store().HistoryDir() != other {
		t.Fatalf("chosen %s, in use %s", other, a.Store().HistoryDir())
	}
	it.Field.Submit("") // nothing typed: as it was
	if a.Store().HistoryDir() != other {
		t.Fatal("an empty path chosen")
	}
}

// fieldOf is the field of the item key (nil: none).
func fieldOf(items []menu.Item, key string) *menu.Field {
	for _, it := range items {
		if it.Key == key {
			return it.Field
		}
	}
	return nil
}
