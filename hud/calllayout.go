package hud

import "math"

// CellWidthToHeight is a cell's width to its height: a cell is twice as
// tall as wide.
const CellWidthToHeight = 0.5

// CallMargins are a call screen's room in cells: Border rows above and
// below, Side columns left and right, Gap columns between the views side
// by side, Separator rows between their captions and the chat; Framed: the
// window's frames (a row under the views for their frames, one under the
// chat's); MaxCols, MaxRows: a view at most (0: no limit). Stacked: a
// phone's, the views one under the other (the rest is not used then);
// Shown: its rows shown of a screen taller than them (the chat under them,
// scrolled to; 0: all of them).
type CallMargins struct {
	Border, Side, Gap, Separator int
	Framed                       bool
	MaxCols, MaxRows             int
	Stacked                      bool
	Shown                        int
}

// WindowCall is Say's window's (a computer's, a tablet's): the views side
// by side, the chat across under them.
var WindowCall = CallMargins{Border: 2, Side: 4, Gap: 5, Separator: 2, Framed: true}

// CallPlaces are where a call screen's parts are, in cells counted from 1
// as a terminal counts: the views, their captions' rows, the route and the
// ping's place, the chat (from its first row to the line typed in, the
// columns its frame is round). A chat whose Row is past the screen's rows
// is under the screen (a phone's: scrolled to).
type CallPlaces struct {
	Self, Peer Rect
	Captions   [2]int // the row under each view its caption is on
	Ping       Rect   // a row: the ping in its middle
	Chat       Rect
	Gap        int // the columns between the views side by side
}

// CallLayout lays a call screen of cols x rows cells out with the margins
// m: the views squares (as near as cells go), the chat in the rows left.
// false: no room for it.
func CallLayout(cols, rows int, m CallMargins) (CallPlaces, bool) {
	if m.Stacked {
		if m.Shown > 0 {
			rows = m.Shown
		}
		return stackedLayout(cols, rows)
	}
	var p CallPlaces
	width, height := cols-2*m.Side, rows-2*m.Border
	if width <= 0 || height <= 0 || width-m.Gap < 4 {
		return p, false
	}
	// Panes are at most square: with cells twice as tall as wide, a pane
	// has twice as many columns as rows. Under them: the caption, the
	// separator, three rows of chat, the line; the window has a row more
	// under the panes' frames, a wider separator and a row under the
	// chat's frame. A short screen makes them wider than square.
	paneCols := (width - m.Gap) / 2
	if m.MaxCols > 0 {
		paneCols = min(paneCols, m.MaxCols)
	}
	reserved := 7
	if m.Framed {
		reserved += 1 + (m.Separator - 1) + 1
	}
	paneRows := height - reserved
	if m.MaxRows > 0 {
		paneRows = min(paneRows, m.MaxRows)
	}
	paneRows = min(paneRows, int(math.Round(float64(paneCols)*CellWidthToHeight)))
	if paneRows < 1 || paneCols < 1 {
		return p, false
	}
	// The panes centred: an odd column left over goes between them.
	p.Gap = m.Gap + (width-m.Gap-2*paneCols)&1
	left, top := m.Side+1, m.Border+1
	videoLeft := left + max(0, (width-(2*paneCols+p.Gap))/2)
	p.Self = Rect{Row: top, Col: videoLeft, Cols: paneCols, Rows: paneRows}
	p.Peer = Rect{Row: top, Col: videoLeft + paneCols + p.Gap, Cols: paneCols, Rows: paneRows}
	caption := top + paneRows
	if m.Framed {
		caption++ // a row for the bottom of the panes' frames
	}
	p.Captions = [2]int{caption, caption}
	p.Ping = Rect{Row: caption, Col: videoLeft + paneCols, Cols: p.Gap, Rows: 1} // in the gap
	chatTop := caption + 1 + m.Separator
	input := rows - m.Border
	if m.Framed {
		input-- // room under the chat's frame
	}
	p.Chat = Rect{Row: chatTop, Col: left, Cols: width, Rows: input - chatTop + 1}
	return p, p.Chat.Rows >= 1
}

// stackedLayout is a phone's: the views squares as wide as the screen less
// a frame's room each side, one under the other, each with its caption on
// the row under its frame, the route and the ping between them; the chat a
// square as the views, smaller only to fit; no room for three rows of it,
// under the screen, as far from the views as they are apart. All in the
// screen's middle.
func stackedLayout(cols, rows int) (CallPlaces, bool) {
	var p CallPlaces
	side := cols - 2
	vrows := min(int(float64(side)*CellWidthToHeight), (rows-7)/2)
	side = min(side, int(float64(vrows)/CellWidthToHeight))
	if side < 1 || vrows < 1 {
		return p, false
	}
	left := (cols-side)/2 + 1
	used := 2*vrows + 7 // each view, its caption two rows under it, the ping between
	chatRows := min(vrows, rows-used-4)
	under := chatRows < 3
	if under {
		chatRows = min(vrows, rows-4)
	} else {
		used += chatRows + 3
	}
	top := max(1, (rows-used)/2+1) + 1
	p.Self = Rect{Row: top, Col: left, Cols: side, Rows: vrows}
	p.Peer = Rect{Row: top + vrows + 4, Col: left, Cols: side, Rows: vrows}
	p.Captions = [2]int{p.Self.Row + vrows + 1, p.Peer.Row + vrows + 1}
	p.Ping = Rect{Row: p.Self.Row + vrows + 2, Col: left, Cols: side, Rows: 1}
	p.Chat = Rect{Row: p.Peer.Row + vrows + 4, Col: left, Cols: side, Rows: chatRows}
	if under {
		p.Chat.Row = max(rows+1, p.Chat.Row)
	}
	return p, true
}
