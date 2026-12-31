package hud

import "math"

// CellWidthToHeight is a cell's width to its height: a cell is twice as
// tall as wide.
const CellWidthToHeight = 0.5

// CallMargins are a call screen's room in cells: Border rows above and
// below, Side columns left and right, Gap columns between the views side
// by side, Separator rows between their captions and the chat; Framed: the
// parts have frames (a row above and below each for its frame's line);
// MaxCols, MaxRows: a view at most (0: no limit). Stacked: a phone's, the
// views always one under the other; Shown: its
// rows shown of a screen taller than them (the chat under them, scrolled
// to; 0: all of them); Top: its rows at the top the system covers (the clock,
// the camera), the views under them.
type CallMargins struct {
	Border, Side, Gap, Separator int
	Framed                       bool
	MaxCols, MaxRows             int
	Stacked                      bool
	Shown                        int
	Top                          int
	Ratio                        float64 // a view's width to its height (0: 1, a square)
	PeerRatio                    float64 // the peer's, in a shape of their own (0: as Ratio)
}

// ratios are our view's shape and the peer's.
func (m CallMargins) ratios() (self, peer float64) {
	if self = m.Ratio; self <= 0 {
		self = 1
	}
	if peer = m.PeerRatio; peer <= 0 {
		peer = self
	}
	return self, peer
}

// rowsOf is the rows of a view cols wide, in its shape.
func rowsOf(cols int, ratio float64) float64 { return float64(cols) * CellWidthToHeight / ratio }

// colsOf is the columns of a view rows tall, in its shape.
func colsOf(rows int, ratio float64) int { return int(float64(rows) / CellWidthToHeight * ratio) }

// WindowCall is Say's window's (a computer's, a tablet's): the views side
// by side, the chat across under them.
var WindowCall = CallMargins{Border: 2, Side: 4, Gap: 5, Separator: 2, Framed: true}

// CallPlaces are a call screen's parts, each the cells of what is in it,
// without its frame (the frame goes round it), counted from 1 as a terminal
// counts: the views, their captions under them, the route and the ping, the
// chat (from its first row to the line typed in), as wide as the views
// together. Whoever draws a part fills its place; no one works places out
// for itself. A phone's chat may go past the screen's rows: it is scrolled
// to.
type CallPlaces struct {
	Self, Peer Rect
	Captions   [2]Rect // a row under each view, as wide as it
	Ping       Rect    // a row: between the captions, or between the views one under the other
	Chat       Rect
	Stacked    bool // the views one under the other
}

// chatLeast is the chat's fewest rows on a computer: three of talk, a blank
// one, the line typed in.
const chatLeast = 5

// CallLayout lays a call screen of cols x rows cells out with the margins
// m: the views squares, or as m.Ratio and m.PeerRatio say (as near as cells
// go; as wide as one another, side by side their captions on one row), the chat
// in the rows left.
// The views are side by side, the chat across under them; on a screen so
// narrow and tall that they go one under the other at its full width, with
// the chat under them, they do. false: no room for it.
func CallLayout(cols, rows int, m CallMargins) (CallPlaces, bool) {
	if m.Stacked {
		if m.Shown > 0 {
			rows = m.Shown
		}
		return phoneLayout(cols, rows, m)
	}
	side, ok := sideLayout(cols, rows, m)
	if col, fits := columnLayout(cols, rows, m); fits && col.Self.Cols > side.Self.Cols {
		return col, true
	}
	return side, ok
}

// sideLayout: the views side by side, the chat across under them.
func sideLayout(cols, rows int, m CallMargins) (CallPlaces, bool) {
	var p CallPlaces
	width, height := cols-2*m.Side, rows-2*m.Border
	if width <= 0 || height <= 0 || width-m.Gap < 4 {
		return p, false
	}
	// Panes are at most as tall as their shape (a square: with cells twice
	// as tall as wide, twice as many columns as rows). A short screen makes
	// them wider.
	paneCols := (width - m.Gap) / 2
	if m.MaxCols > 0 {
		paneCols = min(paneCols, m.MaxCols)
	}
	frame := m.frame()
	paneRows := height - (frame + 1 + m.Separator + chatLeast + frame) // under them: their caption, the chat
	if m.MaxRows > 0 {
		paneRows = min(paneRows, m.MaxRows)
	}
	self, peer := m.ratios()
	selfRows := min(paneRows, int(math.Round(rowsOf(paneCols, self))))
	peerRows := min(paneRows, int(math.Round(rowsOf(paneCols, peer))))
	paneRows = max(selfRows, peerRows)
	if min(selfRows, peerRows) < 1 || paneCols < 1 {
		return p, false
	}
	// The panes centred: an odd column left over goes between them.
	gap := m.Gap + (width-m.Gap-2*paneCols)&1
	top, left := m.Border+1, m.Side+1+max(0, (width-(2*paneCols+gap))/2)
	p.Self = Rect{Row: top + paneRows - selfRows, Col: left, Cols: paneCols, Rows: selfRows}
	p.Peer = Rect{Row: top + paneRows - peerRows, Col: left + paneCols + gap, Cols: paneCols, Rows: peerRows}
	caption := top + paneRows + frame
	p.Captions = [2]Rect{under(p.Self, caption), under(p.Peer, caption)}
	p.Ping = Rect{Row: caption, Col: left + paneCols, Cols: gap, Rows: 1}
	p.Chat = Rect{Row: caption + 1 + m.Separator, Col: left, Cols: 2*paneCols + gap}
	p.Chat.Rows = rows - m.Border - frame - p.Chat.Row + 1
	return p, p.Chat.Rows >= 1
}

