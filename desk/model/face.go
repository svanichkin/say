package model

import (
	"runtime"
	"strconv"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
)

// FaceItems are the shape people are shown in (look.Face) in Settings →
// Внешность (menus.SetAppearance), our camera over them in it and in each
// of its groups as it is chosen: Форма (the form, with what that form
// has), Прозрачность (how wide its edge goes into transparency, 0: sharp,
// with how and what that has), Сдвиг (the picture's colours moved apart),
// Обводка (its neon), Движение (how they move, and how fast) and Голубой
// шум (the picture and the video in black and white points). What does
// nothing as it is chosen is not there.
func FaceItems() []menus.Own {
	items := []menus.Own{
		faceGroup("shape", lang.FaceForm, faceShape),
		faceGroup("fade", lang.FaceCurve, faceFade),
		faceGroup("shift", lang.FaceShift, faceShift),
		faceGroup("outline", lang.FaceOutline, faceOutline),
	}
	if runtime.GOOS != "plan9" { // no GPU there: still
		items = append(items, faceGroup("motion", lang.FaceMotion, faceMotion))
	}
	noise := look.FaceChosen().Noise
	return append(items, menus.Own{Key: "noise", Text: lang.T(lang.FaceNoise), Toggle: true, On: noise,
		Do: func() { faceSet(func(f *look.Face) { f.Noise = !noise }) }})
}

// faceGroup is a group of the face's settings, opening its own column.
func faceGroup(key string, name lang.Key, items func(f look.Face) []menus.Own) menus.Own {
	return menus.Own{Key: key, Text: lang.T(name), Open: func() []menus.Own { return items(look.FaceChosen()) }}
}

// faceShape is Форма: the form and what that form has.
func faceShape(f look.Face) []menus.Own {
	items := []menus.Own{faceForm(f)}
	if look.Pointed(f.Form) {
		items = append(items, facePoints(f),
			faceSlide("deep", lang.FaceDeep, func(f *look.Face) *int { return &f.Deep }))
	}
	if look.Rounds(f.Form) {
		items = append(items, faceSlide("round", lang.FaceRound, func(f *look.Face) *int { return &f.Round }))
	}
	return items
}

// faceFade is Прозрачность: the edge's width, how it goes, its grains.
func faceFade(f look.Face) []menus.Own {
	items := []menus.Own{faceSlide("fade", lang.FaceFade, func(f *look.Face) *int { return &f.Fade })}
	if f.Fade > 0 {
		items = append(items, faceEffect(f))
		if look.Grained(f.Curve) {
			items = append(items, faceSlide("grain", lang.FaceGrain, func(f *look.Face) *int { return &f.Grain }))
		}
		if look.Scattered(f.Curve) {
			items = append(items, faceSlide("scatter", lang.FaceScatter, func(f *look.Face) *int { return &f.Scatter }))
		}
	}
	return items
}

// faceShift is Сдвиг: how far the colours move apart, and which.
func faceShift(f look.Face) []menus.Own {
	items := []menus.Own{faceSlide("split", lang.FaceStrength, func(f *look.Face) *int { return &f.Split })}
	if f.Split > 0 {
		colours := faceHue("splitHue", lang.FaceColour, func(f *look.Face) *int { return &f.SplitHue })
		colours.Slide.Max, colours.Slide.Step = 360-look.SplitTurn, look.SplitTurn
		items = append(items, colours)
	}
	return items
}

// faceOutline is Обводка: the neon and its colour.
func faceOutline(f look.Face) []menus.Own {
	items := []menus.Own{faceSlide("neon", lang.FaceNeon, func(f *look.Face) *int { return &f.Neon })}
	if f.Neon > 0 {
		items = append(items, faceHue("hue", lang.FaceColour, func(f *look.Face) *int { return &f.Hue }))
	}
	return items
}

// faceMotion is Движение: how the edge and the neon move (look.Moves), how
// fast (0: still) and how strongly.
func faceMotion(f look.Face) []menus.Own {
	var of []menus.Own
	for _, m := range look.Moves {
		of = append(of, faceOne(m, lang.T(faceMoves[m]), f.Move == m, func(f *look.Face) { f.Move = m }))
	}
	return []menus.Own{faceChoice("move", lang.FaceMove, of),
		faceSlide("motion", lang.FaceSpeed, func(f *look.Face) *int { return &f.Motion }),
		faceSlide("force", lang.FaceStrength, func(f *look.Face) *int { return &f.Force })}
}

