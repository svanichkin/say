package main

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/svanichkin/say/desk"
	"github.com/svanichkin/say/desk/skin"
)

// The tray's look: the system's until chosen otherwise; kept in its file,
// read back at the next start.
func TestTrayChoiceKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c-tray.json")
	a := &trayApp{}
	a.initTray(path, nil, nil)
	if a.traySkin() != skin.System {
		t.Fatal("not the system's look from the start")
	}
	a.setSkin(skin.Classic)
	b := &trayApp{}
	b.initTray(path, nil, nil)
	if b.traySkin() != skin.Classic {
		t.Fatal("Say's look not kept")
	}
}

func TestLatestSkinRequestWins(t *testing.T) {
	a := new(trayApp)
	a.tray.path = filepath.Join(t.TempDir(), "choice.json")
	a.tray.skin = skin.Classic
	a.tray.switching = true
	a.tray.desk = new(desk.Desk)
	var seen []string
	var active string
	a.applySkin(func(name string) error {
		seen = append(seen, name)
		if len(seen) == 1 {
			for i := range 100 {
				a.setLook(i%2 == 0)
			}
		}
		active = name
		return nil
	}, func() string { return active }, func(string, error) { t.Fatal("unexpected error") })
	if !slices.Equal(seen, []string{skin.Classic, skin.System}) || a.tray.switching || skinKept(a.tray.path) != skin.System {
		t.Fatalf("applied %q", seen)
	}
}

func TestSkinFailureRestoresSelection(t *testing.T) {
	a := new(trayApp)
	a.tray.path = filepath.Join(t.TempDir(), "choice.json")
	a.tray.skin = skin.System
	a.tray.switching = true
	want := errors.New("failed")
	reports := 0
	a.applySkin(func(string) error { return want }, func() string { return skin.Classic }, func(name string, err error) {
		if name != skin.System || err != want {
			t.Fatal("wrong failure")
		}
		reports++
	})
	if reports != 1 || a.traySkin() != skin.Classic || skinKept(a.tray.path) != skin.Classic {
		t.Fatal("lost active skin")
	}
}
