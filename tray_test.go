package main

import (
	"path/filepath"
	"testing"

	"github.com/svanichkin/say/core/home"
	"github.com/svanichkin/say/desk/skin"
)

// Where Say's icon lives: the tray until chosen otherwise; kept in its file,
// read back at the next start.
func TestTrayChoiceKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c-tray.json")
	a := &trayApp{App: home.New(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)}
	a.initTray(path, nil, nil)
	if !a.trayOn() {
		t.Fatal("not in the tray from the start")
	}
	a.setTray(false)
	a.setSkin(skin.System)
	b := &trayApp{App: home.New(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)}
	b.initTray(path, nil, nil)
	if b.trayOn() {
		t.Fatal("the Dock choice not kept")
	}
	if b.traySkin() != skin.System {
		t.Fatal("the system skin not kept")
	}
}
