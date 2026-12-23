//go:build windows

package win

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"
	"unsafe"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/look"
	shape "github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
)

// The window's pages drawn into pictures, to be looked at: the folder in
// SAY_SHOTS. No Say is run: people of the test's own, no network, no camera.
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
	Open(m, Options{})
	wait := func(f func()) {
		done := make(chan struct{})
		do(func() { f(); close(done) })
		<-done
	}
	var kept model.Place // the window's place, as Say's keeps it
	wait(func() {
		at := model.Place{X: 60, Y: 70, W: 800, H: 560}
		wnd.o.Place = func() (model.Place, bool) { return at, true }
		wnd.o.SetPlace = func(p model.Place) { kept = p }
		takePlace()
		wnd.shown = true
		tellPlace()
		if kept != at {
			t.Errorf("the window's place: %+v", kept)
		}
		for _, max := range []bool{true, false} { // the other look's filled the screen, and no more
			wnd.shown = false
			at.Max = max
			takePlace()
			wnd.shown = true
			tellPlace()
			if kept != at {
				t.Errorf("the window's place: %+v, want %+v", kept, at)
			}
		}
		wnd.o.Place = nil
		call(pMoveWindow, wnd.main, 100, 80, 900, 640, 1)
	})
	was := look.FaceNow()
	defer look.TryFace(was)
	for _, look := range []struct {
		name string
		dark bool
	}{{"light", false}, {"dark", true}} {
		wait(func() {
			applyTheme(fluent(look.dark))
			wnd.shown = true
			call(pShowWindow, wnd.main, swShow)
			call(pShowWindow, wnd.main, swShow)
			redraw()
		}) // twice: the first is the program's own start
		for i, page := range [][]string{{"contacts"}, {"contacts", "BOB"}, {"contacts", "+"}, {"dial"}, {"settings"}, {"settings", "interface"}, {"settings", "device"}, {"settings", "contacts"}, {"settings", "contacts", "mine"}} {
			wait(func() {
				if len(page) == 2 && page[1] == "BOB" {
					wnd.m.Open(page[:1], false)
					for _, it := range wnd.m.Columns()[1].Items {
						if it.Text == "Bob Smith" {
							page = []string{page[0], it.Key}
						}
					}
				}
				if len(page) == 3 { // a card chosen as ours: a list of them, no +
					for i, r := range wnd.rows {
						if r.it.Text == "Bob Smith" {
							clicked(i)
							break
						}
					}
					page = page[:2]
				}
				if !wnd.m.Open(page, false) {
					wnd.m.Open(page, false) // a form to fill is left at the second try
				}
				redraw()
			})
			time.Sleep(300 * time.Millisecond)
			name := look.name + "-" + strconv.Itoa(i)
			wait(func() { shoot(t, filepath.Join(dir, name+".png")) })
			wait(func() {
				for _, r := range wnd.rows {
					if r.kind == model.RowChoice {
						t.Logf("%s: %s: %s", name, text(r.ctl), text(r.edit))
						if text(r.edit) == "" {
							t.Errorf("%s: the choice of %s shows nothing", name, text(r.ctl))
						}
					}
					if i == 8 && r.it.Act == menus.ActAdd {
						t.Error("+ beside our card chosen")
					}
				}
			})
			if i != 1 {
				continue
			}
			for e, f := range effects {
				wait(func() { tryFace(f); redraw(); shoot(t, filepath.Join(dir, name+"-effect-"+strconv.Itoa(e)+".png")) })
			}
			wait(func() { tryFace(was); redraw() })
		}
		// Face shape's page: all that there is to set, our picture over it in
		// one place whatever its shape.
		wait(func() { wnd.m.Open([]string{"settings", "look"}, false); redraw() })
		first := rect{}
		for e, f := range append([]shape.Face{{Chosen: true, Form: shape.FormSquare, Round: 20}, {Chosen: true, Form: shape.FormWide, Round: 20}, {Chosen: true, Form: shape.FormTall, Round: 20}}, effects...) {
			wait(func() {
				shape.SetFace(f)
				wnd.m.Open([]string{"settings"}, false) // asked for again
				wnd.m.Open([]string{"settings", "look"}, false)
			})
			wait(func() {
				redraw()
				if at := placed[wnd.rows[0].ctl]; e == 0 {
					first = at
				} else if at != first {
					t.Errorf("of %s the first row is at %v, not at %v", f.Form, at, first)
				}
				name := look.name + "-look-" + strconv.Itoa(e)
				var rows []string
				for _, r := range wnd.rows {
					rows = append(rows, text(r.ctl))
				}
				t.Logf("%s: %q", name, rows)
				shoot(t, filepath.Join(dir, name+".png"))
			})
		}
		wait(func() { shape.SetFace(was); redraw() })
		wait(func() { looks(t, filepath.Join(dir, look.name+"-round.png")) })
		// A call coming in, and one talked: no one at the other end.
		wait(func() {
			talk.ring = &ringing{who: "Bob Smith", host: "201::B", head: "Incoming call", accept: "Accept", ghost: "Ghost", no: "Decline"}
			callScreen()
		})
		wait(func() { shoot(t, filepath.Join(dir, look.name+"-ring.png"), talk.panel) })
		wait(func() {
			talk.ring, talk.on, talk.figures = nil, true, [2]bool{true, true}
			grey := make([]byte, 64*36*4)
			for i := range grey {
				grey[i] = byte(i / 40)
			}
			frames.w[1], frames.h[1], frames.px[1] = 64, 36, grey
			callScreen()
			chatSaid([]model.Line{{Text: "Hi! Do you see me?"}, {Text: "Yes, and I hear you well. Say it once more, it is a line long enough to be broken in two, to see how it stands.", Local: true}, {Text: "Good"}})
		})
		wait(func() { shoot(t, filepath.Join(dir, look.name+"-talk.png"), talk.panel) })
		for e, f := range effects {
			wait(func() {
				tryFace(f)
				placeCall()
				for i, v := range talk.views {
					drawView(v, i)
				}
				shoot(t, filepath.Join(dir, look.name+"-talk-effect-"+strconv.Itoa(e)+".png"), talk.panel)
			})
		}
		wait(func() { tryFace(was); placeCall() })
		wait(func() {
			talk.on = false
			frames.px = [2][]byte{}
			model.JoinAs(true, 3, 0)
			joining.seen = false
			startJoining()
			askJoining()
		})
		wait(func() { shoot(t, filepath.Join(dir, look.name+"-join.png"), joining.pane) })
		wait(func() { model.JoinOver(); askJoining() })
	}
}

