package menus

import (
	"encoding/json"
	"github.com/svanichkin/saycore/api"
	"path/filepath"
	"testing"
)

// The app's own items stand in the settings, open, are done and slid as the
// menu's; a slider keeps within its ends.
func TestOwnSettings(t *testing.T) {
	wide, round := false, 20
	SetSettings(func() []Own {
		return []Own{{Key: "face", Text: "Face", Camera: true, Open: func() []Own {
			return []Own{
				{Key: "wide", Text: "Wide", Tick: wide, Do: func() { wide = true }},
				{Key: "round", Text: "Round", Apart: true, Slide: &Slide{Value: round, Max: 100, Step: 5, Suffix: "%", Set: func(v int) { round = v }}},
			}
		}}}
	})
	defer SetSettings(nil)
	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: filepath.Join(t.TempDir(), "c.json"), Contacts: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if err := StartMenu(); err != nil {
		t.Fatal(err)
	}
	if a, err := theMenu(); err == nil {
		a.Store().Welcome() // the first start's steps done
	}
	column := func(path string) (items []Item) {
		t.Helper()
		js, err := Menu(path)
		if err != nil || json.Unmarshal([]byte(js), &items) != nil {
			t.Fatalf("the column %s: %v", path, err)
		}
		return items
	}
	found := false
	for _, it := range column(`["settings"]`) {
		found = found || it.Key == "face" && it.Opens && it.Text == "Face"
	}
	if !found {
		t.Fatalf("not in the settings: %+v", column(`["settings"]`))
	}
	face := column(`["settings","face"]`)
	if len(face) != 4 || !face[0].Does || face[0].Tick || !face[2].Back || !face[3].Close {
		t.Fatalf("its column: %+v", face)
	}
	if f := face[1].Field; f == nil || f.Value != "20" || f.Max != 100 || f.Step != 5 || f.Suffix != "%" || f.Placeholder != "Round" {
		t.Fatalf("the slider: %+v", face[1].Field)
	}
	if MenuDo(`["settings","face","wide"]`) != nil || !column(`["settings","face"]`)[0].Tick {
		t.Error("done, not ticked")
	}
	for v, want := range map[string]int{"45": 45, "400": 100, "-3": 0} {
		if MenuSet(`["settings","face","round"]`, v); round != want {
			t.Errorf("set to %s: %d, want %d", v, round, want)
		}
	}
}
