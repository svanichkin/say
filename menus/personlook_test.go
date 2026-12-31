package menus

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/svanichkin/saycore/contacts"
)

// Внешность of a contact: the app's items for them, their picture over each
// column but one shown in its place, no ghost mode's; what is chosen shows at
// once and goes on to their card a moment later. Our card has none.
func TestPersonLook(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bob.vcf"), []byte("BEGIN:VCARD\r\nVERSION:3.0\r\nUID:BOB\r\nFN:Bob\r\nN:;Bob;;;\r\nURL:say://[201::2]\r\nEND:VCARD\r\n"), 0o600)
	a := newHome(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7777)
	me, err := a.Store().CreateMe("", func(p *contacts.Person) { p.Given = "Me" })
	if err != nil {
		t.Fatal(err)
	}
	was := menuApp
	menuApp = a
	SetAppearance(func(who string) []Own {
		return []Own{{Key: "shape", Text: who, Open: func() []Own {
			return []Own{{Key: "form", Text: "Form", InPlace: true, Open: func() []Own {
				return []Own{{Key: "x", Text: "X", Tick: true, Do: func() {}}, {Key: "y", Text: "Y", Do: func() {}}}
			}}}
		}}}
	})
	defer func() { SetAppearance(nil); menuApp = was }()

	for _, it := range a.personMenu(me) {
		if it.Key == "look" {
			t.Fatal("on our card")
		}
	}
	col := item(t, a.personMenu("BOB"), "look").Open()
	shape := item(t, col, "shape")
	if !col[0].Picture || col[0].Avatar.UID != "BOB" || shape.Text != "BOB" || len(col) != 4 {
		t.Fatalf("Внешность: %+v", col)
	}
	form := item(t, shape.Open(), "form")
	if first := shape.Open()[0]; !first.Picture || !form.Open()[0].Picture {
		t.Fatalf("no picture over a group: %+v", first)
	}
	if kind, items, _ := inlineOf(form); kind != "choice" || len(items) != 2 {
		t.Fatalf("in its place: %q %+v", kind, items)
	}
	for _, it := range a.appearanceItem().Open() {
		if it.Picture || it.Key == "shape" && it.Text != "" {
			t.Fatalf("ours: %+v", it)
		}
	}

	if PersonLook("BOB") != nil {
		t.Fatal("a look by itself")
	}
	SetPersonLook("BOB", []byte("1"))
	SetPersonLook("BOB", []byte("2"))
	if string(PersonLook("BOB")) != "2" || a.Store().Snapshot().ByUID("BOB").Look() != nil {
		t.Fatal("not shown at once, or written at once")
	}
	on := func(want string) {
		t.Helper()
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			personLooks.Lock()
			waits := len(personLooks.waiting)
			personLooks.Unlock()
			if waits == 0 && string(a.Store().Snapshot().ByUID("BOB").Look()) == want && string(PersonLook("BOB")) == want {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("not %q on the card", want)
			}
		}
	}
	on("2")
	SetPersonLook("BOB", nil)
	on("")
}