// The first start drawn into pictures (the folder in SAY_FIRST): the hello,
// our card's page alone, no tabs, no parts; Done pressed, the menu with them.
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
	own := []model.Own{{Key: "open", Text: "Open Say"}, {Key: "quit", Text: "Quit"}} // the program's own, as Say has them (cmd/sayapp/tray.go)
	m := model.NewMenu(own)
	defer m.Stop()
	m.Changed, m.ChooseFile = Changed, ChooseFile
	icon, _ := os.ReadFile("../../gui/icon/icon-256.png") // not beside the test: none drawn
	Open(m, Options{Logo: icon})
	wait := func(f func()) {
		done := make(chan struct{})
		do(func() { f(); close(done) })
		<-done
	}
	asShown := -1 // the rows drawn as the window comes on the screen
	wait(func() {
		applyTheme(fluent(false))
		handlers[wnd.main] = func(m uint32, wp, lp uintptr) (uintptr, bool) {
			if m == wmShowWindow && wp != 0 && asShown < 0 {
				if asShown = len(wnd.rows); seen(wnd.nav) {
					t.Error("shown: the parts beside the page not drawn yet")
				}
			}
			return mainProc(m, wp, lp)
		}
	})
	Window(true)
	wait(func() {
		if asShown != 3 {
			t.Errorf("shown with %d rows drawn", asShown)
		}
		call(pMoveWindow, wnd.main, 100, 80, 900, 640, 1)
		call(pShowWindow, wnd.main, swShow)
		redraw()
	})
	press := func(key string) {
		t.Helper()
		wait(func() {
			for i, r := range wnd.rows {
				if r.it.Key == key {
					clicked(i)
					return
				}
			}
			t.Errorf("no row %s", key)
		})
		time.Sleep(300 * time.Millisecond)
		wait(redraw)
	}
	alone := func(name string) {
		t.Helper()
		wait(func() {
			if seen(wnd.nav) || seen(wnd.tabs) || seen(nav.plus) || !seen(wnd.pane) {
				t.Errorf("%s: parts %v, tabs %v, + %v, the page %v", name, seen(wnd.nav), seen(wnd.tabs), seen(nav.plus), seen(wnd.pane))
			}
			for _, r := range wnd.rows {
				if r.it.Key == "open" || r.it.Key == "quit" {
					t.Errorf("%s: the program's own %s on it", name, r.it.Text)
				}
			}
			shoot(t, filepath.Join(dir, name+".png"), wnd.bar, wnd.pane)
		})
	}
	alone("first-0")
	wait(func() {
		if sliding.w != 0 {
			t.Error("the first page slides in: there was none before it")
		}
		if !wnd.hello || len(wnd.rows) != 3 || !pressNext() { // as Enter
			t.Errorf("the welcome: %v, %d rows", wnd.hello, len(wnd.rows))
		}
	})
	time.Sleep(300 * time.Millisecond)
	wait(func() {
		redraw()
		if wnd.hello || pressNext() {
			t.Errorf("our card's page: hello %v, or done with no name", wnd.hello)
		}
	})
	alone("first-1")
	// A page opened from it slides in over it, and out again (back): the
	// page as it was held over the window while the new one is drawn.
	slides := func(name string, way int, begin func()) {
		t.Helper()
		wait(begin)
		held := false
		for n := 0; n < 100 && !held; n++ {
			wait(func() {
				redraw()
				if held = sliding.w != 0; !held {
					return
				}
				if sliding.way != way || sliding.from.dc == 0 || sliding.to.dc == 0 {
					t.Errorf("%s: slides the way %d", name, sliding.way)
					return
				}
				w, h := clientSize(wnd.main)
				for end, s := range map[string]shot{"from": sliding.from, "to": sliding.to} { // no black where a scroll bar stands
					if c := call(gdi32.NewProc("GetPixel"), s.dc, uintptr(w-3), uintptr(h/2)); c&0xffffff == 0 {
						t.Errorf("%s: %s black at its edge", name, end)
					}
				}
				for end, s := range map[string]shot{"from": sliding.from, "to": sliding.to} {
					picture(t, filepath.Join(dir, name+"-"+end+".png"), w, h, func(dc uintptr) {
						call(pBitBlt, dc, 0, 0, uintptr(w), uintptr(h), s.dc, 0, 0, srcCopy)
					})
				}
			})
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(500 * time.Millisecond)
		wait(func() {
			if !held || sliding.w != 0 {
				t.Errorf("%s: slid %v, still there %v", name, held, sliding.w != 0)
			}
		})
	}
	slides("slide-in", 1, func() {
		for _, r := range wnd.rows {
			if r.it.Key == "priv:calls" {
				wnd.m.Open(append(slices.Clone(r.line.Keys), r.it.Key), true)
				return
			}
		}
		t.Error("no row priv:calls")
	})
	slides("slide-out", -1, func() { nav.way.Back() })
	wait(func() { nav.way.Back() }) // the section it was opened from, to its page
	time.Sleep(500 * time.Millisecond)
	wait(func() {
		foots := 0
		for _, r := range wnd.rows {
			if r.foot != 0 {
				foots++
			}
		}
		if foots == 0 {
			t.Error("no note under a section")
		}
		wnd.top = 1 << 20 // its end
		placeRows()
	})
	alone("first-2-end")
	// Typed, not entered: Done waits for both names.
	for _, n := range []struct {
		key, text string
		off       bool
	}{{"given", "Anna", true}, {"family", "Bell", false}, {"family", "", true}, {"family", "Bell", false}} {
		wait(func() {
			for _, r := range wnd.rows {
				if r.it.Key == n.key {
					call(pSetFocus, r.edit)
					setText(r.edit, n.text)
				}
			}
		})
		time.Sleep(300 * time.Millisecond)
		wait(func() {
			for _, r := range wnd.rows {
				if r.kind == model.RowNext && r.it.Off != n.off {
					t.Errorf("Done, %s %q: off %v", n.key, n.text, r.it.Off)
				}
			}
		})
	}
	press("w:done")
	wait(func() {
		if menus.Walled() || !seen(wnd.nav) || !seen(nav.bar) || len(nav.tabs) < 2 {
			t.Errorf("done: walled %v, parts %v, tabs %v %d", menus.Walled(), seen(wnd.nav), seen(nav.bar), len(nav.tabs))
		}
		shoot(t, filepath.Join(dir, "first-3-menu.png"))
	})
}

