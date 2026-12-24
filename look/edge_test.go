package look

import (
	"math"
	"slices"
	"testing"
	"time"
)

// Every form: the middle shown, the picture's corner cut, nothing but a
// rectangle reaching it, as large as the picture holds.
func TestForms(t *testing.T) {
	const w, h = 160, 120
	for _, form := range Forms {
		for _, round := range []int{0, 50, 100} {
			for points := MinPoints; points <= MaxPoints; points++ {
				e := Edge{Form: form, Points: points, Deep: 60}
				if a := e.Alpha(w/2, h/2, w, h, round); a != 1 {
					t.Errorf("%s of %d, round %d: its middle %v", form, points, round, a)
				}
				if e.On() && e.Alpha(1, 1, w, h, round) != 0 {
					t.Errorf("%s of %d, round %d: the corner is not cut", form, points, round)
				}
				o, most := e.outline(w, h, round, 0), math.Inf(-1)
				for x := range w {
					most = max(most, o.depth(float64(x)+.5, 0.5))
				}
				if most < -2.5 || e.On() && most > 2.5 {
					t.Errorf("%s of %d, round %d: its top is %v from the picture's", form, points, round, -most)
				}
			}
		}
	}
}

// Every effect: the middle whole, the edge gone, the same each time; it
// moves only as a Move has it (no motion of its own).
func TestEffects(t *testing.T) {
	const w, h = 100, 100
	for c := range curves {
		e := Edge{Form: FormOval, Fade: 60, Curve: c, Grain: 30, Scatter: 50, Force: 50}
		a, b, moved := make([]byte, w*h*4), make([]byte, w*h*4), make([]byte, w*h*4)
		e.Mask(a, w, h, 100, 0)
		e.Mask(b, w, h, 100, 0)
		e.Mask(moved, w, h, 100, 1.7)
		if string(a) != string(b) {
			t.Errorf("effect %d is another each time", c)
		}
		if string(a) != string(moved) {
			t.Errorf("effect %d moves of itself", c)
		}
		if mid := a[(50*w+50)*4]; mid != 255 || a[3] != 0 {
			t.Errorf("effect %d: the middle %d, the corner %d", c, mid, a[3])
		}
	}
}

// A crumbled and a torn edge go in steps, not there or not.
func TestEdgeSteps(t *testing.T) {
	const w, h = 200, 200
	for _, c := range []int{CurvePixels, CurveTorn} {
		pix := make([]byte, w*h*4)
		Edge{Form: FormOval, Fade: 60, Curve: c, Grain: 20, Scatter: 100}.Mask(pix, w, h, 100, 0)
		n := map[byte]int{}
		for i := 3; i < len(pix); i += 4 {
			n[pix[i]]++
		}
		for _, a := range []byte{64, 128, 191} {
			if n[a] < w*h/200 {
				t.Errorf("effect %d: only %d pixels are %d", c, n[a], a)
			}
		}
	}
}

// What another form or effect has does not change the edge; its key is it.
func TestEdgeKey(t *testing.T) {
	defer KeepFace("")
	KeepFace("")
	if k := PictureEdge().Key(); k != "" {
		t.Fatalf("none chosen: %q", k)
	}
	f := FaceNow()
	SetFace(f)
	if PictureEdge().On() {
		t.Fatal("a square with sharp edges needs no mask")
	}
	f.Form, f.Fade, f.Curve = FormStar, 40, CurvePixels
	SetFace(f)
	e := PictureEdge()
	if e.Points != f.Points || e.Grain != f.Grain || EdgeOf(e.Key()) != e {
		t.Fatalf("%+v of %+v, its key %s", e, f, e.Key())
	}
	f.Form, f.Curve = FormHeart, CurveExp
	SetFace(f)
	if e := PictureEdge(); e != (Edge{Form: FormHeart, Fade: 40, Curve: CurveExp}) {
		t.Fatalf("a heart: %+v", e)
	}
}

// The neon: brightest on the outline, dark at the picture's own edge.
func TestGlow(t *testing.T) {
	const w, h, m = 140, 140, 20
	pix := make([]byte, w*h*4)
	Edge{Form: FormOval}.Glow(pix, w, h, m, 100, 120, 80, 0)
	at := func(x, y int) []byte { return pix[(y*w+x)*4:][:4] }
	line, mid := at(m, h/2), at(w/2, h/2)
	if line[3] < 160 || mid[3] > 20 || at(0, h/2)[3] > 10 || line[1] < line[0] {
		t.Fatalf("the line %v, the middle %v, the side %v", line, mid, at(0, h/2))
	}
}

