// Package cells is Say's screen as a model: a grid of character cells (a
// terminal's, the window's in pixels) and what stands over them, marked by
// the interface: video panes, the chat, the menus' columns, the captions'
// rows, people's pictures. The interface writes it; the window draws it
// cell by cell, the terminal utility as text.
package cells

import (
	"cmp"
	"github.com/svanichkin/say/look"
	"image/color"
	"slices"
	"unicode"

	"github.com/rivo/uniseg"
)

// Default colours: a cell's before anything is written in it.
var (
	DefaultFg = color.RGBA{0xd0, 0xd0, 0xd0, 0xff}
	DefaultBg = color.RGBA{0x00, 0x00, 0x00, 0xff}
)

// Cell is one cell of the screen: its colours as shown (Reverse already
// swapped them) and how a terminal writes it.
type Cell struct {
	Bg    color.RGBA
	Fg    color.RGBA
	Text  string // the character (with its combining marks), if any
	Wide  bool   // Text takes this cell and the next
	Video bool   // a video pane shows here

	// A terminal's: the colour is the terminal's own (Fg, Bg the window's
	// stand-ins for it), the weight, the colours swapped.
	DefFg, DefBg       bool
	Bold, Dim, Reverse bool
}

// Pane is a rect over the cells the window frames: a video pane (its
// frame's id, ours or the peer's), the chat, a menu's column.
type Pane struct {
	Edge                 look.Edge
	Shine                look.Shine
	Row, Col, Cols, Rows int
	Frame                uint64
	Remote               bool
	Caption              string // the frame rate, the traffic, the ping
	Chat                 bool   // not video: the chat, framed in its own style
	// Menu: not video, a column of the home screen framed as the panes are,
	// from its own seed, in its colour.
	Menu    bool
	Content bool // its rect is content's (a menu, the status, the chat): the frame half a row round it
	Seed    uint64
	Colour  color.RGBA
	Divider int // a line across it along the top of its row Divider-1 (0: none)
	// Over: a video pane showing a menu, not video: the text windows' dots
	// behind its items.
	Over bool
	// Round: how round the frame's corners are, the video cut to them: 0 (cut
	// straight, the frame's own way) to 100 (half its shorter side).
	Round int
	// Dashes: dashed lines across it, as Divider's, along the tops of these
	// rows (1-based as Divider): a menu's blocks set apart.
	Dashes []int
}

// Neon reports whether p's frame is its neon: round its form, in its colour.
func (p Pane) Neon() bool { return p.Shine.Neon > 0 && !p.Menu && !p.Chat }

// Formed reports whether p's frame goes round its form: a neon's, or where
// the form is no rectangle.
func (p Pane) Formed() bool { return p.Neon() || p.Edge.Shaped() && !p.Menu && !p.Chat }

// Same reports whether p and q are the same pane, marked again.
func (p Pane) Same(q Pane) bool {
	return p.Row == q.Row && p.Col == q.Col && p.Cols == q.Cols && p.Rows == q.Rows && p.Frame == q.Frame &&
		p.Remote == q.Remote && p.Caption == q.Caption && p.Chat == q.Chat && p.Menu == q.Menu &&
		p.Content == q.Content && p.Seed == q.Seed && p.Colour == q.Colour && p.Divider == q.Divider &&
		p.Edge == q.Edge && p.Shine == q.Shine && p.Over == q.Over && p.Round == q.Round && slices.Equal(p.Dashes, q.Dashes)
}

// Bracket is a row bracketed in the window: a block at each end and a
// line between the pieces of text, which span columns [from, to) of the
// row's Cols. The video captions' row is one: both captions and the ping
// between them, on one line.
type Bracket struct {
	Row, Col, Cols int
	Spans          [][2]int
}

// Equal reports whether b and o bracket the same.
func (b Bracket) Equal(o Bracket) bool {
	return b.Row == o.Row && b.Col == o.Col && b.Cols == o.Cols && slices.Equal(b.Spans, o.Spans)
}

