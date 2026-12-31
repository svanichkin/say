package ui

import (
	"image/color"
	"testing"
	"time"

	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/codec"
)

func TestCallPortraitEdges(t *testing.T) {
	look.KeepFace("")
	defer look.KeepFace("")
	for _, form := range []string{look.FormSquare, look.FormWide, look.FormTall} {
		for _, fade := range []int{50, 100} {
			look.SetFace(look.Face{Form: form, Fade: fade})
			if w, h := portraitSize(look.FaceNow(), 160, 100); w != 160 || h != 100 {
				t.Fatalf("soft portrait %dx%d, form %s fade %d", w, h, form, fade)
			}
		}
	}
	look.SetFace(look.Face{Fade: 100})
	p := &codec.Pixels{W: 160, H: 100, Y: make([]byte, 16000), Cb: make([]byte, 16000), Cr: make([]byte, 16000)}
	drawPortrait(p, look.FaceNow(), nil)
	edge, inside, centre := p.Y[50*160], p.Y[50*160+20], p.Y[50*160+80]
	if !(edge < inside && inside < centre) {
		t.Fatalf("expected a gradual fade, got %d %d %d", edge, inside, centre)
	}
	look.SetFace(look.Face{})
	if w, h := portraitSize(look.FaceNow(), 160, 100); w != 50 || h != 50 {
		t.Fatalf("sharp portrait %dx%d", w, h)
	}
}

func TestTerminalVideoEdge(t *testing.T) {
	const w, h = 20, 10
	f := &codec.TextFrame{Cols: w, Rows: h, Glyphs: make([]byte, w*h), FgYCbCr: make([]byte, w*h*3), BgYCbCr: make([]byte, w*h*3)}
	for i := range w * h {
		for _, p := range [][]byte{f.FgYCbCr, f.BgYCbCr} {
			p[i*3], p[i*3+1], p[i*3+2] = 230, 128, 128
		}
	}
	cv := newCanvas(w, h)
	draw := func(edge look.Edge) (int, int) {
		writeTextFrameRegion(cv, dressCells(f, suit{edge: edge}), 1, 1, 0, 0, w, h)
		brightness := func(x int) int { c := cv.g.Cells[w*5+x].Bg; return int(c.R) + int(c.G) + int(c.B) }
		return brightness(0), brightness(10)
	}
	left, centre := draw(look.Edge{Fade: 80})
	sharp, middle := draw(look.Edge{})
	if left >= centre || sharp != middle || centre != middle || f.BgYCbCr[w*5*3] != 230 {
		t.Fatalf("soft %d/%d sharp %d/%d", left, centre, sharp, middle)
	}
}

// The effects in a terminal are made in its cells' pixels: the colours come
// apart at a line, the neon lights the form's edge, dots are dots and not a
// cell's one grey.
func TestTerminalEffects(t *testing.T) {
	const cols, rows = 30, 15
	grey := func() []byte {
		pix := make([]byte, cols*4*rows*8*4)
		for i := range cols * 4 * rows * 8 {
			v := byte(40)
			if i%(cols*4) >= cols*2 {
				v = 230
			}
			pix[4*i], pix[4*i+1], pix[4*i+2], pix[4*i+3] = v, v, v, 255
		}
		return pix
	}
	video := cellsOf(pixelsOf(grey(), cols*4, rows*8), cols, rows)
	shown := func(s suit) []cells.Cell {
		cv := newCanvas(cols, rows)
		writeTextFrameRegion(cv, dressCells(video, s), 1, 1, 0, 0, cols, rows)
		return cv.g.Cells
	}
	coloured := func(cs []cells.Cell, from, to int) bool {
		for _, c := range cs[rows/2*cols+from : rows/2*cols+to] {
			for _, v := range []color.RGBA{c.Fg, c.Bg} {
				if max(v.R, v.G, v.B)-min(v.R, v.G, v.B) > 60 {
					return true
				}
			}
		}
		return false
	}
	if plain := shown(suit{}); coloured(plain, 0, cols) {
		t.Fatal("a grey picture with no effects is coloured")
	}
	if cs := shown(suit{shine: look.Shine{Split: 100}}); !coloured(cs, cols/2-3, cols/2+3) || coloured(cs, 2, 8) {
		t.Fatal("the colours are not apart at the line alone")
	}
	if cs := shown(suit{edge: look.Edge{Form: look.FormOval}, shine: look.Shine{Neon: 100, Hue: 120}}); !coloured(cs, 0, 2) || coloured(cs, cols/2+3, cols/2+6) {
		t.Fatal("no neon at the form's edge alone")
	}
	// Round corners alone: cut in the picture, its middle as it was.
	dark := func(c cells.Cell) bool { return int(c.Bg.R)+int(c.Fg.R) < 30 }
	last := cols - 1 // the light half's corner
	if cs := shown(suit{round: 55, cut: true}); !dark(cs[last]) || dark(cs[rows/2*cols+last]) || dark(shown(suit{round: 55})[last]) {
		t.Fatal("the corners are not round, or where a frame cuts them they are cut twice")
	}
	glyphs := map[byte]bool{}
	for _, g := range dressCells(video, suit{edge: look.Edge{Fade: 100, Curve: look.CurveDots, Grain: 20}}).Glyphs {
		glyphs[g] = true
	}
	if len(glyphs) < 8 {
		t.Fatalf("dots drawn with %d glyphs", len(glyphs))
	}
}

func TestIdlePaneKeepsEdge(t *testing.T) {
	oldPixel := pixelMode
	pixelMode = true
	look.KeepFace("")
	defer func() {
		pixelMode = oldPixel
		look.KeepFace("")
		updateIdlePatternSlot(remoteFrameType, false, time.Time{})
	}()
	look.SetFace(look.Face{Form: look.FormWide, Round: 100, Fade: 100})
	now := time.Now()
	updateIdlePatternSlot(remoteFrameType, false, now)
	slot := hud.Rect{Row: 2, Col: 2, Cols: 40, Rows: 12}
	for _, dt := range []time.Duration{0, testCardDelay + time.Second} {
		cv := newCanvas(44, 16)
		writeChatPane(cv, nil, time.Time{}, remoteFrameType, "NO SIGNAL", now.Add(dt), slot)
		if len(cv.g.Panes) != 1 {
			t.Fatalf("got %d panes", len(cv.g.Panes))
		}
		pane := cv.g.Panes[0]
		if pane.Edge.Fade != 100 || pane.Round != 100 || PixelFrame(pane.Frame) == nil {
			t.Fatalf("idle at %s: %+v", dt, pane)
		}
	}
}
