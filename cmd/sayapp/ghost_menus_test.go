//go:build darwin || windows

package main

import (
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/svanichkin/say/gui"
	"github.com/svanichkin/say/keys"
	"github.com/svanichkin/say/ui"
)

// The ghost voices' menus: moving onto a voice plays it, entering one
// chooses it and loops the sample through it, a value is heard as the
// cursor comes onto it and kept when chosen, Ресет brings back the values
// as they were on entering. GHOST_SHOTS=<folder> (GHOST_GUI=1: the
// window's) also draws each step, as make shots does.
func TestGhostMenus(t *testing.T) {
	lang.SetLanguages("ru")
	var mu sync.Mutex
	plays, stops := 0, 0
	var gen func([]int16)
	defer menus.DemoGhostSound(nil)
	menus.DemoGhostSound(func(g func([]int16), rate int) func() {
		mu.Lock()
		plays++
		gen = g
		mu.Unlock()
		return func() { mu.Lock(); stops++; mu.Unlock() }
	})
	count := func() (int, int) { ui.HomeHoversDone(); mu.Lock(); defer mu.Unlock(); return plays, stops }

	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: welcomedConf(t), Contacts: t.TempDir(), Port: 7777}); err != nil {
		t.Fatal(err)
	}
	if err := menus.StartMenu(); err != nil {
		t.Fatal(err)
	}
	shotsDir := os.Getenv("GHOST_SHOTS")
	cols, rows := 100, 24
	if shotsDir != "" {
		look.Steady()
		if os.Getenv("GHOST_GUI") != "" {
			ui.SetPixelMode()
			cols, rows = gui.Cols, 24
		} else {
			ui.SetColorMode("truecolor")
		}
	}
	in := gui.Input{
		Frame: ui.PixelFrame, FrameRGB: ui.FrameRGB, FrameRGBRow: ui.FrameRGBRow, FrameY: ui.FrameY,
		Self: look.Self, Peer: look.Peer, Chat: look.Chat, Brick: look.Brick, Mono: ui.AccentMono,
		Seeds: look.Seeds, Latency: api.PeerLatency,
	}
	shot := func(name string) {
		t.Helper()
		if shotsDir == "" {
			return
		}
		img, err := gui.Shot(ui.Shot(cols, rows), cols, rows, 16, 32, in, os.Getenv("GHOST_GUI") != "")
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(shotsDir, "ghost-"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}

	ui.StartHome(func() {})
	ui.ShowHome(true)
	defer func() { ui.ShowHome(false); ui.StopHome() }()
	ui.HomeGo("settings", "voices")
	if p, _ := count(); p != 1 {
		t.Fatalf("the voice under the cursor not heard: %d plays", p)
	}
	shot("voices")
	pressKeys(t, keys.Down) // Робот
	if p, _ := count(); p != 2 {
		t.Fatalf("moving onto Робот: %d plays, want 2", p)
	}
	pressKeys(t, '\r') // into Робот: chosen, the sample looped
	if api.GhostChosen() != "robot" {
		t.Fatalf("entering Робот chose %q", api.GhostChosen())
	}
	if p, _ := count(); p != 3 {
		t.Fatalf("entering Робот: %d plays, want 3", p)
	}
	shot("robot")
	// the loop makes sound, and goes round
	buf := make([]int16, 44100*15)
	mu.Lock()
	gen(buf)
	mu.Unlock()
	if r := rms(buf[44100*9:]); r < 100 {
		t.Fatalf("the looped sample is silent after its first round: rms %.0f", r)
	}
	pressKeys(t, '\r') // Тон: its values
	shot("pitch")
	pressKeys(t, keys.Up, keys.Up, '\r') // two lower, kept
	v, _ := api.GhostVoiceOf("robot")
	if v.Values["pitch"] != 65 {
		t.Fatalf("robot's pitch %v after choosing, want 65", v.Values["pitch"])
	}
	pressKeys(t, keys.Esc) // back to the knobs
	shot("robot-changed")
	// Ресет: back to the values on entering
	for i := 0; i < api.GhostKnobs()+1; i++ {
		pressKeys(t, keys.Down)
	}
	pressKeys(t, '\r')
	v, _ = api.GhostVoiceOf("robot")
	if v.Values["pitch"] != 100 {
		t.Fatalf("robot's pitch %v after Ресет, want 100", v.Values["pitch"])
	}
	pressKeys(t, keys.Esc) // back to the voices
	if _, s := count(); s == 0 {
		t.Fatal("leaving the voice did not stop its loop")
	}
	if text := ui.ShotTerminal(cols, rows); !strings.Contains(text, "Робот") {
		t.Fatalf("the voices' list not drawn after going back")
	}
	if shotsDir != "" { // the incoming screen of a call in ghost mode, the call's column of two
		ui.ShowHome(false)
		ui.Ringing("ghost", "201:8c3a:15f2:e9b0:4d71:a6c8:3f05:92de", true, true)
		shot("incoming-ghost")
		ui.RingingOver()
		ui.ShowHome(true)
		if err := menus.MenuPaste("[201::8]:7777"); err != nil { // the ways to call an address
			t.Fatal(err)
		}
		shot("call-mode")
		ui.HomeGo("settings", "voices")
	}
	// + makes «Голос 2» and opens it, its name first, typed in at once
	pressKeys(t, keys.Down, '\r')
	if api.GhostChosen() != "u2" {
		t.Fatalf("+ chose %q, want u2", api.GhostChosen())
	}
	for _, r := range "Тьма" {
		ui.KeyInput(r)
	}
	shot("new-voice")
	pressKeys(t, keys.Down) // leaving the field sets it
	if v, _ := api.GhostVoiceOf("u2"); v.Name != "Тьма" {
		t.Fatalf("the new voice named %q, want Тьма", v.Name)
	}
}

func rms(s []int16) float64 {
	var e float64
	for _, v := range s {
		e += float64(v) * float64(v)
	}
	return math.Sqrt(e / float64(max(len(s), 1)))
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
