//go:build darwin || windows

package menus

import (
	"path/filepath"
	"testing"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/ghost"
)

// What the picture hides and with what: each a "name value" opening its
// choices, the one kept ticked.
func TestGhostCoverMenu(t *testing.T) {
	lang.Set("ru")
	if err := ghost.Load(filepath.Join(t.TempDir(), "say-ghost.json")); err != nil {
		t.Fatal(err)
	}
	a := &homeApp{}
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
