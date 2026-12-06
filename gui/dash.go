package gui

import (
	"image"
	"image/color"
	"strconv"
	"strings"
)

// Dash is a dashed line along the top of a row of the home screen's menu
// (OSC 5583): a block of items set apart from those above it, across Cols
// cells from Col, in Colour.
type Dash struct {
	Row, Col, Cols int
	Colour         color.RGBA
}

// dashMark handles OSC 5583: 1-based row and column, cells, the colour (r,
// g, b).
func (s *Screen) dashMark() {
	f := strings.Split(string(s.osc), ";")
	if len(f) != 7 {
		return
	}
	var v [6]int
	for i := range v {
		n, err := strconv.Atoi(f[i+1])
		if err != nil {
			return
		}
		v[i] = n
	}
	d := Dash{Row: v[0] - 1, Col: v[1] - 1, Cols: v[2], Colour: color.RGBA{uint8(v[3]), uint8(v[4]), uint8(v[5]), 255}}
	key := [2]int{d.Row, d.Col}
	if s.dashes == nil {
		s.dashes = map[[2]int]Dash{}
	}
	if s.dashes[key] == d {
		return
	}
	s.dashes[key] = d
	s.version++
}

// Dashes returns the dashed lines.
func (s *Screen) Dashes() []Dash {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Dash, 0, len(s.dashes))
	for _, d := range s.dashes {
		out = append(out, d)
	}
	return out
}

// dashRects are a dashed line's dashes in pixels (cells cw x ch from ox,
// oy): a cell long, half a cell apart, as thin as the frames' outlines.
func dashRects(d Dash, cw, ch, ox, oy int) []image.Rectangle {
	th := max(1, ch/16)
	x0, x1 := ox+d.Col*cw+cw/2, ox+(d.Col+d.Cols)*cw-cw/2
	y := oy + d.Row*ch - th/2
	var out []image.Rectangle
	for x := x0; x < x1; x += cw + cw/2 {
		out = append(out, image.Rect(x, y, min(x+cw, x1), y+th))
	}
	return out
}
