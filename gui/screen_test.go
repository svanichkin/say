package gui

import (
	"testing"

	"github.com/svanichkin/say/cells"
)

// The screen fits once the interface has drawn it for its size; one drawn
// for the size before, late, neither fits nor takes the new size back.
func TestScreenFits(t *testing.T) {
	s := NewScreen(Cols, Rows)
	if s.Fits() {
		t.Fatal("fits before anything was drawn")
	}
	s.Set(cells.New(Cols, Rows))
	if !s.Fits() {
		t.Fatal("drawn for its size, does not fit")
	}
	late := cells.New(Cols, Rows)
	if !s.Resize(137, 52) || s.Fits() {
		t.Fatal("a new size: what was drawn for the old one fits")
	}
	s.Set(late)
	if c, r := s.Size(); s.Fits() || c != 137 || r != 52 {
		t.Fatalf("a late screen of the old size: fits %v, the size %dx%d", s.Fits(), c, r)
	}
	s.Set(cells.New(137, 52))
	if !s.Fits() || s.Resize(137, 52) || !s.Fits() {
		t.Fatal("drawn for the new size, does not fit")
	}
}
