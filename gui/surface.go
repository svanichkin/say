package gui

import (
	"image"

	"github.com/svanichkin/say/ui"
	"github.com/svanichkin/saycore/codec"
)

// SoftSurface draws Classic into a host-owned view. Its host serializes
// calls and copies any retained pixels before the next Present. No native
// window, event loop, session or subscription is created here.
type SoftSurface struct {
	window *SoftWindow
	frames map[uint64]*codec.TextFrame
}

func NewSoftSurface(in Input, cols, rows, cw, ch int) (*SoftSurface, error) {
	s := new(SoftSurface)
	in.Frame = func(id uint64) *codec.TextFrame { return s.frames[id] }
	w, err := NewSoftWindow(in, cols, rows, cw, ch, true)
	if err != nil {
		return nil, err
	}
	s.window = w
	return s, nil
}

func (s *SoftSurface) Resize(cols, rows int) bool {
	return s.window != nil && s.window.Resize(cols, rows)
}

func (s *SoftSurface) Present(f ui.GridFrame) (*image.RGBA, bool) {
	if s.window == nil || f.Grid == nil {
		return nil, false
	}
	cols, rows := s.window.Screen.Size()
	if f.Grid.Cols != cols || f.Grid.Rows != rows {
		return nil, false
	}
	s.frames = f.Frames
	grid := *f.Grid
	s.window.Screen.Set(&grid)
	img, changed := s.window.Draw()
	s.frames = nil
	return img, changed
}

func (s *SoftSurface) Close() {
	s.window = nil
	s.frames = nil
}
