package ghost

import (
	"bytes"
	"image/color"
	"math"
	"math/rand"
	"path/filepath"
	"testing"
	"time"

	"github.com/svanichkin/say/face"
)

const eyesW, eyesH = 160, 120

// faceAt is a face whose eyes' middle is at x, y.
func faceAt(x, y float64) face.Face {
	return face.Face{X: x - 20, Y: y - 15, W: 40, H: 40, Score: 0.9, Eyes: [2][2]float64{{x - 9, y}, {x + 9, y}}}
}

// eyesOf runs frames of noise with the faces given for each; what came of
// the last one and the last one itself.
func eyesOf(t *testing.T, e *Eyes, start time.Duration, frames ...[]face.Face) (shown bool, out, in []byte) {
	t.Helper()
	k := 0
	e.find = func([]byte, int, int) []face.Face { return frames[k] }
	for k = range frames {
		in = make([]byte, 3*eyesW*eyesH)
		for i := range in {
			in[i] = byte(20 + rand.Intn(200)) // never black
		}
		was := append([]byte(nil), in...)
		out, shown = e.Frame(in, eyesW, eyesH, start+time.Duration(k)*time.Second/30)
		if !bytes.Equal(in, was) {
			t.Fatal("the camera's frame changed")
		}
	}
	return shown, out, in
}

func covered(p []byte, x, y int) bool {
	q := p[3*(y*eyesW+x):]
	return q[0] == 0 && q[1] == 128 && q[2] == 128
}

func TestEyesCovered(t *testing.T) {
	two := []face.Face{faceAt(40, 50), faceAt(120, 60)}
	shown, out, in := eyesOf(t, NewEyes(), 0, two, two)
	if !shown {
		t.Fatal("not shown")
	}
	for _, p := range [][2]int{{31, 50}, {49, 50}, {111, 60}, {129, 60}} {
		if !covered(out, p[0], p[1]) {
			t.Fatal("an eye not covered", p)
		}
	}
	if i := 3 * (110*eyesW + 80); out[i] != in[i] {
		t.Fatal("the rest is not the frame")
	}
}

// Nothing before the first face; one frame's find is not enough; a weak one
// is none.
func TestEyesNoneYet(t *testing.T) {
	e := NewEyes()
	weak := faceAt(80, 60)
	weak.Score = 0.6
	for _, f := range [][][]face.Face{{nil}, {nil, {faceAt(80, 60)}}, {nil, {weak}, {weak}, {weak}}} {
		shown, out, _ := eyesOf(t, e, 0, f...)
		if shown {
			t.Fatal("shown")
		}
		for i := 0; i < len(out); i += 3 {
			if !covered(out, i/3%eyesW, i/3/eyesW) {
				t.Fatal("not black")
			}
		}
		e = NewEyes()
	}
}

// The eyes lost: only pixels of the last covered frame, glitched, the same
// for a while, another later; found again: the frame itself.
func TestEyesLost(t *testing.T) {
	f := []face.Face{faceAt(80, 60)}
	e := NewEyes()
	_, good, _ := eyesOf(t, e, 0, f, f, f)
	have := map[[3]byte]bool{}
	for i := 0; i < len(good); i += 3 {
		have[[3]byte{good[i], 0, 0}] = true // the brightness is only moved
	}
	shown, a, _ := eyesOf(t, e, time.Second, nil)
	if shown || bytes.Equal(a, good) {
		t.Fatal("no glitch")
	}
	for i := 0; i < len(a); i += 3 {
		if !have[[3]byte{a[i], 0, 0}] {
			t.Fatal("a pixel of no covered frame")
		}
	}
	_, b, _ := eyesOf(t, e, time.Second+glitchStep/2, nil)
	_, c, _ := eyesOf(t, e, time.Second+2*glitchStep, nil)
	if !bytes.Equal(a, b) || bytes.Equal(a, c) {
		t.Fatal("the glitch's time")
	}
	if shown, _, _ = eyesOf(t, e, 2*time.Second, f, f); !shown {
		t.Fatal("not shown again")
	}
}

