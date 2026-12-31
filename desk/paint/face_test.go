package paint_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/svanichkin/say/desk/callview"
	"github.com/svanichkin/say/desk/paint"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/api"
)

func TestSyncedAvatarStyle(t *testing.T) {
	look.KeepFace("")
	defer look.KeepFace("")
	look.People(func(uid string) []byte {
		if uid == "custom" {
			return []byte(`{"form":"square","round":35}`)
		}
		return nil
	}, nil)
	defer look.People(nil, nil)
	a := &api.Avatar{UID: "same", Initials: "AB"}
	group := look.FacePreference()
	look.SetFace(look.Face{Form: look.FormWide, Round: 60, Neon: 70})
	data, _, err := group.Read()
	if err != nil {
		t.Fatal(err)
	}
	look.SetFace(look.Face{Form: look.FormSquare})
	before := paint.ListFace(a, 40, 14)
	style := callview.FaceAll(a.UID)
	if err := group.Apply(data, time.Now()); err != nil {
		t.Fatal(err)
	}
	after := paint.ListFace(a, 40, 14)
	if style == callview.FaceAll(a.UID) || callview.FaceRatio(a.UID, 1) <= 1 || callview.FaceRound(a.UID, -1) != 60 || callview.FaceNeon(a.UID) == 0 {
		t.Fatal("stale native style")
	}
	if bytes.Equal(before.Pix, after.Pix) || before.Rect != after.Rect || after.RGBAAt(20, 0).A != 0 || after.RGBAAt(20, 20).A == 0 {
		t.Fatal("stale or misaligned sidebar avatar")
	}
	if callview.FaceRatio("custom", 1) != 1 || callview.FaceRound("custom", -1) != 35 {
		t.Fatal("personal style lost")
	}
	if callview.FaceAll("") != callview.FaceAll(a.UID) {
		t.Fatal("different style for inherited appearance")
	}
}
