//go:build darwin || windows

package main

import (
	"bytes"
	"encoding/base64"
	"flag"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/gui"
	"github.com/svanichkin/say/keys"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/ui"
	"github.com/svanichkin/saycore/codec"
	"golang.org/x/image/draw"
)

// The documentation's screenshots (docs/images): Say's screens as it draws
// them, in English, with made-up contacts and two pictures (-self, -peer;
// kept out of the repository) as the cameras, cut to the panes, never
// stretched. The window's by the
// software renderer, as on Plan 9 (the window's Unifont, its frames, its
// HUD); the terminal's its cells. Ghost mode's Appearance shows -face (an
// open face: its eyes are found and covered; -self when not given). make
// shots runs both:
//
//	make shots SELF=me.jpg PEER=them.jpg FACE=face.jpg
var (
	shotsDir  = flag.String("shots", "", "write the documentation's screenshots into this folder")
	shotsGUI  = flag.Bool("gui", false, "with -shots: the window's, not the terminal's")
	shotsSelf = flag.String("self", "", "with -shots: the picture of our camera")
	shotsPeer = flag.String("peer", "", "with -shots: the picture of the peer's camera")
	shotsFace = flag.String("face", "", "with -shots: the camera's picture in ghost mode's Appearance (an open face; -self when empty)")
	shotsOnly = flag.String("only", "", "with -shots: write only the screenshots whose names begin so (ghost: ghost mode's; -self and -peer then -face when empty)")
)

const (
	shotSelf  = "200:4f1e:9a20:3c7d:b815:62e0:d4a9:7c31"
	shotPeer  = "201:8c3a:15f2:e9b0:4d71:a6c8:3f05:92de"
	shotPhone = "201:8c3a:15f2:e9b0:4d71:a6c8:3f05:1a07"
	shotMaria = "202:6d19:aa04:7e3b:0c58:f1d2:39b6:e480"
	shotKenji = "203:11f7:c0de:5a2e:98b4:7d03:e6a1:2c9f"
)

