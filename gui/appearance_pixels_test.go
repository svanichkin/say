package gui

import (
	"bytes"
	"image/color"
	"testing"

	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/codec"
)

func TestAppearancePixels(t *testing.T) {
	for _, scale := range []int{1, 2, 3} {
		for _, width := range []int{64, 96} {
			w, h := width*scale, 64*scale
			a := cells.Avatar{Colour: color.RGBA{255, 255, 255, 255}}
			sharp := avatarPicture(Input{}, a, w, h, 16*scale)
			a.Round = 100
			round := avatarPicture(Input{}, a, w, h, 16*scale)
			a.Edge = look.Edge{Fade: 100}
			soft := avatarPicture(Input{}, a, w, h, 16*scale)
			if sharp.RGBAAt(1, 1).A != 255 || round.RGBAAt(1, 1).A != 0 || round.RGBAAt(1, h/2).A != 255 || soft.RGBAAt(0, h/2).A > 10 || soft.RGBAAt(w/2, h/2).A < 245 {
				t.Fatalf("wrong alpha mask at %dx%d", w, h)
			}
		}
	}
}

func TestSoftWindowParity(t *testing.T) {
	f := testFrame(16, 8, 100)
	in := Input{Frame: func(id uint64) *codec.TextFrame {
		if id == 1 {
			return f
		}
		return nil
	}, FrameRGB: func(byte, byte, byte) (byte, byte, byte) { return 255, 255, 255 }}
	for _, scale := range []int{1, 2} {
		cw, ch := 8*scale, 16*scale
		w, err := NewSoftWindow(in, 32, 16, cw, ch, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []uint64{1, 2, 1} {
			g := cells.New(32, 16)
			g.Put(13, 8, '界', cells.Cell{Fg: color.RGBA{255, 255, 255, 255}})
			g.MarkPane(cells.Pane{Row: 3, Col: 8, Cols: 16, Rows: 8, Frame: id, Round: 100, Edge: look.Edge{Fade: 85}, Shine: look.Shine{Neon: 10}})
			w.Screen.Set(g)
			got, _ := w.Draw()
			want, err := Shot(g, 32, 16, cw, ch, in, true)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Pix, want.Pix) {
				t.Fatalf("incremental window differs from full shot, scale %d, frame %d", scale, id)
			}
		}
	}
}