// effects are the looks of a person's picture to be looked at.
var effects = []look.Face{
	{Chosen: true, Form: look.FormSquare, Round: 100, Neon: 80, Hue: 300},
	{Chosen: true, Form: look.FormStar, Round: 30, Points: 5, Deep: 50, Split: 60, Neon: 60, Hue: 190, Motion: 40},
	{Chosen: true, Form: look.FormSquare, Round: 40, Split: 100, Fade: 40, Curve: look.CurvePixels, Grain: 40, Scatter: 50},
	{Chosen: true, Form: look.FormSquare, Round: 100, Fade: 40, Curve: look.CurveTorn, Grain: 40, Scatter: 50, Neon: 50, Hue: 20},
}

func tryFace(f look.Face) { look.TryFace(f) }

// shoot draws the window's inside into file.
func shoot(t *testing.T, file string, parts ...hwnd) {
	if len(parts) == 0 {
		parts = []hwnd{wnd.bar, wnd.nav, wnd.pane}
	}
	w, h := clientSize(wnd.main)
	picture(t, file, w, h, func(dc uintptr) {
		for _, part := range parts {
			call(gdi32.NewProc("SetViewportOrgEx"), dc, uintptr(placed[part].Left), uintptr(placed[part].Top), 0)
			send(part, 0x0317, dc, 0x1c) // WM_PRINT: the client part, what is behind it, the children
		}
	})
}

