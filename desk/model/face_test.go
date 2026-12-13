package model

import (
	"testing"

	"github.com/svanichkin/say/look"
)

// The cursor on a shape or a way its edge fades shows it; the one chosen
// stays so, ticked, until it is done.
func TestFacePreview(t *testing.T) {
	look.KeepFace("")
	defer look.KeepFace("")
	look.SetFace(look.Face{Form: look.FormSquare, Fade: 50})
	for _, key := range []string{"form", "curve"} {
		was := look.FaceChosen()
		for _, it := range FaceItems() {
			if it.Key != key {
				continue
			}
			of := it.Open()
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
}