// A white point comes apart: its red to the left, its blue to the right, its
// green where it was; at the sides the last pixel goes on, no row takes from
// another.
func TestSplit(t *testing.T) {
	const w = 7
	pix := make([]byte, w*2*4)
	for i := 3; i < len(pix); i += 4 {
		pix[i] = 255
	}
	copy(pix[3*4:], []byte{255, 255, 255, 255})
	copy(pix[w*4:], []byte{255, 255, 255, 255}) // the next row's first
	Split(pix, w, 2, 2, 0)
	for x, want := range map[int][4]byte{0: {0, 0, 0, 255}, 1: {255, 0, 0, 255}, 3: {0, 255, 0, 255}, 5: {0, 0, 255, 255}, 6: {0, 0, 0, 255}, w: {0, 255, 255, 255}, w + 2: {0, 0, 255, 255}} {
		if got := [4]byte(pix[x*4:][:4]); got != want {
			t.Errorf("at %d: %v, want %v", x, got, want)
		}
	}
	was := slices.Clone(pix)
	if Split(pix, w, 2, 0, 0); !slices.Equal(pix, was) {
		t.Error("moved by nothing: changed")
	}
}

// Whatever the hue, the three lights together are the picture's own colours.
func TestSplitColours(t *testing.T) {
	for hue := 0; hue <= 360; hue += 10 {
		c := SplitColours(hue)
		for k := range 3 {
			if all := c[0][k] + c[1][k] + c[2][k]; all < 0.999 || all > 1.001 {
				t.Errorf("hue %d: %v of colour %d", hue, all, k)
			}
		}
		grey := []byte{200, 100, 50, 255, 200, 100, 50, 255, 200, 100, 50, 255}
		was := slices.Clone(grey)
		if Split(grey, 3, 1, 1, hue); !slices.Equal(grey, was) {
			t.Errorf("hue %d: a plain picture became %v", hue, grey[:4])
		}
	}
	seen := map[[3][3]float64]bool{}
	for hue := 0; hue < 360; hue += SplitTurn {
		c := SplitColours(hue)
		seen[c] = true
		for i, light := range c {
			if slices.Max(light[:]) != 1 || light[0]+light[1]+light[2] != 1 {
				t.Errorf("hue %d: light %d is %v, not one colour whole", hue, i, light)
			}
		}
	}
	if len(seen) != 6 {
		t.Errorf("%d sets of colours, want 6", len(seen))
	}
}

// A large picture's effects: what does nothing is left out, the colours
// move with the picture's size, what stands still has no time.
func TestShine(t *testing.T) {
	defer KeepFace("")
	KeepFace("")
	if s := PictureShine(); s != (Shine{}) {
		t.Fatalf("no shape chosen: %+v", s)
	}
	SetFace(Face{Form: FormSquare, SplitHue: 120, Hue: 200, Motion: 50})
	if s := PictureShine(); s != (Shine{}) {
		t.Fatalf("nothing on: %+v", s)
	}
	SetFace(Face{Form: FormSquare, Split: 100, SplitHue: 120, Neon: 40, Hue: 200, Motion: 50})
	s := PictureShine()
	if s != (Shine{Split: 100, SplitHue: 120, Neon: 40, Hue: 200, Motion: 50}) {
		t.Fatalf("all on: %+v", s)
	}
	SetFace(Face{Form: FormSquare, Noise: true})
	if n := PictureShine(); n != (Shine{Noise: true}) {
		t.Errorf("in blue noise: %+v", n)
	}
	if s.By(240) != SplitMost || s.By(480) != 2*SplitMost || s.By(1) != 1 || (Shine{}).By(480) != 0 {
		t.Errorf("moved by %d of 240, %d of 480", s.By(240), s.By(480))
	}
	now := time.Now()
	if (Shine{}).At(now) != 0 || s.At(now) <= 0 || s.At(now.Add(time.Second)) <= s.At(now) {
		t.Error("the motion's time")
	}
}

// An effect's grains are as large on every form.
func TestGrainOfForms(t *testing.T) {
	KeepFace("")
	defer KeepFace("")
	first := 0.0
	for _, form := range Forms {
		SetFace(Face{Form: form, Points: 5, Deep: 50, Fade: 50, Curve: CurveDots, Grain: 30})
		ratio, round := FaceShape(1, 100)
		w, h := FaceIn(240, ratio)
		if g := PictureEdge().outline(w, h, round, 0).grain; first == 0 {
			first = g
		} else if math.Abs(g-first) > 0.01 {
			t.Errorf("%s: a grain of %.1f, not %.1f", form, g, first)
		}
	}
}

