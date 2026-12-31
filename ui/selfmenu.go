package ui

import (
	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
	"strings"
	"sync"

	"github.com/svanichkin/say/desk/model"
)

// A click on the self view opens a menu in its place: the microphone and the
// camera, each on (a green tick) or off (a red cross), and hanging up (x, as
// every menu's x closes it). The marks are the home
// screen's characters, a cell each, never emoji.
// A click on the peer's view opens its menu: its sound and its video (not
// shown: its pane loses the signal, the noise then the test card). A click on an item does it and closes the
// menu; a click anywhere else only closes it. What is off shows under the
// pane in place of its rate (AMUTE, VMUTE).

// callView is the call's views' menus (desk/model: the core's through
// api): which is open, its item chosen, what the user does in it.
var gridCall struct {
	sync.Mutex
	current *model.Call
}

func callView() *model.Call {
	gridCall.Lock()
	defer gridCall.Unlock()
	if gridCall.current == nil {
		gridCall.current = model.NewCallWithChanges(RequestRedraw)
	}
	return gridCall.current
}

// menuHits are where the last drawn menu's items are, for clicks.
var menuHits struct {
	sync.Mutex
	items []menuHit
}

// menuHit is an item's row (1-based cells) across the pane.
type menuHit struct {
	row, left, cols int
	do              func()
}

// menuOpen reports whether a menu is open (ours or the peer view's).
func menuOpen() bool { return callView().Pane() != model.None }

func selfMenuOpen() bool { return callView().Pane() == model.Self }

func peerMenuOpen() bool { return callView().Pane() == model.Peer }

// setSelfMenu opens our view's menu, or closes whichever is open.
func setSelfMenu(open bool) { setMenu(open, model.Self) }

// setPeerMenu opens the peer view's menu, or closes whichever is open.
func setPeerMenu(open bool) { setMenu(open, model.Peer) }

func setMenu(open bool, p model.Pane) {
	if !open {
		p = model.None
		menuHits.Lock()
		menuHits.items = nil
		menuHits.Unlock()
	}
	callView().Open(p)
}

// selfMenuClick handles a click while the menu is open: the item under it
// is done, and the menu closes either way.
func selfMenuClick(col, row int) {
	menuHits.Lock()
	var do func()
	for _, it := range menuHits.items {
		if row == it.row && col >= it.left && col < it.left+it.cols {
			do = it.do
		}
	}
	menuHits.items = nil
	menuHits.Unlock()
	if do != nil {
		do()
		return
	}
	callView().Close()
}

// writeSelfMenu draws our menu over the self pane (its cells, 1-based), in
// place of its video, and keeps where its items are for clicks.
func writeSelfMenu(cv *canvas, slot hud.Rect) {
	if p, items, cur := callView().Menu(); p == model.Self {
		writeMenu(cv, slot, items, cur, look.Self(), false)
	}
}

// writePeerMenu draws the peer view's menu over its pane.
func writePeerMenu(cv *canvas, slot hud.Rect) {
	if p, items, cur := callView().Menu(); p == model.Peer {
		writeMenu(cv, slot, items, cur, look.Peer(), true)
	}
}

