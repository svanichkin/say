package look

import (
	"encoding/json"
	"github.com/svanichkin/saycore/prefs"
	"log"
	"os"
	"slices"
	"sync"
	"time"
)

// Face is the shape people are shown in, chosen in the settings: their
// pictures wherever one is drawn, and the camera's views. Chosen false (it
// was never set): each place keeps the shape of its own.
type Face struct {
	Chosen bool   `json:"chosen"`
	Form   string `json:"form"`   // FormSquare and the rest
	Round  int    `json:"round"`  // how round its corners are, 0 to 100: half its shorter side (a square: a circle)
	Points int    `json:"points"` // a star's points, a flower's petals
	Deep   int    `json:"deep"`   // how deep between them, 0 to 100
	// Its edge going into transparency: over Fade of 100 of the way from the
	// edge to the middle (0: sharp), as Curve goes (CurveLinear and the
	// rest); its grains' size and how scattered they are, 0 to 100.
	Fade    int `json:"fade"`
	Curve   int `json:"curve"`
	Grain   int `json:"grain"`
	Scatter int `json:"scatter"`
	// The picture's colours moved apart, to the left and
	// to the right (0: not, to 100: SplitMost points), which ones by a hue
	// in degrees (SplitColours, by SplitTurn); the outline as a neon tube (0: none, to 100) of a
	// hue in degrees; how fast the edge and the neon move (0: still, to 100).
	Split    int `json:"split"`
	SplitHue int `json:"splitHue"`
	Neon     int `json:"neon"`
	Hue      int `json:"hue"`
	Motion   int `json:"motion"`
	// How they move (MoveBand, MoveGlitch), and how strongly (0: not at
	// all, 50: as they always moved, to 100).
	Move  string `json:"move"`
	Force int    `json:"force"`
	// In black and white points, the video too (Noised), and how large they
	// are, 0 to 100 (NoiseStep).
	Noise     bool `json:"noise"`
	NoiseSize int  `json:"noiseSize"`
}

// SplitMost is how far, in points, a picture's colours move at most.
const SplitMost = 12

// MinPoints and MaxPoints are how many points a star can have.
const (
	MinPoints = 3
	MaxPoints = 12
)

// faceFirst is what the settings start from.
var faceFirst = Face{Form: FormSquare, Points: 5, Deep: 50, Curve: CurveLinear, Grain: 30, Scatter: 60, Hue: 190, Move: MoveBand, Force: 50, NoiseSize: NoiseStep}

// fit brings f into its bounds.
func (f Face) fit() Face {
	if !slices.Contains(Forms, f.Form) {
		f.Form = FormSquare
	}
	for _, v := range []*int{&f.Round, &f.Deep, &f.Fade, &f.Grain, &f.Scatter, &f.Split, &f.Neon, &f.Motion, &f.Force, &f.NoiseSize} {
		*v = min(max(0, *v), 100)
	}
	f.Points = min(max(MinPoints, f.Points), MaxPoints)
	f.Hue = min(max(0, f.Hue), 360)
	f.SplitHue = (min(max(0, f.SplitHue), 360) + SplitTurn/2) / SplitTurn * SplitTurn % 360
	if f.Curve < 0 || f.Curve >= curves {
		f.Curve = CurveLinear
	}
	if !slices.Contains(Moves, f.Move) {
		f.Move = MoveBand // none, or one no longer offered (flow, pulse, flicker)
	}
	return f
}

// faceOf reads a shape kept; one of before the forms told a rectangle by
// wide, and an edge's fading switched off by soft.
func faceOf(data []byte) (Face, error) {
	kept := struct {
		Face
		Wide bool  `json:"wide"`
		Soft *bool `json:"soft"`
	}{Face: faceFirst}
	kept.Form = ""
	if err := json.Unmarshal(data, &kept); err != nil {
		return faceFirst, err
	}
	if kept.Form == "" {
		if kept.Wide {
			kept.Form = FormWide
		}
		if kept.Soft == nil || !*kept.Soft {
			kept.Fade = 0
		}
	}
	return kept.fit(), nil
}

