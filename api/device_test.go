package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/say/core"
	"github.com/svanichkin/say/core/home"
)

// + in a card's form adds a device and opens it; left with neither a
// label nor an address, the device is gone from the form; given a label,
// it stays; − takes one out.
func TestEmptyDeviceDropped(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bob.vcf"), []byte("BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\nitem1.URL:say:[201::1]\nitem1.X-ABLabel:home\nEND:VCARD\n"), 0o644)
	core.LoadPrefs("", false, false)
	UseMenu(home.New(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7777))
	ev := &menuEvents{}
	ListenMenu(ev)
	for _, form := range []string{`["contacts","p:BOBBob Smith","edit"]`} {
		MenuEnter(form)
		MenuShown(form)
		before := len(items(t, form))
		if err := MenuDo(form[:len(form)-1] + `,"+"]`); err != nil {
			t.Fatal(err)
		}
		if len(ev.navigated) == 0 {
			t.Fatalf("%s: + opened nothing", form)
		}
		dev := ev.navigated[len(ev.navigated)-1]
		if n := len(items(t, form)); n != before+1 {
			t.Fatalf("%s: %d items after +, %d before", form, n, before)
		}
		MenuLeave(dev) // back, nothing typed
		ok := false
		for end := time.Now().Add(time.Second); time.Now().Before(end) && !ok; time.Sleep(10 * time.Millisecond) {
			ok = len(items(t, form)) == before
		}
		if !ok {
			t.Fatalf("%s: the empty device stayed", form)
		}
		// Given a label, it stays.
		MenuDo(form[:len(form)-1] + `,"+"]`)
		dev = ev.navigated[len(ev.navigated)-1]
		MenuSet(dev[:len(dev)-1]+`,"label"]`, "work")
		MenuLeave(dev)
		if n := len(items(t, form)); n != before+1 {
			t.Fatalf("%s: a labelled device gone (%d items)", form, n)
		}
		// − on a new device: out of the form, back to it.
		MenuDo(form[:len(form)-1] + `,"+"]`)
		dev = ev.navigated[len(ev.navigated)-1]
		MenuShown(dev)
		if err := MenuDo(dev[:len(dev)-1] + `,"del"]`); err != nil {
			t.Fatalf("%s: − on a new device: %v", form, err)
		}
		if back := ev.navigated[len(ev.navigated)-1]; back != form {
			t.Fatalf("%s: − went to %s", form, back)
		}
		if n := len(items(t, form)); n != before+1 {
			t.Fatalf("%s: %d items after −, the labelled one kept: %d wanted", form, n, before+1)
		}
		MenuLeave(form)
	}
}

// A new person's form: each device a label and an address in the form,
// one pair empty at the end; an address typed in it, another pair comes;
// erased, its pair goes.
func TestNewPersonPairs(t *testing.T) {
	core.LoadPrefs("", false, false)
	UseMenu(home.New(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777))
	ListenMenu(&menuEvents{})
	form := `["contacts","+"]`
	MenuEnter(`["contacts"]`)
	MenuEnter(form)
	MenuShown(form)
	keys := func() string {
		js, _ := Menu(form)
		var col []Item
		json.Unmarshal([]byte(js), &col)
		var ks []string
		for _, it := range col {
			ks = append(ks, it.Key)
		}
		return strings.Join(ks, " ")
	}
	wait := func(want string) {
		t.Helper()
		for end := time.Now().Add(time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if keys() == want {
				return
			}
		}
		t.Fatalf("the form: %s, not %s", keys(), want)
	}
	wait("given family middle nick label:0 addr:0 < x")
	MenuSet(`["contacts","+","label:0"]`, "home")
	MenuSet(`["contacts","+","addr:0"]`, "[201::5]")
	wait("given family middle nick label:0 addr:0 label:1 addr:1 < x")
	MenuSet(`["contacts","+","addr:1"]`, "[201::6]")
	wait("given family middle nick label:0 addr:0 label:1 addr:1 label:2 addr:2 < x")
	MenuSet(`["contacts","+","addr:0"]`, "") // erased: its pair goes
	wait("given family middle nick label:0 addr:0 label:1 addr:1 < x")
	if c := items(t, form); c["addr:0"].Field.Value != "201::6" {
		t.Fatalf("the first pair now: %q", c["addr:0"].Field.Value)
	}
	MenuLeave(form)
}
