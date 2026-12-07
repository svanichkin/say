package contacts

import (
	"path/filepath"
	"strings"
	"testing"
)

func testStore(t *testing.T, cards map[string]string, self string) *Store {
	t.Helper()
	dir := t.TempDir()
	for name, c := range cards {
		write(t, dir, name, c)
	}
	s := NewStore(filepath.Join(t.TempDir(), "c-contacts.json"), dir, "laptop", 7777, nil)
	s.SetSelf(self)
	return s
}

// Our card as sent: the names, the nickname, the devices with their labels;
// nothing else of the card (the photo, the phone).
func TestMyCardSent(t *testing.T) {
	s := testStore(t, map[string]string{"me.vcf": "BEGIN:VCARD\nVERSION:3.0\nUID:ME\nN:Ivanova;Alice;;;\nFN:Alice Ivanova\nNICKNAME:al\nTEL:+7 900\nPHOTO;ENCODING=b:AAAA\n" +
		"item1.URL:say:[200::1]\nitem1.X-ABLabel:laptop\nitem2.URL:say:[200::2]:7001\nitem2.X-ABLabel:phone\nEND:VCARD\n"}, "200::1")
	if s.Snapshot().Me == nil {
		t.Skip("no extended attributes: no card of ours in a folder")
	}
	data := string(s.MyCard())
	for _, want := range []string{"FN:Alice Ivanova", "NICKNAME:al", "say:[200::1]", "X-ABLabel:phone", "say:[200::2]:7001"} {
		if !strings.Contains(data, want) {
			t.Errorf("no %q in\n%s", want, data)
		}
	}
	for _, not := range []string{"TEL", "PHOTO", "UID"} {
		if strings.Contains(data, not) {
			t.Errorf("%s sent:\n%s", not, data)
		}
	}
}

// Our card given away (Share): as sent in a call, and the picture; still
// nothing else of the card (the phone, the email, the UID).
func TestShareCard(t *testing.T) {
	s := testStore(t, map[string]string{"me.vcf": "BEGIN:VCARD\nVERSION:3.0\nUID:ME\nN:Ivanova;Alice;;;\nFN:Alice Ivanova\nNICKNAME:al\nTEL:+7 900\nEMAIL:a@b.c\nNOTE:secret\nPHOTO;ENCODING=b;TYPE=JPEG:AAAA\n" +
		"item1.URL:say:[200::1]\nitem1.X-ABLabel:laptop\nitem2.URL:https://example.com\nEND:VCARD\n"}, "200::1")
	if s.Snapshot().Me == nil {
		t.Skip("no extended attributes: no card of ours in a folder")
	}
	data := string(s.ShareCard())
	for _, want := range []string{"FN:Alice Ivanova", "NICKNAME:al", "say:[200::1]", "X-ABLabel:laptop", "PHOTO;ENCODING=b;TYPE=JPEG:AAAA"} {
		if !strings.Contains(data, want) {
			t.Errorf("no %q in\n%s", want, data)
		}
	}
	for _, not := range []string{"TEL", "EMAIL", "NOTE", "UID", "example.com"} {
		if strings.Contains(data, not) {
			t.Errorf("%s given away:\n%s", not, data)
		}
	}
}

const bobCard = "BEGIN:VCARD\nVERSION:3.0\nN:Smith;Bob;;;\nFN:Bob Smith\nNICKNAME:bobby\n" +
	"item1.URL:say:[201::1]\nitem1.X-ABLabel:home\nitem2.URL:say:[201::2]\nitem2.X-ABLabel:phone\nEND:VCARD\n"

// A card from an address in the book: that person's; what it adds (a second
// device, the nickname) is written, nothing written over.
func TestReceivedKnown(t *testing.T) {
	s := testStore(t, map[string]string{"bob.vcf": "BEGIN:VCARD\nVERSION:3.0\nUID:B\nFN:Бобик\nitem1.URL:say:[201::1]\nitem1.X-ABLabel:дом\nEND:VCARD\n"}, "200::1")
	name, label := s.Received("201::1", []byte(bobCard))
	if name != "Бобик" || label != "дом" {
		t.Fatalf("shown as %q, %q", name, label)
	}
	p := s.Snapshot().ByUID("B")
	if p.Name() != "Бобик" || p.Nick != "bobby" || len(p.Devices) != 2 || p.Devices[0].Label != "дом" || p.Devices[1].Host != "201::2" {
		t.Fatalf("Bob after: %q %q %+v", p.Name(), p.Nick, p.Devices)
	}
	if len(s.Snapshot().Pending) != 0 {
		t.Fatal("a known address's card pending")
	}
}