// writeMenu draws items over a pane in place of its video, by the menus'
// rules (CLAUDE.md, «Интерфейс»): the pane's own frame is the menu's (no
// frame in a frame); the items centred across it, a cell of padding at
// least each side, a row above and below, the rows centred when it is
// taller; the chosen item (the arrows move it) on a block of the view's
// colour from side to side; each item's mark before it; hanging up (x, in
// red, as every menu's) under a line across, joined to the frame's sides. It keeps where the items are
// for clicks.
func writeMenu(cv *canvas, slot hud.Rect, col []menus.Item, cur int, accent [3]int, peer bool) {
	var layout homeLayout
	if slot.Cols <= 0 || slot.Rows <= 0 || len(col) == 0 {
		return
	}
	top, left := slot.Row, slot.Col
	right, bottom := left+slot.Cols-1, top+slot.Rows-1
	n := layout.homeSlot(col, len(col)-1) + 1 // rows, the line's among them in a terminal
	first := top + max(min(homePadRows(), max(0, slot.Rows-n)), (slot.Rows-n)/2)
	sepRow := 0
	if sep := model.NavFrom(col); sep >= 0 {
		sepRow = first + layout.homeSlot(col, sep)
		if !pixelMode {
			sepRow-- // the line's own row, above
		}
	}
	if pixelMode {
		// The window keeps the pane (its frame) with no video under it,
		// and draws the line across it, along the top of hanging up.
		divider := 0
		if sepRow > 0 {
			divider = sepRow - top + 1
		}
		_, round := faceAt(peer).Shape(1, 0) // the view's shape, as with the video
		writePixelPane(cv, nil, slot, peer, round, look.Edge{}, look.Shine{}, true, divider, layout.homeDashRows(col, first-top+1))
	}
	blank := strings.Repeat(" ", slot.Cols)
	for r := 0; r < slot.Rows; r++ {
		cv.at(top+r, left).ink(resetInk).text(blank)
	}
	if gfxHUD { // in the image, with the pane's frame
		gfxLines(peer, max(0, sepRow-top+1), layout.homeDashRows(col, first-top))
	} else if !pixelMode {
		for row, line := range layout.homeLines(col, first, slot.Cols) { // above hanging up, over a block set apart
			if row > bottom {
				continue
			}
			homePut(cv, row, left, right, line, homeFg(accent))
			if hudVideoMask != nil { // joined to the frame's sides (├ ┤ by their weight)
				hudVideoMask.tee(row, left-1, true, accent)
				hudVideoMask.tee(row, right+1, false, accent)
			}
		}
	}
	var hits []menuHit
	for i, it := range col {
		row := first + layout.homeSlot(col, i)
		if row > bottom {
			break
		}
		text, style := layout.homeLine(it, i == cur, true, accent)
		text = hud.TextTruncate(text, max(1, slot.Cols-2*homePadCols()))
		x := left + (slot.Cols-hud.TextWidth(text))/2
		if i == cur {
			homePut(cv, row, left, right, blank, homeChosen(homePlate(it, accent)))
		}
		homePut(cv, row, x, right, text, style)
		putTick(cv, it, text, row, x, right, style, i == cur)
		hits = append(hits, menuHit{row: row, left: left, cols: slot.Cols, do: func() { callView().Do(i) }})
	}
	cv.ink(resetInk)
	menuHits.Lock()
	menuHits.items = hits
	menuHits.Unlock()
}

// The captions' switches: where the last drawn captions' sound and video
// parts are (captionHits), for clicks.
var captionSwitches struct {
	sync.Mutex
	hits []menuHit
}

func setCaptionHits(hits []menuHit) {
	captionSwitches.Lock()
	captionSwitches.hits = hits
	captionSwitches.Unlock()
}

// captionHits adds a caption's sound part a and video part v (as written in
// caption at span, its columns on row) with what a click on each does.
func captionHits(hits []menuHit, row int, span [2]int, caption, a, v string, doA, doV func()) []menuHit {
	caption = sanitizeLine(caption)
	off := strings.LastIndex(caption, a+" "+v)
	if off < 0 || span[1] <= span[0] {
		return hits
	}
	ac := span[0] + hud.TextWidth(caption[:off])
	vc := ac + hud.TextWidth(a) + 1
	if vc+hud.TextWidth(v) > span[1] {
		return hits // cut short: not all of it shown
	}
	return append(hits, menuHit{row: row, left: ac, cols: hud.TextWidth(a), do: doA},
		menuHit{row: row, left: vc, cols: hud.TextWidth(v), do: doV})
}

// captionClick does the switch under a click on a caption (false: none).
func captionClick(col, row int) bool {
	captionSwitches.Lock()
	var do func()
	for _, h := range captionSwitches.hits {
		if row == h.row && col >= h.left && col < h.left+h.cols {
			do = h.do
		}
	}
	captionSwitches.Unlock()
	if do == nil {
		return false
	}
	do()
	return true
}
