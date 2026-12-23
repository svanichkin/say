//go:build ((linux && !android) || freebsd || netbsd) && cgo

package gtk

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
)

// The first start drawn into pictures (the folder in SAY_FIRST), the window
// on a display of the test's own (Xvfb): the welcome, our card's page, its
// end; Done pressed, the menu.
func TestFirstStart(t *testing.T) {
	dir := os.Getenv("SAY_FIRST")
	if dir == "" {
		t.Skip("SAY_FIRST: the folder for the pictures")
	}
	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: filepath.Join(t.TempDir(), "c.json"), Contacts: t.TempDir(), Port: 7777}); err != nil {
		t.Fatal(err)
	}
	if err := menus.StartMenu(); err != nil {
		t.Fatal(err)
	}
	own := []model.Own{{Key: "open", Text: "Open Say"}, {Key: "quit", Text: "Quit", Do: func() {}}} // the program's own, as Say has them (cmd/sayapp/tray.go)
	m := model.NewMenu(own)
	defer m.Stop()
	m.Changed, m.ChooseFile = Changed, ChooseFile
	icon, err := os.ReadFile("../../gui/icon/icon-256.png")
	if err != nil {
		t.Fatal(err)
	}
	Open(m, Options{Own: own, Logo: icon})
	wait := func(f func()) {
		done := make(chan struct{})
		do(func() { f(); close(done) })
		<-done
	}
	look := func(name string, kinds ...model.RowKind) {
		t.Helper()
		time.Sleep(900 * time.Millisecond)
		wait(func() {
			for _, r := range page.rows {
				if k := r.line.Item.Key; k == "open" || k == "quit" {
					t.Errorf("%s: the program's own %s on it", name, r.line.Item.Text)
				}
			}
			for i, k := range kinds {
				if i >= len(page.rows) || page.rows[i].kind != k {
					t.Errorf("%s: line %d is not of kind %d", name, i, k)
				}
			}
		})
		if out, err := exec.Command("import", "-window", "root", filepath.Join(dir, name+".png")).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", name, err, out)
		}
	}
	next := func() {
		wait(func() {
			for _, r := range page.rows {
				if r.kind == model.RowNext {
					r.press()
					return
				}
			}
			t.Error("no button")
		})
	}
	model.JoinOver()
	Window(true)
	if alone {
		t.Fatal("no display")
	}
	look("first-0", model.RowTitle, model.RowWords, model.RowNext)
	next()
	look("first-1", model.RowTitle, model.RowPicture, model.RowField)
	wait(func() { // all of it seen
		win.o.Place = func() (model.Place, bool) { return model.Place{W: 900, H: 1200}, true }
		takePlace()
		win.o.Place = nil
	})
	look("first-2-whole")
	// Typed, not entered: Done waits for both names.
	for _, n := range []struct {
		key, text string
		off       bool
	}{{"given", "Anna", true}, {"family", "Bell", false}, {"family", "", true}, {"family", "Bell", false}} {
		wait(func() {
			for _, r := range page.rows {
				if r.line.Item.Key == n.key {
					setText(r.w, n.text)
				}
			}
		})
		time.Sleep(300 * time.Millisecond)
		wait(func() {
			for _, r := range page.rows {
				if r.kind == model.RowNext && r.line.Item.Off != n.off {
					t.Errorf("Done, %s %q: off %v", n.key, n.text, r.line.Item.Off)
				}
			}
		})
	}
	look("first-3-named")
	next()
	look("first-4-menu")
	if menus.Walled() {
		t.Error("done: the first start's page still shown")
	}
}