// One of two people lost: the frame waits for them, and goes on after a
// while; a person who moved in one leap is not waited for.
func TestEyesPeople(t *testing.T) {
	a, b := faceAt(40, 50), faceAt(120, 60)
	both := make([][]face.Face, 12)
	for i := range both {
		both[i] = []face.Face{a, b}
	}
	e := NewEyes()
	eyesOf(t, e, 0, both...)
	if shown, _, _ := eyesOf(t, e, time.Second, []face.Face{a}); shown {
		t.Fatal("one lost, shown")
	}
	if shown, _, _ := eyesOf(t, e, 3*time.Second, []face.Face{a}); !shown {
		t.Fatal("still waits")
	}
	one := make([][]face.Face, 12)
	for i := range one {
		one[i] = []face.Face{a}
	}
	e = NewEyes()
	eyesOf(t, e, 0, one...)
	if shown, _, _ := eyesOf(t, e, time.Second, []face.Face{b}); shown {
		t.Fatal("a leap believed at once")
	}
	if shown, _, _ := eyesOf(t, e, 2*time.Second, []face.Face{b}); !shown {
		t.Fatal("a leap not believed")
	}
}

// The glitch on frames of any size.
func TestEyesSmall(t *testing.T) {
	for _, s := range [][2]int{{1, 1}, {2, 3}, {7, 5}, {352, 288}} {
		e := NewEyes()
		e.find = func([]byte, int, int) []face.Face { return nil }
		e.w, e.h = s[0], s[1]
		e.last = make([]byte, 3*s[0]*s[1])
		for i := range 50 {
			if out, _ := e.Frame(make([]byte, 3*s[0]*s[1]), s[0], s[1], time.Duration(i)*time.Second); len(out) != 3*s[0]*s[1] {
				t.Fatal("size")
			}
		}
	}
}

// The face in place of the eyes, and the fills; a choice not known is not
// taken, and they are kept.
func TestEyesCoverFill(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ghost.json")
	if err := Load(path); err != nil {
		t.Fatal(err)
	}
	defer func() { store.s.Cover, store.s.Fill = CoverEyes, FillBlack; store.path = "" }()
	if Cover() != CoverEyes || Fill() != FillBlack {
		t.Fatal("the defaults", Cover(), Fill())
	}
	SetCover("hands")
	SetFill("gold")
	if Cover() != CoverEyes || Fill() != FillBlack {
		t.Fatal("not known, taken")
	}
	f := []face.Face{faceAt(80, 60)}
	_, out, _ := eyesOf(t, NewEyes(), 0, f, f)
	if !covered(out, 80, 60) || covered(out, 80, 80) {
		t.Fatal("eyes: the mouth covered too, or they are not")
	}
	SetCover(CoverFace)
	_, out, _ = eyesOf(t, NewEyes(), 0, f, f)
	for _, y := range []int{35, 60, 85} {
		if !covered(out, 80, y) {
			t.Fatal("face: not covered at", y)
		}
	}
	SetFill(FillAccent)
	e := NewEyes()
	e.Accent = [3]int{255, 0, 0}
	_, out, _ = eyesOf(t, e, 0, f, f)
	y, cb, cr := color.RGBToYCbCr(255, 0, 0)
	if q := out[3*(60*eyesW+80):]; q[0] != y || q[1] != cb || q[2] != cr {
		t.Fatal("not of the accent colour")
	}
	SetFill(FillNoise)
	e = NewEyes()
	if _, out, _ = eyesOf(t, e, 0, f, f); !covered(out, 80, 60) {
		t.Fatal("no noise given: not black")
	}
	made := 0
	e.Noise = func(w, h int) []byte {
		made++
		return bytes.Repeat([]byte{byte(100 + made)}, w*h)
	}
	_, out, _ = eyesOf(t, e, 0, f, f)
	if q := out[3*(60*eyesW+80):]; made != 1 || q[0] != 101 || q[1] != 128 || q[2] != 128 {
		t.Fatal("not the noise given", made, q[:3])
	}
	if eyesOf(t, e, 10*time.Second, f); made != 2 {
		t.Fatal("the noise stands still")
	}
	SetFill(FillMosaic)
	_, out, in := eyesOf(t, NewEyes(), 0, f, f)
	if bytes.Equal(out, in) {
		t.Fatal("nothing covered")
	}
	// rectangle's middle: only whole cubes of one colour (noise went in)
	colours := map[[3]byte]bool{}
	for y := 40; y < 80; y++ {
		for x := 65; x < 95; x++ {
			q := out[3*(y*eyesW+x):]
			colours[[3]byte{q[0], q[1], q[2]}] = true
		}
	}
	if len(colours) < 4 || len(colours) > 60 {
		t.Fatal("not cubes:", len(colours), "colours")
	}
	SetFill(FillNoise)
	if err := Load(path); err != nil || Cover() != CoverFace || Fill() != FillNoise {
		t.Fatal("not kept", err, Cover(), Fill())
	}
}