var faceMoves = map[string]lang.Key{
	look.MoveBand: lang.FaceBand, look.MoveGlitch: lang.FaceGlitch,
}

// faceSet changes the face chosen.
func faceSet(change func(f *look.Face)) {
	f := look.FaceChosen()
	change(&f)
	look.SetFace(f)
}

// faceSlide is a slider of 0 to 100 of the face's number of gives.
func faceSlide(key string, name lang.Key, of func(f *look.Face) *int) menus.Own {
	f := look.FaceChosen()
	return menus.Own{Key: key, Text: lang.T(name), Slide: &menus.Slide{Value: *of(&f), Max: 100, Step: 5, Suffix: "%", Set: func(v int) {
		faceSet(func(f *look.Face) { *of(f) = v })
	}}}
}

// faceHue is a slider of a hue, in degrees.
func faceHue(key string, name lang.Key, of func(f *look.Face) *int) menus.Own {
	it := faceSlide(key, name, of)
	it.Slide.Max, it.Slide.Step, it.Slide.Suffix = 360, 10, "°"
	return it
}

// faceChoice is one of several, shown in its place: the one chosen after its name.
func faceChoice(key string, name lang.Key, of []menus.Own) menus.Own {
	text := lang.T(name)
	for _, o := range of {
		if o.Tick {
			text += " " + o.Text
		}
	}
	return menus.Own{Key: key, Text: text, Name: lang.T(name), InPlace: true, Open: func() []menus.Own { return of }}
}

// faceOne is one of a choice: shown while the cursor is on it, chosen as it is done.
func faceOne(key, text string, on bool, change func(f *look.Face)) menus.Own {
	with := func() look.Face {
		f := look.FaceChosen()
		change(&f)
		return f
	}
	return menus.Own{Key: key, Text: text, Tick: on, Start: on, Do: func() { faceSet(change) },
		Hover: func() { look.TryFace(with()) }, Unhover: func() { look.EndTry(with()) }}
}

var faceForms = map[string]lang.Key{
	look.FormSquare: lang.FaceSquare, look.FormWide: lang.FaceWide, look.FormTall: lang.FaceTall,
	look.FormOval: lang.FaceOval, look.FormOvalTall: lang.FaceOvalTall, look.FormTriangle: lang.FaceTriangle,
	look.FormHexagon: lang.FaceHexagon, look.FormStar: lang.FaceStar, look.FormFlower: lang.FaceFlower,
	look.FormHeart: lang.FaceHeart,
}

func faceForm(f look.Face) menus.Own {
	var of []menus.Own
	for _, form := range look.Forms {
		of = append(of, faceOne(form, lang.T(faceForms[form]), f.Form == form, func(f *look.Face) { f.Form = form }))
	}
	return faceChoice("form", lang.Face, of)
}

func facePoints(f look.Face) menus.Own {
	var of []menus.Own
	for n := look.MinPoints; n <= look.MaxPoints; n++ {
		of = append(of, faceOne(strconv.Itoa(n), strconv.Itoa(n), f.Points == n, func(f *look.Face) { f.Points = n }))
	}
	return faceChoice("points", lang.FacePoints, of)
}

// faceEffects are the ways an edge fades, by look's Curve.
var faceEffects = []struct {
	key  string
	name lang.Key
}{
	look.CurveLinear: {"linear", lang.FaceLinear}, look.CurveExp: {"exp", lang.FaceExp}, look.CurveExpInverse: {"expInverse", lang.FaceExpInverse},
	look.CurvePixels: {"pixels", lang.FacePixels}, look.CurveDots: {"dots", lang.FaceDots}, look.CurveStripes: {"stripes", lang.FaceStripes},
	look.CurveTorn: {"torn", lang.FaceTorn},
}

func faceEffect(f look.Face) menus.Own {
	var of []menus.Own
	for c, e := range faceEffects {
		of = append(of, faceOne(e.key, lang.T(e.name), f.Curve == c, func(f *look.Face) { f.Curve = c }))
	}
	return faceChoice("curve", lang.FaceCurve, of)
}
