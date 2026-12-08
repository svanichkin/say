package gui

import (
	"sync"

	"github.com/svanichkin/say/cells"
)

// The window draws the screen the interface draws (ui, on a cells.Grid),
// cell by cell:
//
//   - a cell has a background and either a character of text (in a
//     monospaced font, Unifont: one cell, two for wide characters) or, for box
//     drawing and blocks, a 4x8 shape drawn on the cell (cells.go);
//   - video panes are rectangles of cells showing a frame, marked by the
//     interface, drawn at the frame's own resolution.
//
// As with a terminal, resizing the window changes the number of cells.

// Cols and Rows are the default size: two panes 44 cells wide side by side,
// with the window's margins (2 cells round, 4 between: ui.SetPixelMode), and
// about as much again below for the chat.
const (
	Cols = 96
	Rows = 45
)

// Screen is the screen the window shows: the last one the interface drew
// (Set), at the window's size in cells.
type Screen struct {
	mu      sync.Mutex
	g       *cells.Grid
	fits    bool // g was drawn for this size, not for one before it
	changed chan struct{}
}

// NewScreen returns a cleared screen of cols x rows cells.
func NewScreen(cols, rows int) *Screen {
	return &Screen{g: cells.New(cols, rows), changed: make(chan struct{}, 1)}
}

// Resize gives the screen a new size; it reports whether the size changed.
// What fits is kept: while the window is dragged, macOS lets it draw only as
// the size changes, before the interface has redrawn for the new size, and a
// cleared screen would show blank until the mouse is let go.
func (s *Screen) Resize(cols, rows int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.g.Resize(cols, rows) {
		return false
	}
	s.fits = false
	return true
}

// Fits reports whether the interface has drawn the screen for the size it
// is now.
func (s *Screen) Fits() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.fits
}

// Size returns the screen's size in cells.
func (s *Screen) Size() (cols, rows int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.g.Cols, s.g.Rows
}

// Set shows g, the screen the interface drew (kept, never changed after).
// One begun before the size changed is let go: the interface, told of the
// new size (Input.Resized), draws another.
func (s *Screen) Set(g *cells.Grid) {
	s.mu.Lock()
	if g.Cols != s.g.Cols || g.Rows != s.g.Rows {
		s.mu.Unlock()
		return
	}
	g.Version = s.g.Version + 1
	s.g, s.fits = g, true
	s.mu.Unlock()
	select {
	case s.changed <- struct{}{}:
	default:
	}
}

// Changed delivers a value after the screen changed (one value stands for
// any number of changes until it is taken).
func (s *Screen) Changed() <-chan struct{} { return s.changed }

// View hands the model to fn under the screen's lock; fn must not keep the
// slices.
func (s *Screen) View(fn func(cols, rows int, cells []cells.Cell, panes []cells.Pane, version uint64)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(s.g.Cols, s.g.Rows, s.g.Cells, s.g.Panes, s.g.Version)
}

// Brackets returns the rows to bracket, in order.
func (s *Screen) Brackets() []cells.Bracket {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.g.Brackets()
}

// Avatars returns the pictures on the rows.
func (s *Screen) Avatars() []cells.Avatar {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.g.Avatars()
}