// Nothing moved: the faces are not looked for, for a few frames; something
// moved, or they are not known long enough: they are.
func TestEyesStill(t *testing.T) {
	e := NewEyes()
	looked := 0
	e.find = func([]byte, int, int) []face.Face { looked++; return []face.Face{faceAt(80, 60)} }
	in := make([]byte, 3*eyesW*eyesH)
	for i := range in {
		in[i] = 100
	}
	frame := func(at int) bool {
		_, shown := e.Frame(in, eyesW, eyesH, time.Duration(at)*time.Second/30)
		return shown
	}
	n := 0
	for ; n < eyesSteady; n++ {
		frame(n)
	}
	if looked != eyesSteady {
		t.Fatal("not looked for before they are known", looked)
	}
	looked = 0
	for range 2 * (stillMost + 1) {
		if !frame(n) {
			t.Fatal("not shown")
		}
		n++
	}
	if looked != 2 {
		t.Fatal("looked for", looked, "times")
	}
	for i := 0; i < 3*eyesW*8; i++ { // a row of cells brighter
		in[i] = 120
	}
	looked = 0
	frame(n)
	if looked != 1 {
		t.Fatal("moved, and not looked for")
	}
}

// Turned with the eyes: the rectangle lies along them, its corners of the
// level one open; off, or over the face, level. Kept.
func TestEyesTilt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ghost.json")
	if err := Load(path); err != nil {
		t.Fatal(err)
	}
	defer func() { store.s.Cover, store.s.Tilt = CoverEyes, false; store.path = "" }()
	tilted := faceAt(80, 60)
	tilted.Eyes = [2][2]float64{{69.6, 54}, {90.4, 66}} // 30 degrees (past eyesRollMost the face is covered)
	f := []face.Face{tilted}
	_, level, _ := eyesOf(t, NewEyes(), 0, f, f)
	SetTilt(true)
	_, out, _ := eyesOf(t, NewEyes(), 0, f, f)
	for _, p := range [][2]int{{70, 54}, {80, 60}, {90, 66}, {63, 50}, {97, 70}} {
		if !covered(out, p[0], p[1]) {
			t.Fatal("not covered along the eyes", p)
		}
	}
	for _, p := range [][2]int{{100, 49}, {60, 71}} {
		if !covered(level, p[0], p[1]) || covered(out, p[0], p[1]) {
			t.Fatal("the level one's corner", p)
		}
	}
	SetCover(CoverFace)
	_, out, _ = eyesOf(t, NewEyes(), 0, f, f)
	if !covered(out, 96, 46) {
		t.Fatal("the face's is not level")
	}
	SetCover(CoverEyes)
	if SetFill(FillMosaic); true {
		eyesOf(t, NewEyes(), 0, f, f)
		SetFill(FillBlack)
	}
	if err := Load(path); err != nil || !Tilt() {
		t.Fatal("not kept", err)
	}
	// A box round points, turned and back
	for _, a := range []float64{0, 0.3, -1.2, 3} {
		b := boxRound(a, [][2]float64{{10, 20}, {30, 5}})
		c := boxRound(a, b.corners())
		if math.Abs(b.X0-c.X0)+math.Abs(b.Y0-c.Y0)+math.Abs(b.X1-c.X1)+math.Abs(b.Y1-c.Y1) > 1e-9 {
			t.Fatal(a, b, c)
		}
	}
}