// columnLayout: the views one under the other, as wide as the screen lets
// them be, the chat as wide under them in all the rows left. false: no room
// for them so.
func columnLayout(cols, rows int, m CallMargins) (CallPlaces, bool) {
	width := cols - 2*m.Side
	if m.MaxCols > 0 {
		width = min(width, m.MaxCols)
	}
	self, peer := m.ratios()
	high := func(ratio float64) int { return int(math.Round(rowsOf(width, ratio))) }
	if least := min(self, peer); m.MaxRows > 0 && high(least) > m.MaxRows {
		width = colsOf(m.MaxRows, least)
	}
	views := [2]int{high(self), high(peer)}
	if m.MaxRows > 0 {
		views = [2]int{min(views[0], m.MaxRows), min(views[1], m.MaxRows)}
	}
	if width < 1 || min(views[0], views[1]) < 1 {
		return CallPlaces{}, false
	}
	p := column(m.Border+1, (cols-width)/2+1, width, views, m.Separator, m.frame())
	p.Chat.Rows = rows - m.Border - m.frame() - p.Chat.Row + 1
	return p, p.Chat.Rows >= chatLeast
}

// frame is the rows a part's frame takes above it, and below.
func (m CallMargins) frame() int {
	if m.Framed {
		return 1
	}
	return 0
}

// under is a row as wide as r.
func under(r Rect, row int) Rect { return Rect{Row: row, Col: r.Col, Cols: r.Cols, Rows: 1} }

// column puts the views, cols wide, each its rows high, one under the other from top, left:
// each with its caption under its frame (frame rows), the route and the
// ping on the row between; the chat as wide under them, separator rows from
// the last caption, its rows still to be set.
func column(top, left, cols int, views [2]int, separator, frame int) CallPlaces {
	p := CallPlaces{Stacked: true}
	p.Self = Rect{Row: top, Col: left, Cols: cols, Rows: views[0]}
	p.Captions[0] = under(p.Self, top+views[0]+frame)
	p.Ping = under(p.Self, p.Captions[0].Row+1)
	p.Peer = Rect{Row: p.Ping.Row + 1 + frame, Col: left, Cols: cols, Rows: views[1]}
	p.Captions[1] = under(p.Peer, p.Peer.Row+views[1]+frame)
	p.Chat = Rect{Row: p.Captions[1].Row + 1 + separator, Col: left, Cols: cols}
	return p
}

// phoneLayout is a phone's: a column with the window's margins, in the
// screen's middle with the chat on it; the chat as wide as the views, a square at most, as tall
// as there is room for; none for three rows of it: past the screen's end,
// scrolled to.
func phoneLayout(cols, rows int, m CallMargins) (CallPlaces, bool) {
	frame := m.frame()
	above := max(m.Border, m.Top)
	width, room := cols-2*m.Side, rows-above-m.Border
	around := 3*frame + 3 // the views' frames between, their captions, the ping
	self, peer := m.ratios()
	views := [2]int{int(math.Round(rowsOf(width, self))), int(math.Round(rowsOf(width, peer)))}
	if self == peer {
		views[0] = min(views[0], (room-around)/2)
		views[1] = views[0]
		width = min(width, colsOf(views[0], self))
	} else if views[0]+views[1] > room-around { // as wide as both of them go under one another
		width = min(width, int(float64(room-around)/(rowsOf(1, self)+rowsOf(1, peer))))
		views[0] = int(rowsOf(width, self))
		views[1] = min(int(rowsOf(width, peer)), room-around-views[0])
	}
	if width < 1 || min(views[0], views[1]) < 1 {
		return CallPlaces{}, false
	}
	used := views[0] + views[1] + around
	square := int(float64(width) * CellWidthToHeight)
	chatRows := min(square, room-used-m.Separator-frame)
	top := above + 1
	if chatRows < 3 {
		chatRows = min(square, room)
	} else {
		top += max(0, (room-used-m.Separator-chatRows-frame)/2)
	}
	p := column(top, (cols-width)/2+1, width, views, m.Separator, frame)
	p.Chat.Rows = chatRows
	return p, true
}
