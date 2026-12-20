//go:build ((linux && !android) || freebsd || netbsd) && cgo

package gtk

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/svanichkin/say/desk/model"
	shape "github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
)

// effects are the looks of a person's picture to be looked at.
var effects = []shape.Face{
	{Chosen: true, Form: shape.FormWide, Round: 20},
	{Chosen: true, Form: shape.FormSquare, Round: 100, Neon: 80, Hue: 300},
	{Chosen: true, Form: shape.FormStar, Round: 30, Points: 5, Deep: 50, Split: 60, Neon: 60, Hue: 190, Motion: 40},
	{Chosen: true, Form: shape.FormSquare, Round: 40, Split: 100, Fade: 40, Curve: shape.CurvePixels, Grain: 40, Scatter: 50},
}

// The window's pages drawn into pictures, to be looked at: the folder in
// SAY_SHOTS, the window on a display of the test's own (Xvfb). No Say is
// run: people of the test's own, no network, no camera.
func TestShots(t *testing.T) {
	dir := os.Getenv("SAY_SHOTS")
	if dir == "" {
		t.Skip("SAY_SHOTS: the folder for the pictures")
	}
	people := t.TempDir()
	for uid, name := range map[string][2]string{"ANNA": {"Anna", "Berg"}, "BOB": {"Bob", "Smith"}, "CLEO": {"Cleo", "Marsh"}} {
		card := "BEGIN:VCARD\nVERSION:3.0\nUID:" + uid + "\nN:" + name[1] + ";" + name[0] + ";;;\nFN:" + name[0] + " " + name[1] +
			"\nitem1.URL:say:[201::" + uid[:1] + "]\nitem1.X-ABLabel:home\nEND:VCARD\n"
		if err := os.WriteFile(filepath.Join(people, uid+".vcf"), []byte(card), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: welcomedConf(t), Contacts: people, Port: 7777}); err != nil {
		t.Fatal(err)
	}
	menus.SetAppearance(model.FaceItems)
	if err := menus.StartMenu(); err != nil {
		t.Fatal(err)
	}
	m := model.NewMenu(nil)
	defer m.Stop()
	m.Changed, m.ChooseFile = Changed, ChooseFile
	Open(m, Options{Own: []model.Own{{Key: "quit", Text: "Quit", Do: func() {}}}})
	wait := func(f func()) {
		done := make(chan struct{})
		do(func() { f(); close(done) })
		<-done
	}
	shoot := func(name string) {
		time.Sleep(700 * time.Millisecond)
		if out, err := exec.Command("import", "-window", "root", filepath.Join(dir, name+".png")).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", name, err, out)
		}
	}
	model.JoinAs(true, 3, 0)
	Window(true)
	if alone {
		t.Fatal("no display")
	}
	shoot("join")
	wait(func() { model.JoinOver(); askJoining() })
	was := shape.FaceNow()
	defer shape.SetFace(was)
	for i, at := range [][]string{{"contacts"}, {"contacts", "BOB"}, {"contacts", "+"}, {"dial"}, {"settings"}, {"settings", "interface"}, {"settings", "device"}, {"settings", "contacts"}, {"settings", "diag"}} {
		wait(func() {
			if len(at) == 2 && at[1] == "BOB" {
				m.Open(at[:1], false)
				for _, it := range m.Columns()[1].Items {
					if it.Text == "Bob Smith" {
						at = []string{at[0], it.Key}
					}
				}
			}
			if !m.Open(at, false) {
				m.Open(at, false) // a form to fill is left at the second try
			}
			redraw()
		})
		shoot("page-" + strconv.Itoa(i))
		if i == 1 { // the card's edit button
			wait(func() { nav.way.Press(model.PageLine{Item: menus.Item{Act: model.ActEdit}}); redraw() })
			shoot("page-1-edited")
		}
	}
	// Narrowed (a phone's width): the page shown stays, the tabs float at
	// the bottom; back, the list of parts.
	sizedTo := func(w, h int) {
		win.o.Place = func() (model.Place, bool) { return model.Place{W: w, H: h}, true }
		takePlace()
	}
	wait(func() { m.Open([]string{"contacts"}, false); redraw(); sizedTo(360, 640) })
	shoot("narrow-page")
	wait(func() { nav.way.Back(); redraw() })
	shoot("narrow-list")
	wait(func() { sizedTo(900, 640); win.o.Place = nil })
	for e, f := range effects {
		wait(func() {
			shape.SetFace(f)
			m.Open([]string{"settings"}, false) // asked for again
			m.Open([]string{"settings", "look"}, false)
			redraw()
		})
		shoot("look-" + strconv.Itoa(e))
	}
	wait(func() {
		shape.SetFace(was)
		talk.ring = &ringing{who: "Bob Smith", host: "201::B", head: "Incoming call", accept: "Accept", ghost: "Ghost", no: "Decline"}
		screen()
	})
	shoot("ring")
	wait(func() { talk.ring = nil; talk.figures = [2]bool{true, true} })
	grey := make([]byte, 64*36*4)
	for i := range grey {
		grey[i] = byte(i / 40)
		if i%4 == 3 {
			grey[i] = 255
		}
	}
	Call(true)
	video{}.Frame(64, 36, grey)
	wait(func() {
		said([]model.Line{{Text: "Hi! Do you see me?"}, {Text: "Yes, and I hear you well. Say it once more, it is a line long enough to be broken in two, to see how it stands.", Local: true}, {Text: "Good"}})
	})
	shoot("talk")
	for e, f := range effects {
		wait(func() { shape.SetFace(f); placeTalk() })
		shoot("talk-effect-" + strconv.Itoa(e))
	}
	Call(false)
	Window(false)
	wait(func() {})
}

// welcomedConf is a configuration's path whose contacts' settings have the
// first start's steps done.
func welcomedConf(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "c-contacts.json"), []byte(`{"welcomed":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(d, "c.json")
}
