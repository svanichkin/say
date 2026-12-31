package model

import (
	"runtime"
	"strconv"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
)

// OfferFaces puts the shape people are shown in into the menu (FaceItems),
// and has what is chosen for one of them alone kept on their card.
func OfferFaces() {
	look.People(menus.PersonLook, menus.SetPersonLook)
	menus.SetAppearance(FaceItems)
	menus.ShareAppearance(look.FacePreference())
}

// FaceItems are the shape people are shown in (look.Face) in Settings →
// Внешность (menus.SetAppearance), our camera over them in it and in each
// of its groups as it is chosen: Форма (the form, with what that form
// has), Прозрачность (how wide its edge goes into transparency, 0: sharp,
// with how and what that has), Сдвиг (the picture's colours moved apart),
// Обводка (its neon), Движение (how they move, and how fast) and Голубой
// шум (the picture and the video in black and white points, and how large). What does
// nothing as it is chosen is not there. who: a contact's own, on their card,
// what is not chosen there as in the settings; the last one takes theirs off.
func FaceItems(who string) []menus.Own {
	p := person(who)
	items := []menus.Own{
		p.group("shape", lang.FaceForm, p.shape),
		p.group("fade", lang.FaceCurve, p.fade),
		p.group("shift", lang.FaceShift, p.shift),
		p.group("outline", lang.FaceOutline, p.outline),
	}
	if runtime.GOOS != "plan9" { // no GPU there: still
		items = append(items, p.group("motion", lang.FaceMotion, p.motion))
	}
	items = append(items, p.group("noise", lang.FaceNoise, p.noise))
	if look.HasOwnFace(who) {
		items = append(items, menus.Own{Key: "asAll", Text: lang.T(lang.FaceAsAll), Apart: true, Do: func() { look.ForgetFace(who) }})
	}
	return items
}

// noise is Голубой шум: on or not, and its points' size.
func (p person) noise(f look.Face) []menus.Own {
	items := []menus.Own{{Key: "noiseOn", Text: lang.T(lang.FaceNoise), Toggle: true, On: f.Noise,
		Do: func() { p.set(func(now *look.Face) { now.Noise = !f.Noise }) }}}
	if f.Noise {
		size := p.slide("noiseSize", lang.FaceGrain, func(f *look.Face) *int { return &f.NoiseSize })
		size.Slide.Step = look.NoiseStep
		items = append(items, size)
	}
	return items
}

// person is whose shape is chosen: a contact's UID ("": everyone's).
type person string

// group is a group of the face's settings, opening its own column.
func (p person) group(key string, name lang.Key, items func(f look.Face) []menus.Own) menus.Own {
	return menus.Own{Key: key, Text: lang.T(name), Open: func() []menus.Own { return items(look.FaceChosenOf(string(p))) }}
}

// shape is Форма: the form and what that form has.
func (p person) shape(f look.Face) []menus.Own {
	items := []menus.Own{p.form(f)}
	if look.Pointed(f.Form) {
		items = append(items, p.points(f),
			p.slide("deep", lang.FaceDeep, func(f *look.Face) *int { return &f.Deep }))
	}
	if look.Rounds(f.Form) {
		items = append(items, p.slide("round", lang.FaceRound, func(f *look.Face) *int { return &f.Round }))
	}
	return items
}

// fade is Прозрачность: the edge's width, how it goes, its grains.
func (p person) fade(f look.Face) []menus.Own {
	items := []menus.Own{p.slide("fade", lang.FaceFade, func(f *look.Face) *int { return &f.Fade })}
	if f.Fade > 0 {
		items = append(items, p.effect(f))
		if look.Grained(f.Curve) {
			items = append(items, p.slide("grain", lang.FaceGrain, func(f *look.Face) *int { return &f.Grain }))
		}
		if look.Scattered(f.Curve) {
			items = append(items, p.slide("scatter", lang.FaceScatter, func(f *look.Face) *int { return &f.Scatter }))
		}
	}
	return items
}

