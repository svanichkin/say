package ui

import (
	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/look"
	"strings"
)

// The window's frames in a terminal, drawn with lines: the layout of the
// window (wider margins, a frame round each video pane and round the chat,
// the captions on one bracketed line with the ping between them, a border
// round the screen), each frame a box of box-drawing lines in the
// window's colours, as the window's frame from the same seed: its cut
// corners rounded or square, its plates heavy lines, its stripes dashed,
// its rails double (homeframe.go). The window's shapes themselves in
// blocks and quarter blocks broke up into steps in a terminal's font; they
// stay the window's and the HUD image's (graphics.go). The whole screen is
// black, as the window is. Only with 24-bit colour: the accents are the
// window's.
var termHUD bool

// framed reports whether the interface has the window's frames: in the
// window, or in a terminal that draws them (termHUD).
func framed() bool { return pixelMode || termHUD }

// setTermHUD turns the terminal's frames on or off, with the margins they
// need. Call it before the renderer starts.
func setTermHUD(on bool) {
	if pixelMode {
		return
	}
	termHUD = on
	if on {
		// The chat's frame right under the captions: the terminal shows no
		// glow there, a blank row reads as a gap.
		termBorder, termSeparator = 2, 1
		termSide, termGap = 4, 4 // the frames' lines a column out of the panes: two blank between
	} else {
		termBorder, termSeparator = 1, 1
		termSide, termGap = 1, 1
	}
}

var (
	hudOrange = [3]int{255, 140, 0}
	hudFg     = [3]int{0xd0, 0xd0, 0xd0} // the window's text colour
)

// hudCell is a cell of the frames: a character in a colour, on black.
type hudCell struct {
	r  rune
	fg [3]int
}

// hudCanvas collects the frames' cells (by 1-based row and column) before
// they are written: the panes' cut corners are known before the video is
// (which must not be drawn there), and the frames go over the rows last.
type hudCanvas struct {
	cells map[[2]int]hudCell
}

func newHUDCanvas() *hudCanvas { return &hudCanvas{cells: map[[2]int]hudCell{}} }

func (h *hudCanvas) set(row, col int, r rune, fg [3]int) {
	h.cells[[2]int{row, col}] = hudCell{r: r, fg: fg}
}

// ink is the cell's colours: its own on black.
func (c hudCell) ink() ink {
	return bgInk([3]int{}).then(fgInk(c.fg))
}

// has reports whether the frames take the cell: the video leaves it.
func (h *hudCanvas) has(row, col int) bool {
	if h == nil {
		return false
	}
	_, ok := h.cells[[2]int{row, col}]
	return ok
}

// draw writes the cells.
func (h *hudCanvas) draw(cv *canvas) {
	for k, c := range h.cells { // each its own cell: in any order
		cv.at(k[0], k[1]).ink(resetInk.then(c.ink())).text(string(c.r))
	}
	cv.ink(resetInk)
}

// hudWindowBorder draws the screen's border round the whole screen in
// orange, as the window draws its own (borderLines).
func hudWindowBorder(h *hudCanvas, cols, rows int) {
	if cols < 12 || rows < 6 {
		return
	}
	self, _, _ := look.Seeds() // the window's border is from ours too
	borderLines(self).draw(h, 1, 1, cols, rows, hudOrange)
}

// hudBox frames in (1-based cells, without the frame: its lines go a cell
// out) in colour c, as the window frames it from seed (frameLines: mirrored
// on the peer's pane, the chat's with its small cuts).
func hudBox(h *hudCanvas, in hud.Rect, c [3]int, seed uint64, mirror, chat bool) {
	if in.Cols < 4 || in.Rows < 2 {
		return
	}
	frameLinesOf(seed, chat, mirror).draw(h, in.Row-1, in.Col-1, in.Cols+2, in.Rows+2, c)
}

// hudPane frames a video pane in: its rectangle, or where its picture is
// cut to a form (round: its corners), a line winding round that; a neon's in
// its colour.
func hudPane(h *hudCanvas, in hud.Rect, remote bool, round int, edge look.Edge, shine look.Shine) {
	self, peer, _ := look.Seeds()
	c, seed := look.Self(), self
	if remote {
		c, seed = look.Peer(), peer
	}
	if shine.Neon > 0 {
		n := look.HueColour(shine.Hue)
		c = [3]int{int(n.R), int(n.G), int(n.B)}
	}
	if !edge.Shaped() && round == 0 || in.Cols < 4 || in.Rows < 2 {
		hudBox(h, in, c, seed, remote, false)
		return
	}
	frameLinesOf(seed, false, remote).drawRound(h, in, formCells(edge, round, in.Cols, in.Rows), shine.Neon == 0, c)
}

// frameCols is in as wide as its frame in a terminal's lines, a column out
// each side; in the window, and in the image, in itself.
func frameCols(in hud.Rect) hud.Rect {
	if termHUD && !gfxHUD && !pixelMode {
		in.Col, in.Cols = in.Col-1, in.Cols+2
	}
	return in
}

// hudBracket draws a bracketed row in orange, as the window draws its
// marks (writePixelBracket): a half block at each end of the row (1-based
// row and column, width cells) and a line between the pieces of text, which
// span [from, to) of the row's columns, a cell clear of each.
func hudBracket(cv *canvas, row, left, width int, spans ...[2]int) {
	if width < 4 {
		return
	}
	line := make([]bool, width)
	for i := 1; i < width-1; i++ {
		line[i] = true
	}
	for _, sp := range spans {
		if sp[0] >= sp[1] || sp[0] < 1 || sp[1] > width-1 {
			continue
		}
		for i := max(1, sp[0]-1); i < min(width-1, sp[1]+1); i++ {
			line[i] = false
		}
	}
	end, mid := "├", "─"
	if gfxHUD { // drawn in the image: the cells stay blank
		gfxBracket(row, left, width, spans...)
		end, mid = " ", " "
	}
	cv.at(row, left).ink(bgInk([3]int{}).then(fgInk(hudOrange))).text(end)
	for i := 1; i < width-1; i++ {
		if !line[i] {
			continue
		}
		j := i
		for j < width-1 && line[j] {
			j++
		}
		cv.at(row, left+i).text(strings.Repeat(mid, j-i))
		i = j - 1
	}
	if end == "├" {
		end = "┤"
	}
	cv.at(row, left+width-1).text(end).ink(resetInk)
}

// blank turns every cell of the canvas into a blank one on black: the
// frames' cells when the frames go as an image.
func (h *hudCanvas) blank() {
	for k := range h.cells {
		h.cells[k] = hudCell{r: ' ', fg: hudFg}
	}
}

// tee turns the frame's side at row, col (its left side, or its right) into
// a T for a thin line meeting it from inside (├ ┤ by the side's weight), in
// colour c.
func (h *hudCanvas) tee(row, col int, leftSide bool, c [3]int) {
	cell, ok := h.cells[[2]int{row, col}]
	if !ok {
		return
	}
	for w, v := range vLines {
		if cell.r == v {
			t := rightTs[w]
			if leftSide {
				t = leftTs[w]
			}
			h.set(row, col, t, c)
			return
		}
	}
}

// hudVideoMask is the frames' canvas while the panes are drawn: the cells
// it takes (the cut corners) are left out of the video.
var hudVideoMask *hudCanvas
