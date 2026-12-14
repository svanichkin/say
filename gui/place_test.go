//go:build darwin || windows || ((linux || freebsd || netbsd) && cgo)

package gui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/svanichkin/say/desk/model"
)

// The place written is the place read back; a missing or broken file is no
// place, and the window opens as it did before.
func TestWindowPlaceRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "say", "config-window.json")
	if _, ok := LoadPlace(path); ok {
		t.Fatal("a place without a file")
	}
	want := model.Place{X: -1200, Y: 40, W: 900, H: 700} // a monitor left of the main one
	if err := SavePlace(path, want); err != nil {
		t.Fatal(err)
	}
	if got, ok := LoadPlace(path); !ok || got != want {
		t.Fatalf("read back %+v (ok %v), want %+v", got, ok, want)
	}
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := LoadPlace(path); ok {
		t.Fatal("a broken file read as a place")
	}
	if _, ok := LoadPlace(""); ok {
		t.Fatal("a place without a path")
	}
}

// AppKit can reopen or quit before the hidden classic window gets a tick.
func TestSystemWindowPlaceBeforeTick(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config-window.json")
	var k placeKeeper
	k.restore(path)
	defer k.restore("")
	want := model.Place{X: 85, Y: 64, W: 913, H: 581, Max: true} // filling the screen, and where it goes back to
	SetPlace(want)
	SetPlace(model.Place{})
	check := func() {
		t.Helper()
		if p, ok := Place(); !ok || p != want {
			t.Fatalf("place = %+v (ok %v), want %+v", p, ok, want)
		}
	}
	check()
	k.flush()
	var next placeKeeper
	if _, ok := next.restore(path); !ok {
		t.Fatal("missing place on restart")
	}
	check()
}

func TestClassicTitleBarRoundTrip(t *testing.T) {
	outer := model.Place{X: 90, Y: 70, W: 890, H: 595}
	for _, title := range []int{0, 22, 32} {
		content := contentPlace(outer, title)
		if content.Y != 70+title || content.H != 595-title || contentPlace(content, -title) != outer {
			t.Errorf("title %d, content %+v", title, content)
		}
	}
}
