package api

import (
	"encoding/json"
	"testing"

	"github.com/svanichkin/say/core"
)

type menuEvents struct{ navigated []string }

func (*menuEvents) Changed()               {}
func (e *menuEvents) Navigate(path string) { e.navigated = append(e.navigated, path) }
func (*menuEvents) Flash(key, text string) {}
func (*menuEvents) Blink(key string)       {}
func (*menuEvents) Show(on bool)           {}
func (*menuEvents) Status(text string)     {}

func items(t *testing.T, path string) map[string]Item {
	t.Helper()
	js, err := Menu(path)
	if err != nil {
		t.Fatal(err)
	}
	var col []Item
	if err := json.Unmarshal([]byte(js), &col); err != nil {
		t.Fatal(err)
	}
	m := map[string]Item{}
	for _, it := range col {
		m[it.Key] = it
	}
	return m
}

// The menu through the API: its first column, the settings by their path,
// a switch turned by MenuDo, a field and an item that is none.
func TestMenu(t *testing.T) {
	dir := t.TempDir()
	core.LoadPrefs("", false, false)
	if _, err := openMenu(dir, t.TempDir(), "200::1", &menuEvents{}); err != nil {
		t.Fatal(err)
	}
	root := items(t, "[]")
	if !root["contacts"].Opens || !root["settings"].Opens || root["dial"].Field == nil || !root["dial"].Field.Submit {
		t.Fatalf("the first column: %+v", root)
	}
	set := items(t, `["settings","net"]`)
	lan := set["lan"]
	if !lan.Does || lan.Mark != "✓" || len(lan.MarkColour) != 3 {
		t.Fatalf("Local network: %+v", lan)
	}
	if err := MenuDo(`["settings","net","lan"]`); err != nil {
		t.Fatal(err)
	}
	if core.LAN() || items(t, `["settings","net"]`)["lan"].Mark != "x" {
		t.Fatal("Local network not turned off")
	}
	if err := MenuDo(`["settings","nothing"]`); err == nil {
		t.Fatal("an item not there done")
	}
	if _, err := Menu(`["dial"]`); err == nil {
		t.Fatal("a field opened as a column")
	}
}
