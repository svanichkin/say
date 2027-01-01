package gui

import (
	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/codec"
	"image"
	"image/color"
	"testing"
)

func TestPaneQR(t *testing.T) {
	a := cells.Avatar{PaneQR: true, Row: 3, Col: 2, Cols: 23, Rows: 11, Ratio: 1, Key: "qr"}
	box := avatarBox(a, 8, 16, 1, 2)
	if box != image.Rect(17, 42, 201, 234) {
		t.Fatal(box)
	}
	in := Input{Photo: func(key string, w, h int) image.Image {
		if key != "qr" || w != 184 || h != 184 {
			t.Fatal(key, w, h)
		}
		return image.Black
	}}
	pic := avatarPicture(in, a, box.Dx(), box.Dy(), 16)
	if pic.RGBAAt(0, 3).R != 0 || pic.RGBAAt(0, 4).R != 255 || pic.RGBAAt(183, 187).R != 255 || pic.RGBAAt(183, 188).R != 0 {
		t.Fatal("expected a centred square with black margins")
	}
}

func TestPaneQRReachesFrame(t *testing.T) {
	g := cells.New(40, 24)
	g.MarkMenu(cells.Pane{Row: 5, Col: 8, Rows: 11, Cols: 23})
	g.MarkAvatar(cells.Avatar{PaneQR: true, Row: 5, Col: 8, Rows: 11, Cols: 23, Ratio: 1})
	w, err := NewSoftWindow(Input{Photo: func(string, int, int) image.Image { return image.Black }}, 40, 24, 8, 16, true)
	if err != nil {
		t.Fatal(err)
	}
	w.Screen.Set(g)
	pic, _ := w.Draw()
	var layers sceneLayers
	layers.update(w.px, w.base, true, true)
	for _, p := range w.px.panes {
		for _, y := range []int{5*16 - 8, 16*16 + 7} {
			for x := 8 * 8; x < 31*8; x++ {
				got := layers.ground.Pixels[3*(y*w.px.w+x)+1]
				want := p.dotMask.AlphaAt(x-p.dotBox.Min.X, y-p.dotBox.Min.Y).A
				if got != want {
					t.Fatalf("GPU clip (%d,%d) = %d, want %d", x, y, got, want)
				}
			}
		}
	}
	for _, y := range []int{5*16 - 4, 16*16 + 3} {
		if c := pic.RGBAAt(150, y); c.G < 240 {
			t.Fatalf("unfilled QR margin at y=%d: %v", y, c)
		}
	}
}

func TestAvatarEdge(t *testing.T) {
	a := cells.Avatar{Colour: color.RGBA{255, 255, 255, 255}, Edge: look.Edge{Fade: 100}}
	pic := avatarPicture(Input{}, a, 100, 100, 16)
	if l, c := pic.RGBAAt(0, 50), pic.RGBAAt(50, 50); l.A > 5 || c.A < 250 || l.R > l.A {
		t.Fatal(l, c)
	}
}

func TestSoftPaneEdgeChange(t *testing.T) {
	f := testFrame(20, 10, 128)
	in := Input{Frame: func(uint64) *codec.TextFrame { return f }, FrameRGB: func(byte, byte, byte) (byte, byte, byte) { return 255, 255, 255 }}
	font := testSoftFont(t)
	base := newSoftRenderer(font, 8, 16)
	px := newSoftPixels(in, font, 8, 16)
	g := cells.New(40, 20)
	dirty := base.draw(g.Cols, g.Rows, g.Cells)
	p := cells.Pane{Row: 3, Col: 6, Cols: 20, Rows: 10, Frame: 1}
	draw := func(e look.Edge) byte {
		p.Edge = e
		px.update(base, []cells.Pane{p}, nil, nil, dirty)
		dirty = nil
		return px.out[((3*16+80)*px.w+6*8+22)*softBytes]
	}
	sharp := draw(look.Edge{})
	soft := draw(look.Edge{Fade: 100})
	exp := draw(look.Edge{Fade: 100, Curve: look.CurveExp})
	if restored := draw(look.Edge{}); sharp != restored || soft >= sharp || exp >= soft {
		t.Fatal(sharp, soft, exp, restored)
	}
}

// The neon's frame cuts nothing: a picture is cut to its form by itself, with
// no fading too, and the effect's pattern with it.
func TestNeonPaneIsCut(t *testing.T) {
	was := videoScan.Load()
	defer videoScan.Store(was)
	videoScan.Store(&effectScan{dots: 0.9})
	f := testFrame(20, 10, 128)
	in := Input{Frame: func(uint64) *codec.TextFrame { return f }, FrameRGB: func(byte, byte, byte) (byte, byte, byte) { return 255, 255, 255 }}
	font := testSoftFont(t)
	for _, split := range []int{0, 60} {
		base := newSoftRenderer(font, 8, 16)
		px := newSoftPixels(in, font, 8, 16)
		g := cells.New(40, 20)
		p := cells.Pane{Row: 3, Col: 6, Cols: 20, Rows: 10, Frame: 1, Round: 100, Shine: look.Shine{Neon: 10, Split: split}}
		px.update(base, []cells.Pane{p}, nil, nil, base.draw(g.Cols, g.Rows, g.Cells))
		for y := range 16 { // the pane's corner, well outside the circle
			for x := range 16 {
				if v := px.out[((3*16+y)*px.w+6*8+x)*softBytes]; v > waveGrey {
					t.Fatalf("split %d: %d, %d is %d: not cut", split, x, y, v)
				}
			}
		}
		if v := px.out[((3*16+80)*px.w+6*8+81)*softBytes]; v < 100 {
			t.Fatalf("split %d: the middle is %d", split, v)
		}
	}
}