// Avatar is a person's picture on a row of the home screen: its cells (the
// picture at their right, in its shape, a gap above and below), the
// picture's key ("": none), the initials shown without one, on a dim box of
// Colour, in Colour.
type Avatar struct {
	PaneQR         bool // standalone QR fills its frame, including the content padding
	Edge           look.Edge
	Shine          look.Shine
	Row, Col, Cols int
	Rows           int     // more than one: the picture alone, in its cells (an item of its own)
	Ratio          float64 // its width to its height
	Round          int     // how round its corners are, 0 to 100 (half its shorter side)
	Key, Initials  string
	Colour         color.RGBA
}

// Grid is the screen: Cols x Rows cells (0-based rows and columns) and the
// marks over them. Version grows with every change.
type Grid struct {
	Cols, Rows int
	Cells      []Cell
	Panes      []Pane
	Version    uint64

	captions map[[2]int]string  // by the pane's row and column
	brackets map[[2]int]Bracket // by the row's row and column
	avatars  map[[2]int]Avatar
}

// New is a cleared grid of cols x rows.
func New(cols, rows int) *Grid {
	g := &Grid{}
	g.Resize(cols, rows)
	return g
}

// Resize gives the grid a new size; it reports whether the size changed.
// What fits is kept.
func (g *Grid) Resize(cols, rows int) bool {
	cols, rows = max(1, cols), max(1, rows)
	if g.Cells != nil && cols == g.Cols && rows == g.Rows {
		return false
	}
	c := make([]Cell, cols*rows)
	for i := range c {
		c[i] = Cell{Bg: DefaultBg, Fg: DefaultFg}
	}
	for r := 0; r < min(rows, g.Rows); r++ {
		copy(c[r*cols:r*cols+min(cols, g.Cols)], g.Cells[r*g.Cols:r*g.Cols+min(cols, g.Cols)])
	}
	g.Cols, g.Rows, g.Cells = cols, rows, c
	g.Version++
	return true
}

// Reset clears every cell to pen's background and drops every mark.
func (g *Grid) Reset(pen Cell) {
	g.Clear(0, 0, g.Cols, g.Rows, pen)
	g.Panes = g.Panes[:0]
	clear(g.brackets)
	clear(g.avatars)
	g.Version++
}

// Clear blanks cells [c0, c1) x [r0, r1) in pen's background, as a
// terminal erases.
func (g *Grid) Clear(c0, r0, c1, r1 int, pen Cell) {
	blank := Cell{Bg: pen.Bg, Fg: pen.Bg, DefBg: pen.DefBg, DefFg: pen.DefBg}
	for r := max(0, r0); r < min(g.Rows, r1); r++ {
		for c := max(0, c0); c < min(g.Cols, c1); c++ {
			g.Cells[r*g.Cols+c] = blank
		}
	}
	g.Version++
}

// Combining reports whether r joins the character before it rather than
// taking a cell (a combining mark, a joiner, a variation selector).
func Combining(r rune) bool {
	return unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || r == 0x200d || (r >= 0xfe00 && r <= 0xfe0f)
}

// Put writes r at row, col as pen (its colours and weight) and returns the
// columns it takes (0: off the grid; two for a wide character, its second
// cell blanked).
func (g *Grid) Put(row, col int, r rune, pen Cell) int {
	if row < 0 || row >= g.Rows || col < 0 || col >= g.Cols {
		return 0
	}
	i := row*g.Cols + col
	g.Version++
	w := max(1, uniseg.StringWidth(string(r)))
	pen.Text, pen.Wide, pen.Video = string(r), w == 2, false
	if r == ' ' {
		pen.Text = ""
	}
	g.Cells[i] = pen
	if w == 2 && col+1 < g.Cols {
		pen.Text, pen.Wide = "", false
		g.Cells[i+1] = pen
	}
	return w
}

// Set writes c at row, col as it is: a character one column wide. For what
// is drawn by the thousand, a video's cells, which Put would measure each.
func (g *Grid) Set(row, col int, c Cell) {
	if row < 0 || row >= g.Rows || col < 0 || col >= g.Cols {
		return
	}
	g.Cells[row*g.Cols+col] = c
	g.Version++
}

