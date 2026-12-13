package ui

import (
	"strings"
	"testing"

	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/look"
)

// A frame in characters goes round the form: one closed line, next to the
// picture's cells and never over them.
func TestFrameRoundForm(t *testing.T) {
	links := map[rune]string{}
	for s, rs := range map[string]string{"lr": "─━╍═", "ud": "│┃╏║", "rd": "╭┏╔", "ld": "╮┓╗", "lu": "╯┛╝", "ru": "╰┗╚", "lrud": "┼"} {
		for _, r := range rs {
			links[r] = s
		}
	}
	const cols, rows = 44, 22
	in := hud.Rect{Row: 3, Col: 3, Cols: cols, Rows: rows}
	for _, c := range []struct {
		edge  look.Edge
		round int
	}{
		{look.Edge{Form: look.FormSquare}, 100},
		{look.Edge{Form: look.FormSquare}, 40},
		{look.Edge{Form: look.FormOval}, 100},
		{look.Edge{Form: look.FormTriangle}, 0},
		{look.Edge{Form: look.FormHexagon}, 0},
		{look.Edge{Form: look.FormStar, Points: 5, Deep: 50}, 0},
		{look.Edge{Form: look.FormStar, Points: 9, Deep: 100}, 0},
	} {
		h := newHUDCanvas()
		hudPane(h, in, false, c.round, c.edge, look.Shine{})
		var pic strings.Builder
		shown := formCells(c.edge, c.round, cols, rows)
		for row := in.Row - 1; row <= in.Row+rows; row++ {
			for col := in.Col - 1; col <= in.Col+cols; col++ {
				cell, ok := h.cells[[2]int{row, col}]
				r, k := row-in.Row, col-in.Col
				if pict := r >= 0 && r < rows && k >= 0 && k < cols && shown[r*cols+k]; pict {
					pic.WriteRune('▒')
					if ok {
						t.Errorf("%v: the line over the picture at %d, %d", c, r, k)
					}
					continue
				}
				if !ok {
					cell.r = ' '
				}
				pic.WriteRune(cell.r)
				for _, l := range links[cell.r] {
					to, back := [2]int{row, col - 1}, "r"
					switch l {
					case 'r':
						to, back = [2]int{row, col + 1}, "l"
					case 'u':
						to, back = [2]int{row - 1, col}, "d"
					case 'd':
						to, back = [2]int{row + 1, col}, "u"
					}
					if !strings.Contains(links[h.cells[to].r], back) {
						t.Errorf("%v: the line breaks at %d, %d (%c)", c, r, k, cell.r)
					}
				}
			}
			pic.WriteByte('\n')
		}
		t.Logf("%v\n%s", c, pic.String())
	}
}
