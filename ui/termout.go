package ui

import (
	"image/color"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/svanichkin/say/cells"
)

// termOut is what a terminal is sent of the screen (a canvas's grid): only
// the cells that changed since the last frame; all of them after a resize
// or a frame dropped on the way, and each row again in turn
// (screenRepaintEvery), so that stray output (a log line, a glitch) does
// not stay. A full frame of a 200x60 terminal is ~140 KB of escape codes;
// at 30 fps the terminal spent more CPU parsing it than Say spent making
// the video.
type termOut struct {
	prev  []cells.Cell // what the terminal shows
	known []bool       // per row: prev's row is on the terminal
	cols  int

	lastPrepare  time.Time
	refreshCarry float64
	refreshRow   int
}

// screenDirty is set when a frame was dropped before reaching the terminal:
// what it shows is no longer known.
var screenDirty atomic.Bool

// screenRepaintEvery bounds how long stray output can stay on the screen.
const screenRepaintEvery = 2 * time.Second

// forget makes the next frame a full one.
func (t *termOut) forget() { t.prev = nil }

// frame is what turns the terminal's screen into g; full when all of it is
// drawn anew (the screen cleared first).
func (t *termOut) frame(g *cells.Grid, now time.Time) (data string, full bool) {
	var b strings.Builder
	full = t.prev == nil || len(t.prev) != len(g.Cells) || t.cols != g.Cols || screenDirty.Swap(false)
	if full {
		t.prev = make([]cells.Cell, len(g.Cells))
		t.known = make([]bool, g.Rows)
		t.cols = g.Cols
		t.lastPrepare, t.refreshCarry, t.refreshRow = now, 0, 0
	} else if elapsed := now.Sub(t.lastPrepare); elapsed > 0 && g.Rows > 0 {
		t.lastPrepare = now
		t.refreshCarry += float64(elapsed) / float64(screenRepaintEvery) * float64(g.Rows)
		n := min(int(t.refreshCarry), g.Rows)
		t.refreshCarry -= float64(int(t.refreshCarry))
		for ; n > 0; n-- {
			t.known[t.refreshRow] = false
			t.refreshRow = (t.refreshRow + 1) % g.Rows
		}
	}
	w := termWriter{b: &b, hud: termHUD, ansi: ansiColors(), row: -1}
	w.reset()
	if full {
		b.WriteString("\x1b[2J")
	}
	for r := 0; r < g.Rows; r++ {
		for c := 0; c < g.Cols; c++ {
			i := r*g.Cols + c
			if c > 0 && g.Cells[i-1].Wide {
				t.prev[i] = g.Cells[i] // the second half of a wide character
				continue
			}
			cell := g.Cells[i]
			if t.known[r] && cell == t.prev[i] {
				continue
			}
			t.prev[i] = cell
			w.put(r, c, cell, g.Cols)
		}
		t.known[r] = true
	}
	if b.Len() == len(w.start) && !full {
		return "", false // nothing changed
	}
	b.WriteString(w.start) // the pen as it was: in the frames, never the terminal's own colours
	return b.String(), full
}

// termWriter writes cells as a terminal takes them, keeping track of its
// cursor and pen to send as little as it can.
type termWriter struct {
	b         *strings.Builder
	hud, ansi bool
	start     string
	row, col  int        // the cursor, 0-based (row -1: unknown)
	pen       cells.Cell // the colours and weight as last set (unswapped)
}

// reset sets the terminal's pen to its defaults: in the window's frames
// (termHUD), its light text on black.
func (w *termWriter) reset() {
	w.start = "\x1b[0m"
	if w.hud {
		w.start = "\x1b[0;38;2;208;208;208;48;2;0;0;0m"
	}
	w.b.WriteString(w.start)
	w.pen = defaultPen()
}

// put writes cell at row, col (0-based) of a screen cols wide.
func (w *termWriter) put(row, col int, cell cells.Cell, cols int) {
	if w.row != row || col < w.col {
		w.moveTo(row, col)
	} else if gap := col - w.col; gap > 0 {
		w.b.WriteString("\x1b[")
		if gap > 1 {
			w.b.WriteString(strconv.Itoa(gap))
		}
		w.b.WriteByte('C')
	}
	w.style(cell)
	if cell.Text == "" {
		w.b.WriteByte(' ')
	} else {
		w.b.WriteString(cell.Text)
	}
	w.row, w.col = row, col+1
	if cell.Wide {
		w.col++
	}
	if w.col >= cols {
		w.row = -1 // at the right edge the cursor stays: not known to move on
	}
}

func (w *termWriter) moveTo(row, col int) {
	w.b.WriteString("\x1b[")
	w.b.WriteString(strconv.Itoa(row + 1))
	w.b.WriteByte(';')
	w.b.WriteString(strconv.Itoa(col + 1))
	w.b.WriteByte('H')
	w.row, w.col = row, col
}

// style sets the pen a cell is written in: its colours unswapped when it
// is reversed (the terminal swaps them back), a blank's text colour left
// as it is.
func (w *termWriter) style(c cells.Cell) {
	if c.Reverse {
		c.Fg, c.Bg, c.DefFg, c.DefBg = c.Bg, c.Fg, c.DefBg, c.DefFg
	}
	blank := c.Text == "" && !c.Reverse
	p := &w.pen
	var sgr []byte
	add := func(s string) {
		if len(sgr) > 0 {
			sgr = append(sgr, ';')
		}
		sgr = append(sgr, s...)
	}
	if (p.Bold && !c.Bold) || (p.Dim && !c.Dim) {
		add("22")
		p.Bold, p.Dim = false, false
	}
	if c.Bold && !p.Bold {
		add("1")
		p.Bold = true
	}
	if c.Dim && !p.Dim {
		add("2")
		p.Dim = true
	}
	if c.Reverse != p.Reverse {
		if c.Reverse {
			add("7")
		} else {
			add("27")
		}
		p.Reverse = c.Reverse
	}
	if !blank && (c.Fg != p.Fg || c.DefFg != p.DefFg) {
		add(w.colour(c.Fg, c.DefFg, false))
		p.Fg, p.DefFg = c.Fg, c.DefFg
	}
	if c.Bg != p.Bg || c.DefBg != p.DefBg {
		add(w.colour(c.Bg, c.DefBg, true))
		p.Bg, p.DefBg = c.Bg, c.DefBg
	}
	if len(sgr) > 0 {
		w.b.WriteString("\x1b[")
		w.b.Write(sgr)
		w.b.WriteByte('m')
	}
}

// colour is the SGR parameters of a colour: the terminal's own (39, 49;
// the window's light on black in its frames), the palette's (16 colours),
// or 24-bit.
func (w *termWriter) colour(c color.RGBA, def, bg bool) string {
	r, g, b := c.R, c.G, c.B
	if def && !w.hud {
		if bg {
			return "49"
		}
		return "39"
	}
	if w.ansi {
		i := ansiIndex([3]int{int(r), int(g), int(b)})
		if i < 0 {
			i = nearestPlain(int(r), int(g), int(b), 16)
		}
		if bg {
			return "4" + strconv.Itoa(i%8)
		}
		return "3" + strconv.Itoa(i%8)
	}
	s := "38;2;"
	if bg {
		s = "48;2;"
	}
	return s + strconv.Itoa(int(r)) + ";" + strconv.Itoa(int(g)) + ";" + strconv.Itoa(int(b))
}