// A device at a new address with a label the card has already is written
// numbered: "home 2", then "home 3"; the call shows it numbered.
func TestReceivedSameLabel(t *testing.T) {
	s := testStore(t, map[string]string{"bob.vcf": "BEGIN:VCARD\nVERSION:3.0\nUID:B\nFN:Bob\nitem1.URL:say:[201::1]\nitem1.X-ABLabel:home\nEND:VCARD\n"}, "200::1")
	card := func(host string) []byte {
		return []byte("BEGIN:VCARD\nVERSION:3.0\nFN:Bob\nitem1.URL:say:[201::1]\nitem1.X-ABLabel:home\nitem2.URL:say:[" + host + "]\nitem2.X-ABLabel:Home\nEND:VCARD\n")
	}
	s.Received("201::1", card("201::7"))
	if _, label := s.Received("201::7", card("201::8")); label != "Home 2" {
		t.Fatalf("shown as %q", label)
	}
	p := s.Snapshot().ByUID("B")
	var got []string
	for _, d := range p.Devices {
		got = append(got, d.Host+" "+d.Label)
	}
	if strings.Join(got, ", ") != "201::1 home, 201::7 Home 2, 201::8 Home 3" {
		t.Fatalf("Bob's devices: %v", got)
	}
}

// A card from an address not in the book waits, pending; confirmed it is a
// new card (or added to the one of that name); deleted it is gone.
func TestReceivedPending(t *testing.T) {
	s := testStore(t, map[string]string{"bob2.vcf": "BEGIN:VCARD\nVERSION:3.0\nUID:B2\nN:Smith;Bob;;;\nFN:Bob Smith\nitem1.URL:say:[209::9]\nEND:VCARD\n"}, "200::1")
	s.Received("201::1", []byte(bobCard))
	sn := s.Snapshot()
	if len(sn.Pending) != 1 || sn.Pending[0].From != "201::1" || len(sn.People) != 1 {
		t.Fatalf("pending %d, people %d", len(sn.Pending), len(sn.People))
	}
	same := sn.SameName(sn.Pending[0].Person)
	if len(same) != 1 || same[0].UID != "B2" {
		t.Fatalf("the same name: %+v", same)
	}
	if err := s.Confirm(sn.Pending[0], "B2"); err != nil {
		t.Fatal(err)
	}
	sn = s.Snapshot()
	if p := sn.ByUID("B2"); len(sn.Pending) != 0 || len(p.Devices) != 3 || p.Nick != "bobby" {
		t.Fatalf("added to Bob: %+v, pending %d", p, len(sn.Pending))
	}
	s.Received("203::3", []byte("BEGIN:VCARD\nVERSION:3.0\nFN:Eve\nitem1.URL:say:[203::3]\nEND:VCARD\n"))
	s.Reject(s.Snapshot().Pending[0])
	if len(s.Snapshot().Pending) != 0 {
		t.Fatal("deleted, still pending")
	}
	s.Received("204::4", []byte("BEGIN:VCARD\nVERSION:3.0\nN:;Carol;;;\nFN:Carol\nitem1.URL:say:[204::4]\nEND:VCARD\n"))
	if err := s.Confirm(s.Snapshot().Pending[0], ""); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.Snapshot().byHost("204::4"); p == nil || p.Name() != "Carol" {
		t.Fatalf("Carol confirmed: %+v", p)
	}
}

// A received card without the device it came from is not kept; names come
// plain (no terminal sequences).
func TestReceivedChecked(t *testing.T) {
	s := testStore(t, nil, "200::1")
	s.Received("205::5", []byte("BEGIN:VCARD\nVERSION:3.0\nFN:Mallory\nitem1.URL:say:[201::1]\nEND:VCARD\n"))
	if len(s.Snapshot().Pending) != 0 {
		t.Fatal("a card without its own device kept")
	}
	name, _ := s.Received("206::6", []byte("BEGIN:VCARD\nVERSION:3.0\nFN:Ev\x1b[2Je\nitem1.URL:say:[206::6]\nEND:VCARD\n"))
	if name != "Ev[2Je" || len(s.Snapshot().Pending) != 1 {
		t.Fatalf("shown as %q, pending %d", name, len(s.Snapshot().Pending))
	}
}

// With no card of our own, the card sent is this device alone, named as
// the computer: never nothing.
func TestMyCardWithoutOne(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "s.json"), t.TempDir(), "laptop", 7001, nil)
	s.SetSelf("200::9")
	p, err := parseShared(s.MyCard())
	if err != nil || p.Nick != hostName() || len(p.Devices) != 1 || p.Devices[0].Host != "200::9" || p.Devices[0].Label != "laptop" {
		t.Fatalf("the card sent: %+v (%v)", p, err)
	}
}

// A folder without a card of ours gets one at start: the computer's name,
// this device on it, marked ours.
func TestMyCardMadeAtStart(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(filepath.Join(t.TempDir(), "s.json"), dir, "laptop", 7001, nil)
	s.SetSelf("200::9")
	me := s.Snapshot().Me
	if me == nil || me.Nick != hostName() || !me.Has("200::9") {
		t.Fatalf("our card: %+v", me)
	}
	s2 := NewStore(filepath.Join(t.TempDir(), "s.json"), dir, "laptop", 7001, nil) // a second start: kept, not made again
	s2.SetSelf("200::9")
	if n := len(s2.Snapshot().All); n != 1 || s2.Snapshot().Me == nil {
		t.Fatalf("after a second start: %d cards, ours %v", n, s2.Snapshot().Me)
	}
}