func TestShots(t *testing.T) {
	if *shotsDir == "" {
		t.Skip("pass -shots <folder> to draw the documentation's screenshots")
	}
	if *shotsOnly != "" && *shotsFace != "" {
		if *shotsSelf == "" {
			*shotsSelf = *shotsFace
		}
		if *shotsPeer == "" {
			*shotsPeer = *shotsFace
		}
	}
	if *shotsSelf == "" || *shotsPeer == "" {
		t.Fatal("-self and -peer: the pictures of the two cameras")
	}
	lang.SetLanguages("en")
	// The screens with video at the window's size (a terminal's of 100
	// columns), the menus and the statuses lower: less black round them.
	kind, cols, rows, low := "term", 100, 32, 18
	if *shotsGUI {
		ui.SetPixelMode()
		// The video as Say shows it by default: the hologram (its exposure,
		// its grid of dots), sharpened.
		if err := gui.SetVideoEffect("hologram"); err != nil {
			t.Fatal(err)
		}
		gui.SetVideoSharp(100)
		kind, cols, rows, low = "gui", gui.Cols, gui.Rows, 24
	} else {
		ui.SetColorMode("truecolor") // a terminal of today's: the frames in lines
	}
	look.Steady()
	if err := os.MkdirAll(*shotsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	self, peer := shotImage(t, *shotsSelf), shotImage(t, *shotsPeer)

	dir := t.TempDir()
	photo := "" // the next card's picture (PHOTO), as JPEG
	card := func(file, uid, family, given string, devices ...string) {
		c := "BEGIN:VCARD\nVERSION:3.0\nUID:" + uid + "\nN:" + family + ";" + given + ";;;\nFN:" + given + " " + family + "\n"
		if photo != "" {
			c += "PHOTO;ENCODING=b;TYPE=JPEG:" + photo + "\n"
			photo = ""
		}
		for i := 0; i+1 < len(devices); i += 2 {
			n := string(rune('1' + i/2))
			c += "item" + n + ".URL:say:[" + devices[i] + "]\nitem" + n + ".X-ABLabel:" + devices[i+1] + "\n"
		}
		writeCard(t, filepath.Join(dir, file), c+"END:VCARD\n")
	}
	card("me.vcf", "ME", "Carter", "Sam", shotSelf, "laptop")
	card("jordan.vcf", "JORDAN", "Lee", "Jordan", shotPeer, "laptop", shotPhone, "phone")
	photo = shotPhoto(t, peer) // Maria's card has a picture: the peer's camera's
	card("maria.vcf", "MARIA", "Santos", "Maria", shotMaria, "desktop")
	card("kenji.vcf", "KENJI", "Watanabe", "Kenji", shotKenji, "laptop")
	tr := &trayApp{}
	conf := t.TempDir() // the first start's steps done
	if err := os.WriteFile(filepath.Join(conf, "say-contacts.json"), []byte(`{"welcomed":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: filepath.Join(conf, "say.json"), Contacts: dir, Port: 7777}); err != nil {
		t.Fatal(err)
	}
	menus.SetLook(tr.look, tr.setLook) // Say's icon in the settings
	if err := menus.StartMenu(); err != nil {
		t.Fatal(err)
	}
	if err := api.Demo(shotSelf); err != nil { // nothing is called
		t.Fatal(err)
	}

	in := gui.Input{
		Frame: ui.PixelFrame, Photo: ui.PixelPhoto, FrameRGB: ui.FrameRGB, FrameRGBRow: ui.FrameRGBRow, FrameY: ui.FrameY,
		Self: look.Self, Peer: look.Peer, Chat: look.Chat, Brick: look.Brick, Mono: ui.AccentMono,
		Seeds: look.Seeds, Latency: api.PeerLatency,
	}
	shotAt := func(name string, cols, rows int) {
		t.Helper()
		if !strings.HasPrefix(name, *shotsOnly) {
			ui.Shot(cols, rows) // drawn all the same (what follows may need it), not written
			return
		}
		img, err := gui.Shot(ui.Shot(cols, rows), cols, rows, 16, 32, in, *shotsGUI)
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(*shotsDir, kind+"-"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
	shot := func(name string, rows int) {
		t.Helper()
		shotAt(name, cols, rows)
	}

	ui.StartHome(func() {})
	ui.ShowHome(true)
	ui.ShotJoining(true, 16, 0)
	shot("joining", low)
	if *shotsGUI {
		shotAt("joining-phone", 42, 46)
	}
	ui.ShotJoining(false, 0, 0)
	shot("home", low)
	if *shotsGUI {
		shotAt("home-phone", 42, 46)
	}
	pressKeys(t, '\r')
	shot("contacts", low)
	pressKeys(t, keys.Down, '\r')
	shot("contact", low)
	if *shotsGUI {
		shotAt("contact-phone", 42, 46)
	}
	pressKeys(t, keys.Up, keys.Up, keys.Up, keys.Up, keys.Up, keys.Up) // up to the picture
	shot("contact-photo", low)
	pressKeys(t, keys.Esc, keys.Esc, keys.Down) // the address field: typed in at once
	for _, r := range "201:8c3a:15f2" {
		ui.KeyInput(r)
	}
	shot("dial", low)
	pressKeys(t, keys.Down, keys.Down, '\r') // the settings, at Contacts
	shot("settings", low)

	// Our camera over a column (none started): a still of its size there.
	ui.SetHomeCamera(nil)
	camera := func(cols, rows int) {
		ui.Shot(cols, rows) // laid out: the picture's size
		face := *shotsFace
		if face == "" {
			face = *shotsSelf
		}
		if c, r, ok := ui.HomeCameraSlot(); ok {
			ui.SetHomeCameraFrame(shotCovered(t, shotImage(t, face), c, r))
		}
	}
	// The shape people are shown in: its slider, then each place in it.
	shape := func(name string, f look.Face) {
		look.SetFace(f)
		ui.HomeGo("settings", "look")
		pressKeys(t, keys.Down) // its first slider
		camera(cols, rows)
		shot("face-"+name, rows)
		if *shotsGUI {
			camera(42, 46)
			shotAt("face-"+name+"-phone", 42, 46)
		}
		ui.HomeGo("contacts", "p:JORDAN")
		pressKeys(t, keys.Up, keys.Up, keys.Up, keys.Up, keys.Up, keys.Up)
		shot("face-"+name+"-card", rows)
	}
	ui.HomeGo("contacts", "p:JORDAN", "dev:0")
	shot("device", low)
	menus.SetAppearance(model.FaceItems)
	shape("wide", look.Face{Form: look.FormWide, Round: 45})
	shape("circle", look.Face{Round: 100})
	shape("neon", look.Face{Form: look.FormHexagon, Round: 20, Fade: 35, Curve: look.CurveDots, Grain: 12, Split: 60, SplitHue: 120, Neon: 80, Hue: 190})
	look.KeepFace("") // none chosen again
	menus.SetAppearance(nil)

	// Ghost mode: a voice and its settings (heard nowhere), and Appearance
	// with the camera's picture covered (no camera started).
	menus.DemoGhostSound(func(func([]int16), int) func() { return func() {} })
	defer menus.DemoGhostSound(nil)
	ui.HomeGo("settings", "voices", "v:ghost")
	shot("ghost-voice", rows)
	ui.HomeGo("settings", "look")
	camera(cols, rows)
	shot("ghost-look", rows)
	ui.HomeGo()
	ui.ShowHome(false)

	ui.SetStatusMessage(lang.T(lang.Dialing) + "\nJordan Lee · laptop\n" + lang.T(lang.RingingThere))
	ui.ShotDialing(true) // its x: the call cancelled
	shot("dialing", low)
	ui.ShotDialing(false)
	ui.StopHome()
	ui.Ringing("Jordan Lee · laptop", shotPeer, false, false)
	shot("incoming", low)
	ui.RingingOver()

	api.DemoPeer(shotPeer)
	api.DemoCall(true)
	ui.Shot(cols, rows) // the panes laid out: their sizes
	ui.ShotVideo(self, peer, cols, rows)
	api.DemoRates(1.6, 11.8, 1.6, 13.2, 38*time.Millisecond)
	api.ChatNote("Hi Sam! Can you hear me?")
	api.ChatSend("Loud and clear. No servers in between, right?")
	api.ChatNote("Just the two of us over Yggdrasil.")
	ui.ShotVideo(self, peer, cols, rows)
	shot("call", rows)
	pressKeys(t, keys.Left)
	ui.ShotVideo(self, peer, cols, rows)
	shot("call-menu", rows)
	pressKeys(t, keys.Esc)
	if *shotsGUI {
		// A phone's (an iPhone's 1179 x 2556 pixels in cells of 28 x 56):
		// the views one under the other, the chat under them, scrolled to.
		ui.SetStacked(true)
		pc, pr := 42, 46
		pr = ui.CallRows(pc, pr)
		ui.Shot(pc, pr)
		ui.ShotVideo(self, peer, pc, pr)
		shotAt("call-phone", pc, pr)
		ui.SetStacked(false)
		ui.Shot(cols, rows)
		ui.ShotVideo(self, peer, cols, rows)
	}
	for name, f := range map[string]look.Face{"wide": {Form: look.FormWide, Round: 50}, "circle": {Round: 100}} {
		look.SetFace(f)
		ui.Shot(cols, rows)
		ui.ShotVideo(self, peer, cols, rows)
		shot("call-"+name, rows)
		pressKeys(t, keys.Left)
		ui.ShotVideo(self, peer, cols, rows)
		shot("call-"+name+"-menu", rows)
		pressKeys(t, keys.Esc)
	}
	look.KeepFace("")
	ui.Shot(cols, rows)
	ui.ShotVideo(self, peer, cols, rows)
	// A narrow and tall window: the views one under the other, the chat
	// under them.
	ui.Shot(50, 72)
	ui.ShotVideo(self, peer, 50, 72)
	shotAt("call-narrow", 50, 72)
	ui.Shot(cols, rows)
	ui.ShotVideo(self, peer, cols, rows)
	// A voice call: no video either way, each pane the snow with its
	// person's picture (none in the address book here: a figure's outline).
	ui.ClearLocalFrame()
	ui.ClearRemoteFrame()
	shot("call-voice", rows)
	api.DemoCall(false)
}

// shotCovered is img as our camera's frame (352x288, its middle) covered as
// ghost mode covers it, shown at cols x rows cells as our own view.
func shotCovered(t *testing.T, img image.Image, cols, rows int) *codec.TextFrame {
	t.Helper()
	const w, h = 352, 288
	b := img.Bounds()
	cw, ch := b.Dx(), b.Dx()*h/w
	if ch > b.Dy() {
		ch, cw = b.Dy(), b.Dy()*w/h
	}
	crop := image.Rect(b.Min.X+(b.Dx()-cw)/2, b.Min.Y+(b.Dy()-ch)/2, 0, 0)
	crop.Max = crop.Min.Add(image.Pt(cw, ch))
	rgb := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(rgb, rgb.Bounds(), img, crop, draw.Src, nil)
	ycc := make([]byte, 3*w*h)
	for i := range w * h {
		ycc[3*i], ycc[3*i+1], ycc[3*i+2] = color.RGBToYCbCr(rgb.Pix[4*i], rgb.Pix[4*i+1], rgb.Pix[4*i+2])
	}
	f, err := api.GhostStill(codec.Frame{Data: ycc, Width: w, Height: h}, cols, rows)
	if err != nil {
		t.Fatalf("the ghost mode's picture: %v (-face an open one)", err)
	}
	return f
}

func shotImage(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func pressKeys(t *testing.T, rs ...rune) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		for _, r := range rs {
			ui.KeyInput(r)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("hung after %q", rs)
	}
}

func writeCard(t *testing.T, path, card string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(card), 0o644); err != nil {
		t.Fatal(err)
	}
}

// shotPhoto is a picture as a card's PHOTO: JPEG, base64.
func shotPhoto(t *testing.T, img image.Image) string {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}
