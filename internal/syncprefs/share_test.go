package syncprefs

import (
	"testing"

	"github.com/svanichkin/saycore/prefs"
)

func TestGeneralCombinesPortableGroups(t *testing.T) {
	refreshed := false
	ui := prefs.Store{Groups: map[string]prefs.Group{"sounds": {}}, Refresh: func() { refreshed = true }}
	store := general(ui)
	if _, ok := store.Groups["sounds"]; !ok || len(ui.Groups) != 1 {
		t.Fatal("missing menu setting or modified input")
	}
	for _, name := range []string{"lan", "direct"} {
		g := store.Groups[name]
		if g.Read == nil || g.Apply == nil {
			t.Fatalf("incomplete %s preference", name)
		}
		b, _, err := g.Read()
		if err != nil || (string(b) != "true" && string(b) != "false") {
			t.Fatalf("%s: %s, %v", name, b, err)
		}
	}
	store.Refresh()
	if !refreshed {
		t.Fatal("lost menu refresh")
	}
}
