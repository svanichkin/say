//go:build darwin || windows

package home

import (
	"github.com/svanichkin/say/contacts"
	"github.com/svanichkin/say/core/callstate"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/svanichkin/say/core/menu"
	"github.com/svanichkin/say/ghost"
	"github.com/svanichkin/say/gui"
	"github.com/svanichkin/say/keys"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/ui"
)

// The ghost voices' menus: moving onto a voice plays it, entering one
// chooses it and loops the sample through it, a value is heard as the
// cursor comes onto it and kept when chosen, Ресет brings back the values
// as they were on entering. GHOST_SHOTS=<folder> (GHOST_GUI=1: the
// window's) also draws each step, as make shots does.
func TestGhostMenus(t *testing.T) {
	lang.Set("ru")
	var mu sync.Mutex
	plays, stops := 0, 0
	var gen func([]int16)
	was := GhostPlayStream
	defer func() { GhostPlayStream = was }()
	GhostPlayStream = func(g func([]int16), rate int) func() {
		mu.Lock()
		plays++
		gen = g
		mu.Unlock()
		return func() { mu.Lock(); stops++; mu.Unlock() }
	}
	count := func() (int, int) { ui.HomeHoversDone(); mu.Lock(); defer mu.Unlock(); return plays, stops }

	if err := ghost.Load(filepath.Join(t.TempDir(), "say-ghost.json")); err != nil {
		t.Fatal(err)
	}
	a := &App{}
	shotsDir := os.Getenv("GHOST_SHOTS")
	cols, rows := 100, 24
	if shotsDir != "" {
		ui.ShotSetup()
		if os.Getenv("GHOST_GUI") != "" {
			ui.SetPixelMode()
			cols, rows = gui.Cols, 24
		} else {
			ui.SetColorMode("truecolor")
		}
	}
	in := gui.Input{
		Frame: ui.PixelFrame, FrameRGB: ui.FrameRGB, FrameRGBRow: ui.FrameRGBRow, FrameY: ui.FrameY,
		Accents: ui.Accents, Chat: ui.ChatAccent, Brick: ui.BrickColour, Mono: ui.AccentMono,
		Seeds: ui.FrameSeeds, Latency: callstate.PeerLatencySnapshot,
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

	ui.SetHome(a.ghostVoicesMenu, func(string) {}, func() {})
	menu.Get().Show(true)
	defer func() { menu.Get().Show(false); ui.SetHome(nil, nil, nil) }()
	menu.Get().Refresh()
	if p, _ := count(); p != 1 {
		t.Fatalf("the voice under the cursor not heard: %d plays", p)
	}
	shot("voices")
	pressKeys(t, keys.Down) // Робот
	if p, _ := count(); p != 2 {
		t.Fatalf("moving onto Робот: %d plays, want 2", p)
	}
	pressKeys(t, '\r') // into Робот: chosen, the sample looped
	if ghost.Chosen() != "robot" {
		t.Fatalf("entering Робот chose %q", ghost.Chosen())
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
	v, _ := ghost.Get("robot")
	if v.Values["pitch"] != 65 {
		t.Fatalf("robot's pitch %v after choosing, want 65", v.Values["pitch"])
	}
	pressKeys(t, keys.Esc) // back to the knobs
	shot("robot-changed")
	// Ресет: back to the values on entering
	for i := 0; i < len(ghost.Knobs)+1; i++ {
		pressKeys(t, keys.Down)
	}
	pressKeys(t, '\r')
	v, _ = ghost.Get("robot")
	if v.Values["pitch"] != 100 {
		t.Fatalf("robot's pitch %v after Ресет, want 100", v.Values["pitch"])
	}
	pressKeys(t, keys.Esc, keys.Esc)
	if _, s := count(); s == 0 {
		t.Fatal("leaving the voice did not stop its loop")
	}
	text := ui.Shot(cols, rows)
	if !strings.Contains(text, "Робот") {
		t.Fatalf("the voices' list not drawn after going back")
	}
	if shotsDir != "" { // the incoming screen of a call in ghost mode, the call's column of two
		menu.Get().Show(false)
		ui.Ringing("ghost\n201:8c3a:15f2:e9b0:4d71:a6c8:3f05:92de", true, true, func(bool, bool) {})
		shot("incoming-ghost")
		ui.RingingOver()
		menu.Get().Show(true)
		ui.SetHome(func() []menu.Item { return a.callModeMenu(contacts.Device{Host: "201::8", Port: 7777}) }, func(string) {}, func() {})
		menu.Get().Refresh()
		shot("call-mode")
		ui.SetHome(a.ghostVoicesMenu, func(string) {}, func() {})
		menu.Get().Refresh()
	}
	// + makes «Голос 2» and opens it, its name first, typed in at once
	pressKeys(t, keys.Down, '\r')
	if ghost.Chosen() != "u2" {
		t.Fatalf("+ chose %q, want u2", ghost.Chosen())
	}
	for _, r := range "Тьма" {
		ui.KeyInput(r)
	}
	shot("new-voice")
	pressKeys(t, keys.Down) // leaving the field sets it
	if v, _ := ghost.Get("u2"); v.Name != "Тьма" {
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

// What the picture hides and with what: each a "name value" opening its
// choices, the one kept ticked.
func TestGhostCoverMenu(t *testing.T) {
	lang.Set("ru")
	if err := ghost.Load(filepath.Join(t.TempDir(), "say-ghost.json")); err != nil {
		t.Fatal(err)
	}
	a := &App{}
	item := func(key string) menu.Item {
		for _, it := range a.ghostLookMenu() {
			if it.Key == key {
				return it
			}
		}
		t.Fatal("no item", key)
		return menu.Item{}
	}
	if it := a.ghostMenu()[1]; it.Text != "Внешность" || it.Open == nil || len(a.ghostMenu()) != 4 {
		t.Fatal("no Внешность after Голос", it.Text)
	}
	if it := item("cover"); it.Text != "Скрывать Глаза" || !it.Open()[0].Tick {
		t.Fatal(it.Text)
	}
	item("tilt").Do()
	if !ghost.Tilt() {
		t.Fatal("not turned on")
	}
	item("tilt").Do()
	if ghost.Tilt() {
		t.Fatal("not turned off")
	}
	item("cover").Open()[1].Do()
	for _, it := range a.ghostLookMenu() {
		if it.Key == "tilt" {
			t.Fatal("the eyes' switch over the face")
		}
	}
	if it := item("cover"); it.Text != "Скрывать Лицо" || !it.Open()[1].Tick {
		t.Fatal(it.Text)
	}
	item("fill").Open()[2].Do()
	if it := item("fill"); it.Text != "Заливка Шум" || ghost.Fill() != ghost.FillNoise {
		t.Fatal(it.Text)
	}
}