var face struct {
	sync.Mutex
	at    time.Time
	f     Face
	tried *Face  // shown in f's place (TryFace; nil: none), of
	of    string // this person ("": the one of all)
	path  string
}

func init() { face.f = faceFirst }

// KeepFace reads the shape kept in path, and keeps it there from now on
// ("": nowhere).
func KeepFace(path string) {
	face.Lock()
	defer face.Unlock()
	face.at = time.Time{}
	face.path, face.f, face.tried = path, faceFirst, nil
	if data, err := os.ReadFile(path); err == nil {
		if f, err := faceOf(data); err == nil {
			face.f = f
			if info, err := os.Stat(path); err == nil && f.Chosen {
				face.at = info.ModTime()
			}
		}
	}
}

// FaceNow is the shape shown: the one tried, else the one chosen.
func FaceNow() Face {
	face.Lock()
	defer face.Unlock()
	if face.tried != nil && face.of == "" {
		return *face.tried
	}
	return face.f
}

// FaceChosen is the shape chosen, whatever is tried.
func FaceChosen() Face {
	face.Lock()
	defer face.Unlock()
	return face.f
}

// TryFace shows f without choosing it (the cursor on it in a menu), until
// EndTry of it, another tried or one chosen.
func TryFace(f Face) { TryFaceOf("", f) }

// EndTry shows the shape chosen again, if f is the one tried.
func EndTry(f Face) { EndTryOf("", f) }

// SetFace chooses the shape.
func SetFace(f Face) {
	prefs.Lock.Lock()
	defer prefs.Lock.Unlock()
	f = f.fit()
	f.Chosen = true
	if err := saveFace(f, time.Now()); err != nil {
		log.Printf("[look] the face's shape: %v", err)
		return
	}
	prefs.Changed()
}

func saveFace(f Face, at time.Time) error {
	face.Lock()
	defer face.Unlock()
	if face.path != "" {
		data, _ := json.Marshal(f)
		tmp := face.path + ".tmp"
		if err := os.WriteFile(tmp, data, 0644); err != nil {
			return err
		}
		if err := os.Chtimes(tmp, at, at); err != nil {
			return err
		}
		if err := os.Rename(tmp, face.path); err != nil {
			return err
		}
	}
	face.f, face.tried, face.at = f, nil, at
	return nil
}

func FacePreference() prefs.Group {
	return prefs.Group{Read: func() ([]byte, time.Time, error) {
		face.Lock()
		defer face.Unlock()
		data, err := json.Marshal(face.f)
		return data, face.at, err
	}, Apply: func(data []byte, at time.Time) error {
		var f Face
		if json.Unmarshal(data, &f) != nil || !f.Chosen || f.fit() != f {
			return os.ErrInvalid
		}
		return saveFace(f, at)
	}}
}

// FaceShape is the shape a person is shown in: its width to its height, and
// how round its corners are (0 to 100). own and ownRound are the place's,
// until one is chosen.
func FaceShape(own float64, ownRound int) (ratio float64, round int) {
	return FaceNow().Shape(own, ownRound)
}

// Shape is FaceShape of f.
func (f Face) Shape(own float64, ownRound int) (ratio float64, round int) {
	if !f.Chosen {
		return own, ownRound
	}
	round = f.Round
	if !Rounds(f.Form) {
		round = 100 // all round: what is drawn round it bends as far
	}
	switch f.Form {
	case FormWide, FormOval:
		return Golden, round
	case FormTall, FormOvalTall:
		return 1 / Golden, round
	}
	return 1, round
}

// FaceIn is how large a picture of ratio (its width to its height) is in a
// square side wide: none of the shapes goes past it, across or down.
func FaceIn(side, ratio float64) (w, h float64) {
	if ratio < 1 {
		return side * ratio, side
	}
	return side, side / ratio
}