// shift is Сдвиг: how far the colours move apart, and which.
func (p person) shift(f look.Face) []menus.Own {
	items := []menus.Own{p.slide("split", lang.FaceStrength, func(f *look.Face) *int { return &f.Split })}
	if f.Split > 0 {
		colours := p.hue("splitHue", lang.FaceColour, func(f *look.Face) *int { return &f.SplitHue })
		colours.Slide.Max, colours.Slide.Step = 360-look.SplitTurn, look.SplitTurn
		items = append(items, colours)
	}
	return items
}

// outline is Обводка: the neon and its colour.
func (p person) outline(f look.Face) []menus.Own {
	items := []menus.Own{p.slide("neon", lang.FaceNeon, func(f *look.Face) *int { return &f.Neon })}
	if f.Neon > 0 {
		items = append(items, p.hue("hue", lang.FaceColour, func(f *look.Face) *int { return &f.Hue }))
	}
	return items
}

// motion is Движение: how the edge and the neon move (look.Moves), how
// fast (0: still) and how strongly.
func (p person) motion(f look.Face) []menus.Own {
	var of []menus.Own
	for _, m := range look.Moves {
		of = append(of, p.one(m, lang.T(faceMoves[m]), f.Move == m, func(f *look.Face) { f.Move = m }))
	}
	return []menus.Own{faceChoice("move", lang.FaceMove, of),
		p.slide("motion", lang.FaceSpeed, func(f *look.Face) *int { return &f.Motion }),
		p.slide("force", lang.FaceStrength, func(f *look.Face) *int { return &f.Force })}
}

var faceMoves = map[string]lang.Key{
	look.MoveBand: lang.FaceBand, look.MoveGlitch: lang.FaceGlitch,
}

// set changes the face chosen.
func (p person) set(change func(f *look.Face)) { look.ChangeFace(string(p), change) }

// slide is a slider of 0 to 100 of the face's number of gives.
func (p person) slide(key string, name lang.Key, of func(f *look.Face) *int) menus.Own {
	f := look.FaceChosenOf(string(p))
	return menus.Own{Key: key, Text: lang.T(name), Slide: &menus.Slide{Value: *of(&f), Max: 100, Step: 5, Suffix: "%", Set: func(v int) {
		p.set(func(f *look.Face) { *of(f) = v })
	}}}
}

// hue is a slider of a hue, in degrees.
func (p person) hue(key string, name lang.Key, of func(f *look.Face) *int) menus.Own {
	it := p.slide(key, name, of)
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

// one is one of a choice: shown while the cursor is on it, chosen as it is done.
func (p person) one(key, text string, on bool, change func(f *look.Face)) menus.Own {
	with := func() look.Face {
		f := look.FaceChosenOf(string(p))
		change(&f)
		return f
	}
	return menus.Own{Key: key, Text: text, Tick: on, Start: on, Do: func() { p.set(change) },
		Hover: func() { look.TryFaceOf(string(p), with()) }, Unhover: func() { look.EndTryOf(string(p), with()) }}
}

var faceForms = map[string]lang.Key{
	look.FormSquare: lang.FaceSquare, look.FormWide: lang.FaceWide, look.FormTall: lang.FaceTall,
	look.FormOval: lang.FaceOval, look.FormOvalTall: lang.FaceOvalTall, look.FormTriangle: lang.FaceTriangle,
	look.FormHexagon: lang.FaceHexagon, look.FormStar: lang.FaceStar, look.FormFlower: lang.FaceFlower,
	look.FormHeart: lang.FaceHeart,
}

func (p person) form(f look.Face) menus.Own {
	var of []menus.Own
	for _, form := range look.Forms {
		of = append(of, p.one(form, lang.T(faceForms[form]), f.Form == form, func(f *look.Face) { f.Form = form }))
	}
	return faceChoice("form", lang.Face, of)
}

func (p person) points(f look.Face) menus.Own {
	var of []menus.Own
	for n := look.MinPoints; n <= look.MaxPoints; n++ {
		of = append(of, p.one(strconv.Itoa(n), strconv.Itoa(n), f.Points == n, func(f *look.Face) { f.Points = n }))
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

func (p person) effect(f look.Face) menus.Own {
	var of []menus.Own
	for c, e := range faceEffects {
		of = append(of, p.one(e.key, lang.T(e.name), f.Curve == c, func(f *look.Face) { f.Curve = c }))
	}
	return faceChoice("curve", lang.FaceCurve, of)
}