// looks draws a round button in each of its looks, then not to be pressed.
func looks(t *testing.T, file string) {
	side := px(roundSize, wnd.dpi)
	picture(t, file, 6*side, side, func(dc uintptr) {
		for i, look := range []roundLook{roundPlain, roundOff, roundLit, roundEnd, roundAccept, roundPlain} {
			d := drawItem{DC: dc, Ctl: wnd.pane, Rc: rect{int32(i * side), 0, int32((i + 1) * side), int32(side)}}
			if i == 5 {
				d.State = odsDisabled
			}
			roundButton(&d, signVideo, look)
		}
	})
}

// picture is file of w x h drawn by draw.
func picture(t *testing.T, file string, w, h int, draw func(dc uintptr)) {
	bi := bitmapInfoHeader{Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	bmp := call(pCreateDIBSection, 0, ptr(&bi), 0, ptr(&bits), 0, 0)
	dc := call(pCreateCompatibleDC, 0)
	old := call(pSelectObject, dc, bmp)
	draw(dc)
	call(pGdiFlush)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	src := unsafe.Slice((*byte)(bits), w*h*4)
	for i := 0; i < len(src); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = src[i+2], src[i+1], src[i], 255
	}
	call(pSelectObject, dc, old)
	call(pDeleteDC, dc)
	call(pDeleteObject, bmp)
	f, err := os.Create(file)
	if err != nil {
		t.Error(err)
		return
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Error(err)
	}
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
