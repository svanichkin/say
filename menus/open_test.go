package menus

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A say: link: written as cards keep it, as a URL, escaped; a person with
// that address is found (their card opened), an address no one has is not.
func TestShowAddress(t *testing.T) {
	dir := t.TempDir()
	writeCard(t, filepath.Join(dir, "bob.vcf"), "BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nFN:Bob\nitem1.URL:say:[201::1]\nEND:VCARD\n")
	a := newHome(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7777)
	for _, link := range []string{"say:[201::1]", "say://[201::1]:7777", "say:%5B201::1%5D", "SAY:201::1"} {
		d, known, err := a.ShowAddress(link)
		if err != nil || !known || d.Host != "201::1" || d.Port != 7777 {
			t.Fatalf("%s: %+v %v %v", link, d, known, err)
		}
	}
	if d, known, err := a.ShowAddress("say:[202::5]:7001"); err != nil || known || d.Host != "202::5" || d.Port != 7001 {
		t.Fatalf("an unknown address: %+v %v %v", d, known, err)
	}
	if _, _, err := a.ShowAddress("say:nothing"); err == nil {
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
