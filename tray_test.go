package main

import (
	"path/filepath"
	"testing"

	"github.com/svanichkin/say/core/home"
	"github.com/svanichkin/say/desk/skin"
)

// The tray's look: Say's until chosen otherwise; kept in its file, read
// back at the next start.
func TestTrayChoiceKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c-tray.json")
	a := &trayApp{App: home.New(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)}
	a.initTray(path, nil, nil)
	if a.traySkin() != skin.Classic {
		t.Fatal("not Say's look from the start")
	}
	a.setSkin(skin.System)
	b := &trayApp{App: home.New(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)}
	b.initTray(path, nil, nil)
	if b.traySkin() != skin.System {
		t.Fatal("the system skin not kept")
	}
}
