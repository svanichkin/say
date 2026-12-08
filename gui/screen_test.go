package gui

import (
	"testing"

	"github.com/svanichkin/say/cells"
)

func TestScreenCells(t *testing.T) {
	s := NewScreen(20, 5)
	_, _ = s.Write([]byte("\x1b[2;3Hhi \x1b[38;2;255;0;0mthere\x1b[0m│你x"))
	s.View(func(cols, _ int, cs []cells.Cell, _ []cells.Pane, _ uint64) {
		at := func(c int) cells.Cell { return cs[1*cols+c] }
		if at(2).Text != "h" || at(4).Text != "" || at(5).Text != "t" || at(5).Fg.R != 255 {
			t.Fatalf("text cs: %+v %+v %+v", at(2), at(4), at(5))
		}
		if !isShape(at(10)) {
			t.Fatalf("box drawing not on the grid: %+v", at(10))
		}
		if at(11).Text != "你" || !at(11).Wide || at(13).Text != "x" {
			t.Fatalf("wide character: %+v %+v", at(11), at(13))
		}
	})
	_, _ = s.Write([]byte("\x1b[2;1H\x1b[2K"))
	s.View(func(cols, _ int, cs []cells.Cell, _ []cells.Pane, _ uint64) {
		for c := 0; c < cols; c++ {
			if cs[cols+c].Text != "" || isShape(cs[cols+c]) {
				t.Fatal("erased line keeps content")
			}
		}
	})
}

func TestScreenPaneMark(t *testing.T) {
	s := NewScreen(20, 6)
	_, _ = s.Write([]byte("\x1b[2;2Hold text"))
	_, _ = s.Write([]byte("\x1b]5577;2;2;10;3;42\x07\x1b[4;3Hcap"))
	s.View(func(cols, _ int, cs []cells.Cell, panes []cells.Pane, _ uint64) {
		if len(panes) != 1 || !panes[0].Same(cells.Pane{Row: 1, Col: 1, Cols: 10, Rows: 3, Frame: 42}) {
			t.Fatalf("panes %+v", panes)
		}
		if cs[cols+2].Text != "" || !cs[cols+2].Video {
			t.Fatal("text under a pane stays")
		}
		if cs[3*cols+2].Video || cs[3*cols+2].Text != "c" {
			t.Fatal("caption over the pane")
		}
	})
	_, _ = s.Write([]byte("\x1b]5577;2;2;10;3;43\x07"))
	s.View(func(_, _ int, _ []cells.Cell, panes []cells.Pane, _ uint64) {
		if len(panes) != 1 || panes[0].Frame != 43 {
			t.Fatalf("panes %+v", panes)
		}
	})
}

func TestBracketMark(t *testing.T) {
	s := NewScreen(40, 10)
	s.Write([]byte("\x1b]5580;5;3;30;3;10;14;14;18;27\x07"))
	want := cells.Bracket{Row: 4, Col: 2, Cols: 30, Spans: [][2]int{{3, 10}, {14, 14}, {18, 27}}}
	if got := s.g.Brackets(); len(got) != 1 || !got[0].Equal(want) {
		t.Fatalf("bracket %+v, want %+v", got, want)
	}
	s.Write([]byte("\x1b[2J"))
	if len(s.g.Brackets()) != 0 {
		t.Fatalf("brackets kept after a clear: %v", s.g.Brackets())
	}
}

// A home screen's column marked (OSC 5581) is a pane framed in its colour
// from its seed, with no video; a full clear takes it away.
func TestScreenMenuMark(t *testing.T) {
	s := NewScreen(40, 12)
	_, _ = s.Write([]byte("\x1b]5581;0;5;10;6;12345;215;215;215;4\x07"))
	var got []cells.Pane
	s.View(func(_, _ int, _ []cells.Cell, panes []cells.Pane, _ uint64) { got = append(got, panes...) })
	if len(got) != 1 || !got[0].Menu || got[0].Row != -1 || got[0].Col != 4 || got[0].Cols != 10 ||
		got[0].Rows != 6 || got[0].Seed != 12345 || got[0].Colour.R != 215 || got[0].Divider != 4 {
		t.Fatalf("panes %+v", got)
	}
	_, _ = s.Write([]byte("\x1b[2J"))
	got = nil
	s.View(func(_, _ int, _ []cells.Cell, panes []cells.Pane, _ uint64) { got = append(got, panes...) })
	if len(got) != 0 {
		t.Fatalf("after a clear: %+v", got)
	}
}

// isShape reports whether c is drawn as a shape (a box drawing character).
func isShape(c cells.Cell) bool {
	_, ok := shapeOf(c)
	return ok
}
