package model

import (
	"runtime"
	"slices"
	"testing"

	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
)

// faceGroupItems are the items of FaceItems' group key, as the face chosen is.
func faceGroupItems(t *testing.T, key string) []menus.Own {
	t.Helper()
	for _, g := range FaceItems() {
		if g.Key == key {
			return g.Open()
		}
	}
	t.Fatalf("no group %q", key)
	return nil
}

// The cursor on a shape or a way its edge fades shows it; the one chosen
// stays so, ticked, until it is done.
func TestFacePreview(t *testing.T) {
	look.KeepFace("")
	defer look.KeepFace("")
	look.SetFace(look.Face{Form: look.FormSquare, Fade: 50})
	for _, at := range [][2]string{{"shape", "form"}, {"fade", "curve"}} {
		key := at[1]
		was := look.FaceChosen()
		i := slices.IndexFunc(faceGroupItems(t, at[0]), func(o menus.Own) bool { return o.Key == key })
		if i < 0 {
			t.Fatalf("no %s in %s", key, at[0])
		}
		of := faceGroupItems(t, at[0])[i].Open()
		last := of[len(of)-1]
		last.Hover()
		if look.FaceNow() == was || look.FaceChosen() != was {
			t.Errorf("%s: shown %+v, chosen %+v", key, look.FaceNow(), look.FaceChosen())
		}
		if last.Unhover(); look.FaceNow() != was {
			t.Errorf("%s left: %+v", key, look.FaceNow())
		}
		last.Hover()
		last.Do()
		if last.Unhover(); look.FaceNow() == was {
			t.Errorf("%s done: not chosen", key)
		}
	}
}

// Each group has what does something as the face is: what does nothing is
// not there. Движение: the kind, how fast and how strongly, always.
func TestFaceGroups(t *testing.T) {
	look.KeepFace("")
	defer look.KeepFace("")
	groups := []string{"shape", "fade", "shift", "outline"}
	if runtime.GOOS != "plan9" {
		groups = append(groups, "motion")
	}
	groups = append(groups, "noise")
	var got []string
	for _, g := range FaceItems() {
		got = append(got, g.Key)
	}
	if !slices.Equal(got, groups) {
		t.Fatalf("groups %v, want %v", got, groups)
	}
	for _, c := range []struct {
		face  look.Face
		group string
		keys  []string
	}{
		{look.Face{Form: look.FormSquare}, "shape", []string{"form", "round"}},
		{look.Face{Form: look.FormOval}, "shape", []string{"form"}},
		{look.Face{Form: look.FormStar}, "shape", []string{"form", "points", "deep", "round"}},
		{look.Face{Form: look.FormFlower}, "shape", []string{"form", "points", "deep"}},
		{look.Face{}, "fade", []string{"fade"}},
		{look.Face{Fade: 50, Curve: look.CurveLinear}, "fade", []string{"fade", "curve"}},
		{look.Face{Fade: 50, Curve: look.CurvePixels}, "fade", []string{"fade", "curve", "grain", "scatter"}},
		{look.Face{Fade: 50, Curve: look.CurveDots}, "fade", []string{"fade", "curve", "grain"}},
		{look.Face{}, "shift", []string{"split"}},
		{look.Face{Split: 30}, "shift", []string{"split", "splitHue"}},
		{look.Face{}, "outline", []string{"neon"}},
		{look.Face{Neon: 30}, "outline", []string{"neon", "hue"}},
		{look.Face{}, "motion", []string{"move", "motion", "force"}},
	} {
		if c.group == "motion" && runtime.GOOS == "plan9" {
			continue
		}
		look.SetFace(c.face)
		var keys []string
		for _, it := range faceGroupItems(t, c.group) {
			keys = append(keys, it.Key)
		}
		if !slices.Equal(keys, c.keys) {
			t.Errorf("%s of %+v: %v, want %v", c.group, c.face, keys, c.keys)
		}
	}
}

// Движение's kind: each of look.Moves, the one chosen ticked; choosing one
// keeps it.
func TestFaceMoves(t *testing.T) {
	if runtime.GOOS == "plan9" {
		t.Skip("no motion")
	}
	look.KeepFace("")
	defer look.KeepFace("")
	look.SetFace(look.Face{Neon: 50, Motion: 40})
	kind := func() menus.Own {
		for _, it := range faceGroupItems(t, "motion") {
			if it.Key == "move" {
				return it
			}
		}
		t.Fatal("no kind")
		return menus.Own{}
	}
	var keys []string
	for _, o := range kind().Open() {
		keys = append(keys, o.Key)
		if o.Tick != (o.Key == look.MoveBand) {
			t.Errorf("%s ticked %v", o.Key, o.Tick)
		}
	}
	if !slices.Equal(keys, look.Moves) {
		t.Fatalf("kinds %v, want %v", keys, look.Moves)
	}
	for _, o := range kind().Open() {
		if o.Key == look.MoveGlitch {
			o.Do()
		}
	}
	if look.FaceChosen().Move != look.MoveGlitch {
		t.Fatalf("chosen %q", look.FaceChosen().Move)
	}
}

// Голубой шум is a switch among the face's groups.
func TestFaceNoise(t *testing.T) {
	was := look.FaceChosen()
	defer look.SetFace(was)
	noise := func() menus.Own {
		items := FaceItems()
		return items[slices.IndexFunc(items, func(o menus.Own) bool { return o.Key == "noise" })]
	}
	for _, want := range []bool{!was.Noise, was.Noise} {
		noise().Do()
		if it := noise(); !it.Toggle || it.On != want || look.PictureShine().Noise != want {
			t.Errorf("not turned: %+v, want %v", it, want)
		}
	}
}
