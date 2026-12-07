package main

import (
	"path/filepath"
	"testing"

	"github.com/svanichkin/say/core/home"
	"github.com/svanichkin/say/desk/skin"
)

// The tray's look: the system's until chosen otherwise; kept in its file,
// read back at the next start.
func TestTrayChoiceKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c-tray.json")
	a := &trayApp{App: home.New(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)}
	a.initTray(path, nil, nil)
	if a.traySkin() != skin.System {
		t.Fatal("not the system's look from the start")
	}
	a.setSkin(skin.Classic)
	b := &trayApp{App: home.New(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)}
	b.initTray(path, nil, nil)
	if b.traySkin() != skin.Classic {
		t.Fatal("Say's look not kept")
	}
}