// Each Move moves the mask and the neon its own way (a glitch the mask
// alone): at the same moment no two alike, each different a moment later;
// still (at 0), all the same.
func TestMoves(t *testing.T) {
	const w, h = 64, 64
	mask := func(e Edge, at float64) string {
		pix := make([]byte, w*h*4)
		e.Mask(pix, w, h, 0, at)
		return string(pix)
	}
	glow := func(e Edge, at float64) string {
		pix := make([]byte, (w+16)*(h+16)*4)
		e.Glow(pix, w+16, h+16, 8, 0, 190, 60, at)
		return string(pix)
	}
	for i, draw := range []func(Edge, float64) string{mask, glow} {
		seen := map[string]string{}
		still := draw(Edge{Form: FormOval, Fade: 30}, 0)
		for _, m := range Moves {
			if i == 1 && m == MoveGlitch { // inside the form alone: the neon stands
				continue
			}
			e := Edge{Form: FormOval, Fade: 30, Move: m, Force: 50}
			if draw(e, 0) != still {
				t.Errorf("%s: moves while still", m)
			}
			// a few moments: glitch and flicker stand still between their jerks
			var at1, at2 string
			for i := 1; i <= 40 && at1 == at2; i++ {
				at1, at2 = draw(e, 0.37), draw(e, 0.37+float64(i)*0.29)
			}
			if at1 == at2 {
				t.Errorf("%s: does not move", m)
			}
			if was, ok := seen[at2]; ok {
				t.Errorf("%s moves as %s", m, was)
			}
			seen[at2] = m
		}
	}
}

// The kind is the edge's only while it moves: still, the mask is the same
// whatever kind is chosen (kept, not drawn again).
func TestMoveOnlyMoving(t *testing.T) {
	KeepFace("")
	defer KeepFace("")
	SetFace(Face{Form: FormOval, Fade: 30, Move: MoveBand})
	if e := PictureEdge(); e.Move != "" {
		t.Fatalf("still, yet %q", e.Move)
	}
	SetFace(Face{Form: FormOval, Fade: 30, Move: MoveBand, Motion: 40})
	if e := PictureEdge(); e.Move != MoveBand {
		t.Fatalf("moving: %q", e.Move)
	}
	SetFace(Face{Form: FormOval, Fade: 30, Move: "nonsense"})
	if f := FaceChosen(); f.Move != MoveBand {
		t.Fatalf("an unknown kind: %q", f.Move)
	}
}

// A glitch's rows jerk aside inside the form alone: nowhere is the mask more
// opaque than it stands still.
func TestGlitchInside(t *testing.T) {
	const w, h = 96, 64
	still := make([]byte, w*h*4)
	Edge{Form: FormStar, Points: 5, Deep: 50, Fade: 20}.Mask(still, w, h, 0, 0)
	moved := false
	for i := 1; i <= 60; i++ {
		pix := make([]byte, w*h*4)
		Edge{Form: FormStar, Points: 5, Deep: 50, Fade: 20, Move: MoveGlitch, Force: 50}.Mask(pix, w, h, 0, float64(i)*0.27)
		for j := 3; j < len(pix); j += 4 {
			if pix[j] > still[j] {
				t.Fatalf("at %d: out of the form at %d", i, j/4)
			}
			moved = moved || pix[j] != still[j]
		}
	}
	if !moved {
		t.Fatal("never jerked")
	}
}

// Force is how strongly the edge moves: 0 not at all (the mask as it stands
// still), more and it moves further.
func TestMoveForce(t *testing.T) {
	const w, h = 64, 64
	mask := func(e Edge) []byte {
		pix := make([]byte, w*h*4)
		e.Mask(pix, w, h, 0, 1.7)
		return pix
	}
	still := make([]byte, w*h*4)
	Edge{Form: FormOval, Fade: 30}.Mask(still, w, h, 0, 0)
	off := func(p []byte) (n int) {
		for i := 3; i < len(p); i += 4 {
			n += max(int(p[i]), int(still[i])) - min(int(p[i]), int(still[i]))
		}
		return n
	}
	for _, m := range []string{MoveBand} {
		none, weak, strong := off(mask(Edge{Form: FormOval, Fade: 30, Move: m})), off(mask(Edge{Form: FormOval, Fade: 30, Move: m, Force: 30})), off(mask(Edge{Form: FormOval, Fade: 30, Move: m, Force: 90}))
		if none != 0 || weak == 0 || strong <= weak {
			t.Errorf("%s: force 0 moved %d, 30 %d, 90 %d", m, none, weak, strong)
		}
	}
}
