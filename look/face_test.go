package look

import (
	"os"
	"path/filepath"
	"testing"
)

// The shape chosen is kept and takes every place's; until one is, each has
// its own.
func TestFace(t *testing.T) {
	defer KeepFace("")
	path := filepath.Join(t.TempDir(), "face.json")
	KeepFace(path)
	if r, round := FaceShape(Golden, 50); r != Golden || round != 50 {
		t.Fatalf("none chosen: %v %d", r, round)
	}
	SetFace(Face{Form: FormWide, Round: 140})
	KeepFace("")
	KeepFace(path)
	if r, round := FaceShape(1, 0); r != Golden || round != 100 {
		t.Fatalf("a rectangle, read again: %v %d", r, round)
	}
	SetFace(Face{Round: 100})
	if r, round := FaceShape(Golden, 50); r != 1 || round != 100 {
		t.Fatalf("a square all round is a circle: %v %d", r, round)
	}
}

// A shape kept before there were forms: a rectangle by "wide", its fading
// left only where it was switched on.
func TestFaceKeptBefore(t *testing.T) {
	defer KeepFace("")
	path := filepath.Join(t.TempDir(), "face.json")
	for _, c := range []struct {
		kept string
		form string
		fade int
	}{
		{`{"chosen":true,"wide":true,"round":75,"soft":true,"fade":60,"curve":1}`, FormWide, 60},
		{`{"chosen":true,"wide":false,"round":75,"soft":false,"fade":60}`, FormSquare, 0},
		{`{"chosen":true,"form":"star","points":99,"fade":60,"curve":99}`, FormStar, 60},
	} {
		if err := os.WriteFile(path, []byte(c.kept), 0o600); err != nil {
			t.Fatal(err)
		}
		KeepFace(path)
		if f := FaceNow(); !f.Chosen || f.Form != c.form || f.Fade != c.fade || f.Points > MaxPoints || f.Curve >= curves {
			t.Errorf("%s: %+v", c.kept, f)
		}
	}
}

// A shape tried is shown, not chosen nor kept; left, the chosen one is back.
func TestTryFace(t *testing.T) {
	defer KeepFace("")
	path := filepath.Join(t.TempDir(), "face.json")
	KeepFace(path)
	SetFace(Face{Form: FormHeart})
	star, oval := FaceChosen(), FaceChosen()
	star.Form, oval.Form = FormStar, FormOval
	TryFace(star)
	if FaceNow().Form != FormStar || FaceChosen().Form != FormHeart {
		t.Fatalf("tried: shown %s, chosen %s", FaceNow().Form, FaceChosen().Form)
	}
	TryFace(oval)
	if EndTry(star); FaceNow().Form != FormOval {
		t.Fatal("the one tried before, left late, ended the one tried now")
	}
	if EndTry(oval); FaceNow().Form != FormHeart {
		t.Fatalf("left: %s shown", FaceNow().Form)
	}
	TryFace(star)
	if KeepFace(path); FaceNow().Form != FormHeart {
		t.Fatalf("tried alone was kept: %s", FaceNow().Form)
	}
	TryFace(star)
	SetFace(star)
	if EndTry(star); FaceNow().Form != FormStar {
		t.Fatal("chosen, then left: not shown")
	}
}

func TestSyncFacePreference(t *testing.T) {
	defer KeepFace("")
	dir := t.TempDir()
	KeepFace(filepath.Join(dir, "from"))
	p := FacePreference()
	if _, at, _ := p.Read(); !at.IsZero() {
		t.Fatal("default advertised")
	}
	SetFace(Face{Form: FormWide, Round: 58, Neon: 80})
	want := FaceChosen()
	TryFace(Face{Form: FormSquare})
	data, at, err := p.Read()
	if err != nil || at.IsZero() {
		t.Fatal(at, err)
	}
	path := filepath.Join(dir, "to")
	KeepFace(path)
	if err := p.Apply(data, at); err != nil {
		t.Fatal(err)
	}
	KeepFace(path)
	if FaceChosen() != want {
		t.Fatal("preview or wrong face synced")
	}
	if p.Apply([]byte(`{"chosen":true,"round":-2}`), at) == nil || FaceChosen() != want {
		t.Fatal("invalid face accepted")
	}
}
