package hud

import "testing"

// Every screen's parts, at every size it can have: the chat as wide as the
// views together, each caption as wide as its view, nothing over anything
// else or its frame, all on the screen.
func TestCallLayoutPlaces(t *testing.T) {
	for name, m := range map[string]CallMargins{
		"window":                WindowCall,
		"window, golden":        {Border: 2, Side: 4, Gap: 5, Separator: 2, Framed: true, Ratio: 1.618},
		"window, a tall peer":   {Border: 2, Side: 4, Gap: 5, Separator: 2, Framed: true, PeerRatio: 1 / 1.618},
		"terminal, a wide peer": {Border: 1, Side: 1, Gap: 1, Separator: 1, MaxCols: 160, MaxRows: 80, Ratio: 1 / 1.618, PeerRatio: 1.618},
		"terminal, golden":      {Border: 1, Side: 1, Gap: 1, Separator: 1, MaxCols: 160, MaxRows: 80, Ratio: 1.618},
		"terminal, framed":      {Border: 2, Side: 4, Gap: 4, Separator: 1, Framed: true, MaxCols: 160, MaxRows: 80},
		"terminal, unframed":    {Border: 1, Side: 1, Gap: 1, Separator: 1, MaxCols: 160, MaxRows: 80},
	} {
		stacked := 0
		for cols := 30; cols <= 400; cols += 3 {
			for rows := 20; rows <= 240; rows += 3 {
				p, ok := CallLayout(cols, rows, m)
				if !ok {
					continue
				}
				bad := func(what string) { t.Errorf("%s %dx%d: %s: %+v", name, cols, rows, what, p) }
				right := func(r Rect) int { return r.Col + r.Cols }
				below := func(r Rect) int { return r.Row + r.Rows }
				if p.Chat.Col != p.Self.Col || right(p.Chat) != right(p.Peer) {
					bad("the chat is not as wide as the views")
				}
				if p.Self.Cols != p.Peer.Cols || m.PeerRatio == 0 && p.Self.Rows != p.Peer.Rows {
					bad("the views differ")
				}
				for i, v := range []Rect{p.Self, p.Peer} {
					if c := p.Captions[i]; c.Col != v.Col || c.Cols != v.Cols || c.Row != below(v)+m.frame() || c.Rows != 1 {
						bad("a caption is not its view's")
					}
				}
				if p.Self.Col <= m.Side || right(p.Peer) > cols-m.Side+1 || p.Self.Row <= m.Border || below(p.Chat)+m.frame() > rows-m.Border+1 {
					bad("over the margins")
				}
				if p.Chat.Row < below(p.Captions[1])+m.frame() {
					bad("the chat's frame is over the captions")
				}
				if p.Stacked {
					stacked++
					if p.Ping.Row != below(p.Captions[0]) || p.Peer.Row < below(p.Ping)+m.frame() || p.Chat.Rows < chatLeast {
						bad("the column's parts are over one another")
					}
				} else if p.Ping.Col != right(p.Self) || right(p.Ping) != p.Peer.Col {
					bad("the ping is not between the views")
				}
			}
		}
		if stacked == 0 {
			t.Errorf("%s: never one under the other", name)
		}
	}
}

// One under the other only on a narrow and tall screen.
func TestCallLayoutChoosesTheColumn(t *testing.T) {
	m := CallMargins{Border: 2, Side: 4, Gap: 4, Separator: 1, Framed: true, MaxCols: 160, MaxRows: 80}
	for _, c := range []struct {
		cols, rows int
		stacked    bool
	}{{120, 40, false}, {83, 57, false}, {82, 50, false}, {200, 60, false}, {80, 80, false}, {500, 230, false}, {50, 70, true}, {60, 90, true}} {
		if p, ok := CallLayout(c.cols, c.rows, m); !ok || p.Stacked != c.stacked {
			t.Errorf("%dx%d: stacked %v (ok %v), want %v", c.cols, c.rows, p.Stacked, ok, c.stacked)
		}
	}
}

// The views are in the shape asked where there is room, on a phone too, and
// leave the chat more.
func TestCallLayoutRatio(t *testing.T) {
	for _, c := range []struct {
		cols, rows int
		stacked    bool
	}{{120, 90, false}, {50, 72, false}, {42, 60, true}} {
		square := CallMargins{Border: 2, Side: 4, Gap: 5, Separator: 2, Framed: true, Stacked: c.stacked}
		wide := square
		wide.Ratio = 1.618
		p, ok := CallLayout(c.cols, c.rows, wide)
		q, _ := CallLayout(c.cols, c.rows, square)
		if got := float64(p.Self.Cols) * CellWidthToHeight / float64(p.Self.Rows); !ok || got < 1.5 || got > 1.75 {
			t.Errorf("%dx%d: a view %dx%d cells, %.2f as wide as tall", c.cols, c.rows, p.Self.Cols, p.Self.Rows, got)
		}
		if p.Self.Rows >= q.Self.Rows && p.Self.Cols <= q.Self.Cols {
			t.Errorf("%dx%d: no smaller than a square: %+v, %+v", c.cols, c.rows, p.Self, q.Self)
		}
	}
}

// A phone keeps the window's margins round its views, and what the system
// covers at the top clear.
func TestPhoneMargins(t *testing.T) {
	for i, ratio := range []float64{1, 1.618, 1, 1 / 1.618} {
		peer := []float64{0, 0, 1.618, 1.618}[i]
		for cols := 40; cols <= 47; cols++ {
			for rows := 40; rows <= 52; rows++ {
				m := WindowCall
				m.Stacked, m.Ratio, m.PeerRatio, m.Top = true, ratio, peer, rows%3*2 // none, less than the margin, more
				p, ok := CallLayout(cols, rows, m)
				last := p.Captions[1].Row
				if p.Chat.Row != last+1+m.Separator {
					t.Errorf("%dx%d: the chat on row %d, the caption over it on %d", cols, rows, p.Chat.Row, last)
				}
				if !ok || p.Self.Col <= m.Side || p.Self.Col+p.Self.Cols-1 > cols-m.Side || p.Self.Row <= max(m.Border, m.Top) || last > rows-m.Border || peer > 0 && p.Self.Rows <= p.Peer.Rows {
					t.Errorf("%dx%d, %.2f as wide as tall: over the margins: %+v", cols, rows, ratio, p)
				}
			}
		}
	}
}
