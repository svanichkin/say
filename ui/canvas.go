package ui

import (
	"image/color"

	"github.com/svanichkin/say/cells"
)

// The screen is drawn on a canvas: the cells and their marks (cells.Grid)
// with a terminal's cursor and pen, where text goes and how. Rows and
// columns are 1-based, as the screen's code counts them. The window takes
// the grid as it is; a terminal is sent what changed in it (termout.go).

// canvas is a screen being drawn.
type canvas struct {
	shift    int // current column animation offset, in cells
	g        *cells.Grid
	row, col int        // the cursor, 0-based
	pen      cells.Cell // the colours and weight text is written in
	last     int        // the cell of the last character (for combining marks), -1 after a move
}

// newCanvas is a blank screen of cols x rows.
func newCanvas(cols, rows int) *canvas {
	c := &canvas{g: cells.New(cols, rows), last: -1}
	c.pen = defaultPen()
	return c
}

// defaultPen writes in the terminal's own colours (the window's stand-ins).
func defaultPen() cells.Cell {
	return cells.Cell{Fg: cells.DefaultFg, Bg: cells.DefaultBg, DefFg: true, DefBg: true}
}

// at moves the cursor to row, col (1-based).
func (c *canvas) at(row, col int) *canvas {
	c.row, c.col, c.last = row-1, col-1, -1
	return c
}

// ink changes the pen.
func (c *canvas) ink(i ink) *canvas {
	if i.reset {
		c.pen = defaultPen()
	}
	p := &c.pen
	// The pen is kept as written (not swapped); text is put swapped.
	if i.hasFg {
		p.Fg, p.DefFg = i.fg, i.defFg
	}
	if i.hasBg {
		p.Bg, p.DefBg = i.bg, i.defBg
	}
	if i.bold != 0 {
		p.Bold = i.bold > 0
	}
	if i.dim != 0 {
		p.Dim = i.dim > 0
	}
	if i.reverse != 0 {
		p.Reverse = i.reverse > 0
	}
	return c
}

// shown is the pen as its cells show it: swapped when reversed.
func (c *canvas) shown() cells.Cell {
	p := c.pen
	if p.Reverse {
		p.Fg, p.Bg, p.DefFg, p.DefBg = p.Bg, p.Fg, p.DefBg, p.DefFg
	}
	return p
}

// text writes s at the cursor and moves past it; nothing past the right
// edge (no wrapping), control characters none.
func (c *canvas) text(s string) *canvas {
	for _, r := range s {
		switch {
		case r < 0x20 || r == 0x7f:
			continue
		case cells.Combining(r):
			if c.last >= 0 { // a combining mark joins the last character
				c.g.Join(c.last/c.g.Cols, c.last%c.g.Cols, r)
			}
			continue
		}
		if c.row < 0 || c.row >= c.g.Rows || c.col < 0 || c.col >= c.g.Cols {
			c.col++
			c.last = -1
			continue
		}
		c.last = c.row*c.g.Cols + c.col
		c.col += c.g.Put(c.row, c.col, r, c.shown())
	}
	return c
}

// clearAll blanks the whole screen in the pen's background and drops every
// mark.
func (c *canvas) clearAll() *canvas {
	c.g.Reset(c.shown())
	c.last = -1
	return c
}

// clearLine blanks the cursor's row.
func (c *canvas) clearLine() *canvas {
	c.g.Clear(0, c.row, c.g.Cols, c.row+1, c.shown())
	c.last = -1
	return c
}

// ink is a change of the pen, as a terminal's SGR sequence: what it sets
// of the colours and the weight, after a reset to the defaults if reset.
type ink struct {
	reset              bool
	fg, bg             color.RGBA
	hasFg, hasBg       bool
	defFg, defBg       bool // the terminal's own colour
	bold, dim, reverse int8 // 1 on, -1 off, 0 as it was
}

// then is a followed by b.
func (a ink) then(b ink) ink {
	if b.reset {
		return b
	}
	if b.hasFg {
		a.fg, a.hasFg, a.defFg = b.fg, true, b.defFg
	}
	if b.hasBg {
		a.bg, a.hasBg, a.defBg = b.bg, true, b.defBg
	}
	if b.bold != 0 {
		a.bold = b.bold
	}
	if b.dim != 0 {
		a.dim = b.dim
	}
	if b.reverse != 0 {
		a.reverse = b.reverse
	}
	return a
}

// rgb is an RGB triple as a colour.
func rgb(c [3]int) color.RGBA { return color.RGBA{uint8(c[0]), uint8(c[1]), uint8(c[2]), 255} }

var (
	resetInk   = ink{reset: true}
	defFgInk   = ink{hasFg: true, fg: cells.DefaultFg, defFg: true} // SGR 39
	defBgInk   = ink{hasBg: true, bg: cells.DefaultBg, defBg: true} // SGR 49
	boldInk    = ink{bold: 1}
	dimInk     = ink{dim: 1}
	normalInk  = ink{bold: -1, dim: -1} // SGR 22
	reverseInk = ink{reverse: 1}
	forwardInk = ink{reverse: -1} // SGR 27
)

// fgInk is c as the text's colour; bgInk as its background.
func fgInk(c [3]int) ink { return ink{hasFg: true, fg: rgb(c)} }
func bgInk(c [3]int) ink { return ink{hasBg: true, bg: rgb(c)} }

// ansiFgInk is the palette's colour i as the text's (SGR 30-37, bright
// ones 1;30-37: intensity always set, as SGR 1 would carry over).
func ansiFgInk(i int) ink {
	if i >= 8 {
		return ink{hasFg: true, fg: rgb(ansiPalette[i]), bold: 1}
	}
	return ink{hasFg: true, fg: rgb(ansiPalette[i]), bold: -1, dim: -1} // SGR 22
}

// ansiBgInk is the palette's colour i as the background (SGR 40-47: no
// bright backgrounds).
func ansiBgInk(i int) ink {
	if i >= 8 {
		i -= 8
	}
	return ink{hasBg: true, bg: rgb(ansiPalette[i])}
}