// A face found weakly, or with its eyes' points too close, too far apart or
// on a line leaning like a head on its side (the camera turned), may have
// them off the eyes: its whole box is covered; a face found well, only its
// eyes.
func TestEyesUntrusted(t *testing.T) {
	SetCover(CoverEyes)
	good := faceAt(80, 60)
	weak := good
	weak.Score = 0.75
	close := good
	close.Eyes = [2][2]float64{{78, 60}, {82, 60}}
	leaning := good
	leaning.Eyes = [2][2]float64{{75, 52}, {85, 68}}
	for name, f := range map[string]face.Face{"weak": weak, "close": close, "leaning": leaning} {
		shown, out, _ := eyesOf(t, NewEyes(), 0, []face.Face{f}, []face.Face{f})
		if !shown {
			t.Fatal(name, "not shown")
		}
		for _, p := range [][2]int{{62, 47}, {98, 47}, {62, 73}, {98, 73}} { // the box's corners, inside
			if !covered(out, p[0], p[1]) {
				t.Fatal(name, "the face not covered at", p)
			}
		}
	}
	if !eyesTrusted(good) {
		t.Fatal("a face found well not trusted")
	}
	_, out, _ := eyesOf(t, NewEyes(), 0, []face.Face{good}, []face.Face{good})
	if covered(out, 62, 73) {
		t.Fatal("a face found well covered whole")
	}
}

// A turned rectangle's mosaic has its cubes turned with it: the pixels of a
// cube in its axes are one colour, and a row across the rectangle changes
// colour at places that move from row to row.
func TestMosaicTurned(t *testing.T) {
	const w, h = 200, 160
	ycc := make([]byte, 3*w*h)
	for y := range h {
		for x := range w {
			ycc[3*(y*w+x)], ycc[3*(y*w+x)+1], ycc[3*(y*w+x)+2] = byte(x), byte(y), byte(x+y)
		}
	}
	a := 0.4
	c, s := math.Cos(a), math.Sin(a)
	cx, cy := 100.0, 80.0
	u, v := c*cx+s*cy, c*cy-s*cx
	r := Box{X0: u - 60, Y0: v - 30, X1: u + 60, Y1: v + 30, A: a}
	mosaic(ycc, w, h, r)
	cube := float64(max(1, int(math.Round(120/mosaicCubes/mosaicStep))) * mosaicStep)
	seen := map[[2]int][3]byte{}
	_, _, _, _, in := Box{X0: r.X0 + 1, Y0: r.Y0 + 1, X1: r.X1 - 1, Y1: r.Y1 - 1, A: a}.pixels(w, h)
	for y := range h {
		for x := range w {
			if !in(x, y) {
				continue
			}
			px, py := float64(x)+0.5, float64(y)+0.5
			k := [2]int{int(math.Floor((c*px + s*py) / cube)), int(math.Floor((c*py - s*px) / cube))}
			var p [3]byte
			copy(p[:], ycc[3*(y*w+x):])
			if q, ok := seen[k]; ok && q != p {
				t.Fatalf("cube %v: %v and %v", k, q, p)
			}
			seen[k] = p
		}
	}
	if len(seen) < 10 {
		t.Fatalf("%d cubes", len(seen))
	}
}