// Join adds a combining mark r to the character at row, col.
func (g *Grid) Join(row, col int, r rune) {
	if row < 0 || row >= g.Rows || col < 0 || col >= g.Cols {
		return
	}
	g.Cells[row*g.Cols+col].Text += string(r)
	g.Version++
}

// MarkPane marks a video pane: it replaces the panes it overlaps, takes its
// caption (Caption) and its cells show video.
func (g *Grid) MarkPane(p Pane) {
	p.Caption = g.captions[[2]int{p.Row, p.Col}]
	kept := g.Panes[:0]
	for _, q := range g.Panes {
		if q.Row >= p.Row+p.Rows || p.Row >= q.Row+q.Rows || q.Col >= p.Col+p.Cols || p.Col >= q.Col+q.Cols {
			kept = append(kept, q)
		}
	}
	g.Panes = append(kept, p)
	for r := max(0, p.Row); r < min(g.Rows, p.Row+p.Rows); r++ {
		for c := max(0, p.Col); c < min(g.Cols, p.Col+p.Cols); c++ {
			g.Cells[r*g.Cols+c] = Cell{Bg: DefaultBg, Video: true}
		}
	}
	g.Version++
}

// MarkChat marks the chat's rect, framed (one chat: a new mark moves it).
// Its cells stay as they are.
func (g *Grid) MarkChat(p Pane) {
	p.Chat = true
	for i, q := range g.Panes {
		if q.Chat {
			if q.Same(p) {
				return
			}
			g.Panes[i] = p
			g.Version++
			return
		}
	}
	g.Panes = append(g.Panes, p)
	g.Version++
}

// MarkMenu marks a column of the home screen, framed. Its cells stay as
// they are.
func (g *Grid) MarkMenu(p Pane) {
	p.Menu, p.Content = true, true
	for _, q := range g.Panes {
		if q.Same(p) {
			return
		}
	}
	g.Panes = append(g.Panes, p)
	g.Version++
}

// Caption shows text in the frame of the pane at row, col.
func (g *Grid) Caption(row, col int, text string) {
	key := [2]int{row, col}
	if g.captions == nil {
		g.captions = map[[2]int]string{}
	}
	if g.captions[key] == text {
		return
	}
	g.captions[key] = text
	for i := range g.Panes {
		if g.Panes[i].Row == row && g.Panes[i].Col == col {
			g.Panes[i].Caption = text
		}
	}
	g.Version++
}

// MarkBracket brackets a row.
func (g *Grid) MarkBracket(b Bracket) {
	key := [2]int{b.Row, b.Col}
	if g.brackets == nil {
		g.brackets = map[[2]int]Bracket{}
	}
	if g.brackets[key].Equal(b) {
		return
	}
	g.brackets[key] = b
	g.Version++
}

// MarkAvatar puts a person's picture on a row.
func (g *Grid) MarkAvatar(a Avatar) {
	key := [2]int{a.Row, a.Col}
	if g.avatars == nil {
		g.avatars = map[[2]int]Avatar{}
	}
	if g.avatars[key] == a {
		return
	}
	g.avatars[key] = a
	g.Version++
}

// Brackets are the rows to bracket, in order.
func (g *Grid) Brackets() []Bracket {
	out := make([]Bracket, 0, len(g.brackets))
	for _, b := range g.brackets {
		out = append(out, b)
	}
	slices.SortFunc(out, func(a, b Bracket) int {
		if a.Row != b.Row {
			return a.Row - b.Row
		}
		return a.Col - b.Col
	})
	return out
}

// Avatars are the pictures on the rows.
func (g *Grid) Avatars() []Avatar {
	out := make([]Avatar, 0, len(g.avatars))
	for _, a := range g.avatars {
		out = append(out, a)
	}
	slices.SortFunc(out, func(a, b Avatar) int { return cmp.Or(a.Row-b.Row, a.Col-b.Col) })
	return out
}
