package look

import "time"

// Shine is what a large picture has besides its shape's edge: in blue noise
// (its points so many pixels large, 0: not in it; Noised: before the rest; the small ones too), its colours
// moved apart (Split of 100; by which hue), its outline as a neon tube (of
// 100 bright; its hue), and how fast its edge and its neon move. It travels
// with a picture as its Edge does.
type Shine struct {
	Split, SplitHue, Neon, Hue, Motion int
	Noise                              int
}

// PictureShine is the one shown; what does nothing is left out.
func PictureShine() Shine { return FaceNow().Shine() }

// Shine is PictureShine of f.
func (f Face) Shine() (s Shine) {
	if !f.Chosen {
		return s
	}
	if f.Noise {
		s.Noise = 1 + (f.NoiseSize+NoiseStep/2)/NoiseStep
	}
	if f.Split > 0 {
		s.Split, s.SplitHue = f.Split, f.SplitHue
	}
	if f.Neon > 0 {
		s.Neon, s.Hue = f.Neon, f.Hue
	}
	if f.Neon > 0 || f.Fade > 0 {
		s.Motion = f.Motion
	}
	return s
}

// splitSide is the side of a picture, in points, SplitMost is meant for.
const splitSide = 240

// By is how far the colours of a picture w pixels wide are moved, each way.
func (s Shine) By(w int) int {
	if s.Split == 0 {
		return 0
	}
	return max(1, (s.Split*SplitMost*w+50*splitSide)/(100*splitSide))
}

var shineBegan = time.Now()

// shineEvery is how often what moves is drawn anew.
const shineEvery = time.Second / 12

// At is where the motion is now (Edge's at; 0: it stands still).
func (s Shine) At(now time.Time) float64 {
	if s.Motion == 0 {
		return 0
	}
	return max(0.001, now.Sub(shineBegan).Truncate(shineEvery).Seconds()*float64(s.Motion)/40)
}
