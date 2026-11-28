package ghost

import (
	"math"
	"path/filepath"
	"testing"
)

func TestVoicesStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "say-ghost.json")
	if err := Load(path); err != nil {
		t.Fatal(err)
	}
	if got := Voices(); len(got) != 2 || got[0].ID != "ghost" || got[1].ID != "robot" {
		t.Fatalf("built-in voices: %+v", got)
	}
	if Chosen() != "ghost" {
		t.Fatalf("chosen %q, want ghost", Chosen())
	}
	a, b := Add(), Add()
	if a != "u2" || b != "u3" {
		t.Fatalf("added %q %q, want u2 u3", a, b)
	}
	v, _ := Get("ghost")
	v.Values["pitch"] = 35
	SetValues("ghost", v.Values)
	Choose(b)
	Rename(b, "Dark")
	Rename("ghost", "x") // stays: built in
	Delete("robot")      // stays: built in
	Delete(a)
	if err := Load(path); err != nil { // as Say started again
		t.Fatal(err)
	}
	ids := []string{}
	for _, v := range Voices() {
		ids = append(ids, v.ID)
	}
	if len(ids) != 3 || ids[0] != "ghost" || ids[1] != "robot" || ids[2] != "u3" {
		t.Fatalf("voices after reload: %v", ids)
	}
	if u, _ := Get("u3"); u.Name != "Dark" {
		t.Fatalf("u3's name %q after reload, want Dark", u.Name)
	}
	if g, _ := Get("ghost"); g.Name != "" {
		t.Fatalf("the built-in ghost renamed to %q", g.Name)
	}
	if Chosen() != "u3" {
		t.Fatalf("chosen %q after reload, want u3", Chosen())
	}
	if g, _ := Get("ghost"); g.Values["pitch"] != 35 {
		t.Fatalf("ghost's pitch %v after reload, want 35", g.Values["pitch"])
	}
	Delete("u3")
	if Chosen() != "ghost" {
		t.Fatalf("the chosen voice deleted: chosen %q, want ghost", Chosen())
	}
}

// The built-in ghost voice is the bass robot chosen by ear.
func TestGhostIsTheBass(t *testing.T) {
	p := builtin["ghost"].Params()
	near := func(name string, got, want float64) {
		if math.Abs(got-want) > 0.6 {
			t.Errorf("%s %.2f, want %.2f", name, got, want)
		}
	}
	near("pitch low", p.PitchLo, 45)
	near("pitch high", p.PitchHi, 65)
	near("comb high", p.CombHi, 6)
	if p.WarpLo != 0.85 || math.Abs(p.WarpHi-0.95) > 1e-9 || p.Sub != 0.6 || p.CombFb != 0.25 || math.Abs(p.Smooth-0.35) > 1e-9 || p.Pace != 3 {
		t.Errorf("ghost's params %+v", p)
	}
	for _, k := range Knobs {
		for _, id := range []string{"ghost", "robot"} {
			v := builtin[id][k.Key]
			if k.Values[k.Nearest(v)] != v {
				t.Errorf("%s's %s %v is not one of its values", id, k.Key, v)
			}
		}
	}
}
