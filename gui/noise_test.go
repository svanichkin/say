//go:build darwin || windows || ((linux || freebsd || netbsd) && cgo)

package gui

import (
	"image/color"
	"testing"

	"github.com/svanichkin/say/cells"
	sayfonts "github.com/svanichkin/say/fonts"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/codec"
)

// In blue noise a video's picture is black and white, as large as it is
// shown; switched off, it is as it came, though no new frame has.
func TestNoiseOverVideo(t *testing.T) {
	font, err := newSoftFont(16, sayfonts.Unifont, sayfonts.UnifontUpper)
	if err != nil {
		t.Fatal(err)
	}
	frame := testFrame(80, 40, 90)
	px := newSoftPixels(Input{
		Frame:    func(uint64) *codec.TextFrame { return frame },
		FrameRGB: func(y, cb, cr byte) (r, g, b byte) { return color.YCbCrToRGB(y, cb, cr) },
	}, font, 8, 16)
	s := NewScreen(60, 30)
	base := newSoftRenderer(font, 8, 16)
	plain := func(noise bool) (grey int, sp *softPane) {
		g := cells.New(60, 30)
		g.MarkPane(cells.Pane{Row: 3, Col: 6, Cols: 40, Rows: 20, Frame: 1, Shine: look.Shine{Noise: noise}})
		s.Set(g)
		s.View(func(cols, rows int, cs []cells.Cell, panes []cells.Pane, _ uint64) {
			px.update(base, append([]cells.Pane(nil), panes...), nil, nil, base.draw(cols, rows, cs))
		})
		sp = px.panes[[2]int{3, 6}]
		for i := 0; i < len(sp.video); i += 4 {
			if v := sp.video[i]; v != sp.video[i+1] || v != sp.video[i+2] || v != 0 && v != 255 {
				grey++
			}
		}
		return grey, sp
	}
	if grey, _ := plain(false); grey == 0 {
		t.Fatal("black and white already")
	}
	if grey, sp := plain(true); grey != 0 || sp.vw != sp.place.Dx() || sp.vh != sp.place.Dy() {
		t.Fatalf("%d pixels neither black nor white; %d x %d in %v", grey, sp.vw, sp.vh, sp.place)
	}
	if grey, _ := plain(false); grey == 0 {
		t.Fatal("still in blue noise")
	}
}
