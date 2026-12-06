package main

import (
	"path/filepath"
	"testing"

	"github.com/svanichkin/say/core/home"
)

// Where Say's icon lives: the tray until chosen otherwise; kept in its file,
// read back at the next start.
func TestTrayChoiceKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c-tray.json")
	a := &trayApp{App: home.New(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)}
	a.initTray(path, nil)
	if !a.trayOn() {
		t.Fatal("not in the tray from the start")
	}
	a.setTray(false)
	b := &trayApp{App: home.New(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)}
	b.initTray(path, nil)
	if b.trayOn() {
		t.Fatal("the Dock choice not kept")
	}
}
