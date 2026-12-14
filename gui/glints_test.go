//go:build (darwin && !ios) || windows || (((linux && !android) || freebsd || netbsd) && cgo)

package gui

import (
	"github.com/svanichkin/say/internal/uiprobe"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/svanichkin/say/cells"
)

// The pictures laid on an outline show the glint as it is drawn there, at
// every strength as it fades, on a frame of its colour and of others: not
// grey, no box round it.
func TestGlintPictures(t *testing.T) {
	const u = 16
	cyan, red, grey := color.RGBA{0, 255, 255, 255}, color.RGBA{255, 64, 64, 255}, color.RGBA{70, 70, 76, 255}
	for _, c := range [][2]color.RGBA{{cyan, red}, {cyan, grey}, {red, cyan}, {{255, 255, 0, 255}, grey}} {
		steps := glintPictures(c[0], c[1], u)
		base, w := glintScene(c[0], c[1], u, 0)
		for _, a := range []float64{1, 0.97, 0.8, 0.61, 0.5, 0.33, 0.2, 0.1, 0.03} {
			want, _ := glintScene(c[0], c[1], u, a)
			step := min(glintSteps, int(math.Ceil(a*glintSteps))) // as drawGlints
			k, pics := a*glintSteps/float64(step), steps[step-1]
			worst := 0.0
			for i := range want {
				for j := range 3 {
					got := max(0, base[i][j]-k*float64(pics[0].Pix[4*i+j])/255)
					got = min(1, got+k*float64(pics[1].Pix[4*i+j])/255)
					worst = max(worst, math.Abs(got-want[i][j]))
				}
			}
			if worst > 0.07 {
				t.Errorf("%v on %v at %v: a pixel off by %.3f", c[0], c[1], a, worst)
			}
		}
		for _, pic := range steps[glintSteps-1] { // nothing at its edge
			for i := 0; i < len(pic.Pix); i += 4 {
				x, y := i/4%w, i/4/w
				if (x == 0 || y == 0 || x == w-1 || y == len(base)/w-1) && max(pic.Pix[i], pic.Pix[i+1], pic.Pix[i+2]) > 4 {
					t.Fatalf("%v on %v: an edge seen at %d, %d: %v", c[0], c[1], x, y, pic.Pix[i:i+3])
				}
			}
		}
	}
}

// A new video frame alone leaves the layers as they are; anything else that
// is in them does not.
func TestStillScreen(t *testing.T) {
	grid := func(change func(g *cells.Grid)) *game {
		g := cells.New(20, 10)
		g.MarkPane(cells.Pane{Row: 1, Col: 1, Cols: 8, Rows: 4, Frame: 1})
		change(g)
		s := NewScreen(20, 10)
		s.Set(g)
		return &game{screen: s}
	}
	of := func(g *game) stillScreen { return g.stillScreen(g.screen.g.Cells, g.screen.g.Panes) }
	was := of(grid(func(*cells.Grid) {}))
	if !was.equal(of(grid(func(g *cells.Grid) { g.Panes[0].Frame = 2 }))) {
		t.Error("a new video frame: the layers drawn again")
	}
	for name, change := range map[string]func(g *cells.Grid){
		"a character": func(g *cells.Grid) { g.Put(8, 3, 'x', cells.Cell{}) },
		"a caption":   func(g *cells.Grid) { g.Panes[0].Caption = "30fps" },
		"a pane":      func(g *cells.Grid) { g.MarkMenu(cells.Pane{Row: 6, Col: 12, Cols: 5, Rows: 2, Menu: true}) },
		"a bracket":   func(g *cells.Grid) { g.MarkBracket(cells.Bracket{Row: 6, Col: 1, Cols: 8}) },
	} {
		if was.equal(of(grid(change))) {
			t.Errorf("%s changed: the layers not drawn again", name)
		}
	}
}

func TestAnimationClock(t *testing.T) {
	now := time.Unix(1, 0)
	gl := glint{at: 0.1, dir: -1, speed: 12, born: now, life: time.Second}
	before := uiprobe.Read()
	a, alpha := gl.phase(now.Add(100*time.Millisecond), 8, 100)
	b, beta := gl.phase(now.Add(200*time.Millisecond), 8, 100)
	if a >= b || alpha <= beta || beta <= 0 {
		t.Fatalf("phase %f %f, intensity %f %f", a, b, alpha, beta)
	}
	if _, v := gl.phase(now.Add(time.Second), 8, 100); v != 0 {
		t.Fatal("expired glint")
	}
	if uiprobe.Read() != before {
		t.Fatal("effect updated model")
	}
}
