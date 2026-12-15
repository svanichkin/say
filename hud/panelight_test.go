package hud

import (
	"bytes"
	"image"
	"image/color"
	"math/rand"
	"slices"
	"testing"
)

// A frame drawn on its own and moved by whole cells is the frame drawn
// there, and it is RenderLight's of the frame alone but for rounding (the
// shapes' points are where they are drawn, PaneLight's at the corner).
func TestPaneLightMoves(t *testing.T) {
	gr := Grid{CW: 16, CH: 32}
	p := Pane{Rect: Rect{Row: 4, Col: 10, Cols: 19, Rows: 12}, Colour: color.RGBA{255, 64, 64, 255}, Seed: 7, Divider: 9, Dashes: []int{4}, Content: true}
	q := p
	q.Row, q.Col = 6, 3
	a, la := PaneLight(p, gr, WindowGlow)
	b, lb := PaneLight(q, gr, WindowGlow)
	d := image.Pt((q.Col-p.Col)*gr.CW, (q.Row-p.Row)*gr.CH)
	if b.Rect != a.Rect.Add(d) {
		t.Fatalf("moved to %v, want %v", b.Rect, a.Rect.Add(d))
	}
	if !bytes.Equal(a.Pix, b.Pix) || !slices.Equal(la, lb) {
		t.Fatal("the frame moved is not the frame drawn there")
	}
	w, h := 800, 640
	img, light := RenderLight(Scene{Panes: []Pane{p}}, gr, w, h, WindowGlow)
	for y := a.Rect.Min.Y; y < a.Rect.Max.Y; y++ {
		for x := a.Rect.Min.X; x < a.Rect.Max.X; x++ {
			if !image.Pt(x, y).In(img.Rect) {
				continue
			}
			if g, w := a.RGBAAt(x, y), img.RGBAAt(x, y); far(g.R, w.R) || far(g.G, w.G) || far(g.B, w.B) || far(g.A, w.A) {
				t.Fatalf("at %d,%d: %v, want %v", x, y, g, w)
			}
			o := ((y-a.Rect.Min.Y)*a.Rect.Dx() + x - a.Rect.Min.X) * 3
			for c := range 3 {
				got := byte(min(1, la[o+c])*255 + 0.5)
				if la[o+c] == 0 {
					got = 0
				}
				if want := light[(y*w+x)*3+c]; far(got, want) {
					t.Fatalf("light at %d,%d: %d, want %d", x, y, got, want)
				}
			}
		}
	}
}

// Blurred where it is lit, a layer is the layer blurred whole.
func TestBlurGlowIn(t *testing.T) {
	w, h := 120, 90
	lit := image.Rect(30, 20, 70, 50)
	v := make([]float32, w*h)
	rnd := rand.New(rand.NewSource(1))
	for y := lit.Min.Y; y < lit.Max.Y; y++ {
		for x := lit.Min.X; x < lit.Max.X; x++ {
			v[y*w+x] = rnd.Float32()
		}
	}
	all, in := slices.Clone(v), slices.Clone(v)
	BlurGlow(all, w, h)
	BlurGlowIn(in, w, h, lit)
	if !near(all, in) {
		t.Fatal("blurred where lit differs from blurred whole")
	}
	edge := image.Rect(0, 0, 10, 10) // at the corner: the layer's edge is the same
	v = make([]float32, w*h)
	for i := range 10 {
		v[i*w+i] = 1
	}
	all, in = slices.Clone(v), slices.Clone(v)
	BlurGlow(all, w, h)
	BlurGlowIn(in, w, h, edge)
	if !near(all, in) {
		t.Fatal("blurred at the edge differs")
	}
}

// near: the same but for the running sums' rounding (the whole layer's
// leaves crumbs of 1e-8 past the reach), far under a byte's step.
func near(a, b []float32) bool {
	for i := range a {
		if d := a[i] - b[i]; d > 1e-5 || d < -1e-5 {
			return false
		}
	}
	return true
}

func far(a, b byte) bool { return int(a) > int(b)+2 || int(b) > int(a)+2 }
