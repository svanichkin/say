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
	for _, g := range FaceItems("") {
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
	for _, g := range FaceItems("") {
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

// Голубой шум opens to its switch and, on, to its points' size.
func TestFaceNoise(t *testing.T) {
	was := look.FaceChosen()
	defer look.SetFace(was)
	noise := func() []menus.Own {
		items := FaceItems("")
		return items[slices.IndexFunc(items, func(o menus.Own) bool { return o.Key == "noise" })].Open()
	}
	for _, want := range []bool{!was.Noise, was.Noise} {
		noise()[0].Do()
		its := noise()
		if !its[0].Toggle || its[0].On != want || (look.PictureShine().Noise > 0) != want || (len(its) == 2) != want {
			t.Errorf("not turned: %+v, want %v", its, want)
		}
		if want {
			for v, dot := range map[int]int{0: 1, 40: 3, 100: 6} {
				if its[1].Slide.Set(v); look.PictureShine().Noise != dot {
					t.Errorf("%d%%: points of %d, want %d", v, look.PictureShine().Noise, dot)
				}
			}
		}
	}
}

// A contact's own: what is chosen there is theirs alone, tried on them
// alone; the last item, while they have any, takes it off.
func TestPersonFace(t *testing.T) {
	look.KeepFace("")
	kept := map[string][]byte{}
	look.People(func(who string) []byte { return kept[who] }, func(who string, own []byte) { kept[who] = own })
	defer func() { look.People(nil, nil); look.KeepFace("") }()
	find := func(of []menus.Own, key string) menus.Own {
		t.Helper()
		i := slices.IndexFunc(of, func(o menus.Own) bool { return o.Key == key })
		if i < 0 {
			t.Fatalf("no %s", key)
		}
		return of[i]
	}
	star := func() menus.Own {
		return find(find(find(FaceItems("BOB"), "shape").Open(), "form").Open(), look.FormStar)
	}
	star().Hover()
	if look.FaceOf("BOB").Form != look.FormStar || look.FaceNow().Form == look.FormStar {
		t.Fatal("not tried on them alone")
	}
	star().Do()
	find(find(FaceItems("BOB"), "fade").Open(), "fade").Slide.Set(35)
	if f := look.FaceOf("BOB"); f.Form != look.FormStar || f.Fade != 35 || look.FaceNow().Fade != 0 || look.FaceNow().Chosen {
		t.Fatalf("chosen: %+v, everyone's %+v", f, look.FaceNow())
	}
	find(FaceItems("BOB"), "asAll").Do()
	for _, it := range FaceItems("BOB") {
		if it.Key == "asAll" {
			t.Fatal("still offered")
		}
	}
	if look.FaceOf("BOB") != look.FaceNow() {
		t.Fatal("not as everyone")
	}
}

// The peer's view is in their own shape, ours in everyone's; both fit.
func TestLayoutPeerShape(t *testing.T) {
	look.KeepFace("")
	peer := look.Face{Chosen: true, Form: look.FormTall}
	for _, c := range []struct {
		w, h int
		pair bool
	}{{1100, 800, true}, {390, 844, false}, {844, 390, false}} {
		l := LayoutCall(c.w, c.h, min(c.w, c.h)/3, 12, c.pair, peer)
		ours, theirs := l.Panes[0], l.Panes[1]
		if ours.W-ours.H > 1 || ours.H-ours.W > 1 || float64(theirs.H) < 1.5*float64(theirs.W) {
			t.Errorf("%+v: ours %+v, theirs %+v", c, ours, theirs)
		}
		if c.pair && (theirs.X < ours.X+ours.W+12 || l.Panes[2].Y < max(ours.Y+ours.H, theirs.Y+theirs.H)+12 || l.Panes[2].Y+l.Panes[2].H > c.h) {
			t.Errorf("%+v: over one another: %+v", c, l.Panes)
		}
	}
}
