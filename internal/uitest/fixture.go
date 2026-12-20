// Package uitest supplies the same offline call and address book to UI tests.
// Use it in a separate test process. Say's menu and demo call are process-wide.
package uitest

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/say/ui"
	"github.com/svanichkin/saycore/api"
)

const (
	Self  = "200:4f1e:9a20:3c7d:b815:62e0:d4a9:7c31"
	Peer  = "201:8c3a:15f2:e9b0:4d71:a6c8:3f05:92de"
	Phone = "201:8c3a:15f2:e9b0:4d71:a6c8:3f05:1a07"
	RTT   = 38 * time.Millisecond
)

// A colour ramp with a grid makes cropping and swapped sources visible.
func Frame(peer bool) *image.RGBA {
	im := image.NewRGBA(image.Rect(0, 0, 352, 288))
	for y := 0; y < 288; y++ {
		for x := 0; x < 352; x++ {
			r, b := byte(x*255/351), byte(y*255/287)
			if peer {
				r, b = 255-b, r
			}
			im.SetRGBA(x, y, color.RGBA{r, byte(80 + 100*((x/32+y/32)%2)), b, 255})
		}
	}
	return im
}

func Cards() map[string]string {
	return map[string]string{
		"sam.vcf":    "BEGIN:VCARD\nVERSION:3.0\nUID:SAM\nN:Carter;Sam;;;\nFN:Sam Carter\nitem1.URL:say:[" + Self + "]\nitem1.X-ABLabel:laptop\nEND:VCARD\n",
		"jordan.vcf": "BEGIN:VCARD\nVERSION:3.0\nUID:JORDAN\nN:Lee;Jordan;;;\nFN:Jordan Lee\nitem1.URL:say:[" + Peer + "]\nitem1.X-ABLabel:laptop\nitem2.URL:say:[" + Phone + "]\nitem2.X-ABLabel:phone\nEND:VCARD\n",
	}
}

func Setup(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for name, data := range Cards() {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	lang.SetLanguages("en")
	look.Steady()
	conf := t.TempDir()
	// The first start's steps done: the walk goes through Say's menu.
	if err := os.WriteFile(filepath.Join(conf, "say-contacts.json"), []byte(`{"welcomed":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: filepath.Join(conf, "say.json"), Contacts: dir, Port: 7777}); err != nil {
		t.Fatal(err)
	}
	menus.SetAppearance(model.FaceItems)
	if err := menus.StartMenu(); err != nil {
		t.Fatal(err)
	}
	if err := api.Demo(Self, func(host string) bool { return host == Peer }); err != nil {
		t.Fatal(err)
	}
}

// Walk uses the normal menu paths and the same frame conversion as TestShots.
// The caller controls the clock and collects each screen before the next action.
func Walk(t *testing.T, cols, rows int, capture func(string, *cells.Grid)) {
	t.Helper()
	self, peer := Frame(false), Frame(true)
	ui.SetHomeCamera(nil)
	ui.StartHome(func() {})
	ui.ShowHome(true)
	shot := func(name string) { capture(name, ui.Shot(cols, rows)) }
	menu := func(name string, path ...string) {
		ui.HomeGo(path...)
		if got := ui.HomeAt(); !slices.Equal(got, path) {
			t.Fatalf("%s: got %q, want %q", name, got, path)
		}
		ui.Shot(cols, rows)
		time.Sleep(250 * time.Millisecond)         // let the menu slide settle on the fake clock
		if strings.HasPrefix(name, "appearance") { // its groups show the camera too
			if !ui.ShotCamera(self) {
				t.Fatal("no appearance preview")
			}
		}
		shot(name)
	}
	menu("contacts", "contacts")
	menu("contact", "contacts", "p:JORDAN")
	menu("device", "contacts", "p:JORDAN", "dev:0")
	look.SetFace(look.Face{Form: look.FormWide, Round: 45, Fade: 35})
	menu("appearance", "settings", "look")
	menu("appearance-shape", "settings", "look", "shape")
	ui.ShowHome(false)
	ui.StopHome()
	ui.SetStatusMessage(fmt.Sprintf("%s\nJordan Lee · laptop\n%s", lang.T(lang.Dialing), lang.T(lang.RingingThere)))
	ui.ShotDialing(true)
	shot("dialing")
	ui.ShotDialing(false)
	ui.SetStatusMessage("")
	api.DemoPeer(Peer)
	api.DemoCall(true)
	defer api.DemoCall(false)
	ui.KeyInput(0x7f) // an empty draft, cursor blink starting on the fake clock
	ui.Shot(cols, rows)
	ui.ShotVideo(self, peer, cols, rows)
	api.DemoRates(1.6, 11.8, 1.6, 13.2, RTT)
	shot("call")
	api.ChatNote("Hi Sam! 界!")
	ui.ShotVideo(self, peer, cols, rows)
	shot("chat")
}
