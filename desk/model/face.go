package model

import (
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/api"
)

// FaceSettings is the shape people are shown in (look.Face) in the settings
// (api.SetSettings): a square or a rectangle, and how round its corners
// are, our camera over them in the shape as it is chosen.
func FaceSettings() []api.Own {
	return []api.Own{{Key: "face", Text: lang.T(lang.Face), Camera: true, Open: func() []api.Own {
		f := look.FaceNow()
		form := func(key string, text string, wide bool) api.Own {
			on := f.Chosen && f.Wide == wide
			return api.Own{Key: key, Text: text, Tick: on, Start: on, Do: func() {
				f := look.FaceNow()
				f.Wide = wide
				look.SetFace(f)
			}}
		}
		return []api.Own{
			form("square", lang.T(lang.FaceSquare), false),
			form("wide", lang.T(lang.FaceWide), true),
			{Key: "round", Text: lang.T(lang.FaceRound), Apart: true, Slide: &api.Slide{Value: f.Round, Max: 100, Step: 5, Suffix: "%", Set: func(v int) {
				f := look.FaceNow()
				f.Round = v
				look.SetFace(f)
			}}},
		}
	}}}
}
