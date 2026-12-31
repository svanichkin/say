package look

import "testing"

// A person's own look is only what was chosen for them: the rest follows
// everyone's as it changes, and forgotten, all of it.
func TestPeople(t *testing.T) {
	KeepFace("")
	kept := map[string][]byte{}
	People(func(who string) []byte { return kept[who] }, func(who string, own []byte) { kept[who] = own })
	defer func() { People(nil, nil); KeepFace("") }()

	if FaceOf("A").Chosen || HasOwnFace("A") {
		t.Fatal("chosen by itself")
	}
	ChangeFace("A", func(f *Face) { f.Form = FormStar })
	if string(kept["A"]) != `{"form":"star"}` {
		t.Fatalf("kept %s", kept["A"])
	}
	if f := FaceOf("A"); !f.Chosen || f.Form != FormStar || FaceNow().Chosen || FaceOf("B").Chosen || FaceOf("").Chosen {
		t.Fatalf("shown %+v", f)
	}
	ChangeFace("", func(f *Face) { f.Form, f.Fade, f.Noise = FormHeart, 40, true })
	if f := FaceOf("A"); f.Form != FormStar || f.Fade != 40 || !f.Noise || FaceOf("B").Form != FormHeart {
		t.Fatalf("everyone's changed: %+v", f)
	}
	ChangeFace("A", func(f *Face) { f.Noise = false }) // off for them alone
	if FaceOf("A").Noise || !FaceNow().Noise || FaceOf("A").Shine().Noise != 0 {
		t.Fatal("the noise")
	}

	try := FaceChosenOf("A")
	try.Form = FormOval
	TryFaceOf("A", try)
	if FaceOf("A").Form != FormOval || FaceNow().Form != FormHeart || FaceOf("B").Form != FormHeart || FaceChosenOf("A").Form != FormStar {
		t.Fatal("tried on another too")
	}
	EndTry(try) // everyone's: another
	if FaceOf("A").Form != FormOval {
		t.Fatal("ended by another's")
	}
	EndTryOf("A", try)
	if FaceOf("A").Form != FormStar {
		t.Fatal("still tried")
	}
	TryFace(try) // on everyone: those with a form of their own keep it
	if FaceOf("A").Form != FormStar || FaceOf("B").Form != FormOval {
		t.Fatal("everyone's tried")
	}
	EndTry(try)

	ForgetFace("A")
	if HasOwnFace("A") || FaceOf("A") != FaceNow() {
		t.Fatal("not forgotten")
	}
	kept["A"] = []byte("not JSON")
	if FaceOf("A") != FaceNow() {
		t.Fatal("what cannot be read")
	}
}
