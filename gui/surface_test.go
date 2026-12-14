package gui

import (
	"bytes"
	"fmt"
	"image"
	"testing"

	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/ui"
	"github.com/svanichkin/saycore/codec"
)

func TestSurfaceContract(t *testing.T) {
	g := cells.New(40, 18)
	g.MarkPane(cells.Pane{Row: 4, Col: 8, Cols: 16, Rows: 8, Frame: 1})
	f := ui.GridFrame{Grid: g, Frames: map[uint64]*codec.TextFrame{1: testFrame(16, 8, 100)}}
	in := Input{FrameRGB: func(byte, byte, byte) (byte, byte, byte) { return 200, 50, 90 }}
	for range 3 {
		surface, err := NewSoftSurface(in, 40, 18, 8, 16)
		if err != nil {
			t.Fatal(err)
		}
		version := g.Version
		got, ok := surface.Present(f)
		if !ok || got.Bounds() != image.Rect(0, 0, 320, 288) || version != g.Version {
			t.Fatal("bad initial surface")
		}
		ref := in
		ref.Frame = func(id uint64) *codec.TextFrame { return f.Frames[id] }
		copyGrid := *g
		want, err := Shot(&copyGrid, 40, 18, 8, 16, ref, true)
		if err != nil || !bytes.Equal(got.Pix, want.Pix) {
			t.Fatalf("frame differs from shot: %v", err)
		}
		if !surface.Resize(50, 20) {
			t.Fatal("resize ignored")
		}
		if img, ok := surface.Present(f); ok || img != nil {
			t.Fatal("accepted stale dimensions")
		}
		resized := ui.GridFrame{Grid: cells.New(50, 20)}
		if img, ok := surface.Present(resized); !ok || img.Bounds() != image.Rect(0, 0, 400, 320) {
			t.Fatal("bad new dimensions")
		}
		surface.Close()
		surface.Close()
		if img, ok := surface.Present(resized); ok || img != nil || surface.Resize(80, 30) {
			t.Fatal("drew after close")
		}
	}
}

func BenchmarkSoftSurface(b *testing.B) {
	for _, scale := range []int{1, 2} {
		b.Run(fmt.Sprintf("%dx", scale), func(b *testing.B) {
			const cols, rows = 100, 32
			in := Input{FrameRGB: func(y, cb, cr byte) (byte, byte, byte) { return y, cb, cr }}
			w, err := NewSoftSurface(in, cols, rows, 8*scale, 16*scale)
			if err != nil {
				b.Fatal(err)
			}
			defer w.Close()
			var pair [2]ui.GridFrame
			for i := range pair {
				g := cells.New(cols, rows)
				pair[i] = ui.GridFrame{Grid: g, Frames: make(map[uint64]*codec.TextFrame)}
				for j := range 2 {
					id := uint64(1 + j)
					g.MarkPane(cells.Pane{Row: 3, Col: 4 + j*48, Cols: 44, Rows: 18, Remote: j == 1, Frame: id, Round: 75, Edge: look.Edge{Fade: 60}})
					pair[i].Frames[id] = testFrame(44, 18, byte(40+80*i+20*j))
				}
				g.MarkChat(cells.Pane{Row: 24, Col: 5, Rows: 5, Cols: 90})
			}
			w.Present(pair[0])
			b.Run("idle", func(b *testing.B) {
				for b.Loop() {
					w.Present(pair[0])
				}
			})
			b.Run("video", func(b *testing.B) {
				i := 0
				for b.Loop() {
					i = 1 - i
					w.Present(pair[i])
				}
			})
		})
	}
}
