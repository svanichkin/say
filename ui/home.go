package ui

import (
	"fmt"
	"github.com/svanichkin/say/api"
	"github.com/svanichkin/say/hud"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/keys"
)

// The home screen: Say waiting for a call, its contacts and its settings as
// a menu of columns, as SSHS draws its list. The column being chosen in is
// in the middle of the screen, its chosen line always on the middle row:
// the arrows move the list under it. The column it was opened from stands
// to its left (only the item chosen there bright, in the chosen line's
// colour; a long name runs off the left edge), and what the chosen item
// opens is shown faint to the right.

// homeColumn is a column as this drawing shows it: its items as they read
// now (a first press's Confirm, a flash), the one chosen, those blinking
// gone this moment.
type homeColumn struct {
	keys  []string
	items []api.Item
	cur   int
	gone  map[int]bool
}

type homeClickArea struct {
	row, c0, c1 int // 1-based row, columns c0..c1
	level, item int // the column (len(stack): the faint one to the right)
}

// home is the menu of the window and the terminal: its model (desk/model:
// the core's menu through api, what the user does in it), and what this
// view keeps of its drawing.
var home struct {
	sync.Mutex
	m      *model.Menu
	shown  bool
	clicks []homeClickArea

	// What this drawing shows, taken from the model as it begins.
	stack   []homeColumn
	editing bool   // the chosen field is being typed in
	edit    string // what is typed

	drawn    []string // the path of the column drawn last in the middle (nil: none yet)
	drawnW   int      // its width: the slide
	animFrom int      // the columns' offset as the slide began (cells)
	animAt   time.Time
	shift    int // the offset of this drawing
}

// StartHome shows the core's menu (api.StartMenu made it) in the window or
// the terminal; quit is what x on the first column does (nil: no x there,
// nothing to close). The files to choose are the window's chooser's
// (SetChooseFile, before).
func StartHome(quit func()) {
	m := model.NewMenu(nil)
	m.Changed = RequestRedraw
	m.Show = ShowHome
	m.Sound = playMenuSound
	if pixelMode {
		m.ChooseFile = chooser()
	}
	if quit != nil {
		m.Close = quit
	} else {
		m.NoClose()
	}
	home.Lock()
	old := home.m
	home.m, home.drawn = m, nil
	home.Unlock()
	if old != nil {
		old.Stop()
	}
	RequestRedraw()
}

// StopHome: the window shows the menu no more.
func StopHome() {
	home.Lock()
	m := home.m
	home.m = nil
	home.Unlock()
	if m != nil {
		m.Stop()
	}
	RequestRedraw()
}

// UseHome: the user acts in the window (shown): the menu's answers come
// here.
func UseHome() {
	if m := homeModel(); m != nil {
		m.Use()
	}
}

func homeModel() *model.Menu {
	home.Lock()
	defer home.Unlock()
	return home.m
}

// ShowHome shows the home screen when there is no call (false: the status
// screen, while a call is dialled).
func ShowHome(on bool) {
	home.Lock()
	home.shown = on
	m := home.m
	home.Unlock()
	if m != nil {
		m.SetVisible(on) // a call: what was heard as the cursor was on it stops
	}
	RequestRedraw()
}

// HomeGo shows the menu's column at keys (from the first column down).
func HomeGo(keys ...string) {
	if m := homeModel(); m != nil {
		m.Go(keys)
	}
}

// HomeHoversDone waits for what the cursor's moves told the core to be
// done (a voice heard as it is chosen).
func HomeHoversDone() {
	if m := homeModel(); m != nil {
		m.HoversDone()
	}
}

// homeCurrent is the item chosen in the column on top (false: none).
func homeCurrent(m *model.Menu) (api.Item, bool) {
	cs := m.Columns()
	top := cs[len(cs)-1]
	if top.Cur < 0 || top.Cur >= len(top.Items) {
		return api.Item{}, false
	}
	return top.Items[top.Cur], true
}

// homeFieldChosen reports whether the home screen's chosen item is a
// field: its cursor blinks.
func homeFieldChosen() bool {
	if !HomeShown() {
		return false
	}
	it, ok := homeCurrent(homeModel())
	return ok && it.Field != nil
}

// HomeShown reports whether the home screen is what the screen shows.
func HomeShown() bool {
	if api.ChatConnected() || ringingOn() {
		return false
	}
	home.Lock()
	defer home.Unlock()
	return home.shown && home.m != nil
}

// homeStatus is where a call dialled from the menu is (its lines; "":
// none), for the status screen.
func homeStatus() string {
	m := homeModel()
	if m == nil {
		return ""
	}
	text, _ := m.Status()
	return text
}

// homeKey is a key while the home screen is shown: the model's.
func homeKey(r rune) {
	m := homeModel()
	if m == nil {
		return
	}
	noteTyped() // the cursor shows while keys are pressed
	switch r {
	case keys.Up:
		m.Up()
	case keys.Down:
		m.Down()
	case keys.Left, keys.Esc:
		m.Back()
	case 0x7f, 0x08:
		m.Backspace()
	case '\r', '\n':
		m.Enter()
	case keys.Right:
		if it, ok := homeCurrent(m); ok && it.Field == nil {
			m.Enter()
		}
	default:
		if r < 0x20 || unicode.IsControl(r) || keys.Special(r) {
			return
		}
		m.Type(r)
	}
}

// homePaste is a paste while the home screen is shown: into the field
// chosen, else an address to call.
func homePaste(s string) {
	if m := homeModel(); m != nil {
		m.Paste(s)
	}
}

// homeClick is a click while the home screen is shown: an item in the
// middle is chosen and done, one to the left goes back to its column, one
// to the right opens the chosen item at it; elsewhere, a field typed in is
// left.
func homeClick(col, row int) {
	home.Lock()
	m, level, item := home.m, -1, -1
	for _, a := range home.clicks {
		if a.row == row && col >= a.c0 && col <= a.c1 {
			level, item = a.level, a.item
			break
		}
	}
	home.Unlock()
	if m == nil {
		return
	}
	if level < 0 {
		m.Away()
		return
	}
	m.ClickIn(level, item)
}

var chooseFile atomic.Pointer[func(kind string, done func(path string))]

// SetChooseFile is the system's chooser of files for the window (nil:
// a path typed, as a terminal's); before StartHome.
func SetChooseFile(f func(kind string, done func(path string))) {
	if f == nil {
		chooseFile.Store(nil)
		return
	}
	chooseFile.Store(&f)
}

func chooser() func(kind string, done func(path string)) {
	if f := chooseFile.Load(); f != nil {
		return *f
	}
	return nil
}

// homeChooses reports whether the item's value is a file chosen by the
// system's chooser (the window's; a terminal types its path): an item,
// not a field typed in.
func homeChooses(it api.Item) bool {
	return it.Field != nil && it.Field.Choose != "" && it.Field.Submit && pixelMode && chooser() != nil
}

// homeSnapshotLocked takes what this drawing shows from the model: its
// columns, the field typed in.
func homeSnapshotLocked() {
	m := home.m
	home.stack = home.stack[:0]
	for l, c := range m.Columns() {
		home.stack = append(home.stack, homeColumnOf(m, l, c))
	}
	_, home.edit, home.editing = m.Editing()
}

// homeColumnOf is column l as it reads now: an item reading other than its
// own (a first press's Confirm, a flash) shows that, as text.
func homeColumnOf(m *model.Menu, l int, c model.Column) homeColumn {
	col := homeColumn{keys: c.Keys, items: make([]api.Item, len(c.Items)), cur: c.Cur}
	for i, it := range c.Items {
		text, gone := m.Shown(l, it)
		if gone {
			if col.gone == nil {
				col.gone = map[int]bool{}
			}
			col.gone[i] = true
		}
		if text != homeOwnText(it) {
			it.Text, it.Field = text, nil
		}
		col.items[i] = it
	}
	return col
}

// homeOwnText is what an item reads of itself: < and x, a field's value
// (its placeholder while empty), its text.
func homeOwnText(it api.Item) string {
	switch {
	case model.Sign(it) != "":
		return model.Sign(it)
	case it.Field != nil && it.Field.Value == "":
		return it.Field.Placeholder
	case it.Field != nil:
		return it.Field.Value + it.Field.Suffix
	}
	return it.Text
}

// The columns slide when one is opened (from where it was shown, to the
// right, into the middle) or closed (back out to the right): homeAnimTime
// long, slowing down, a cell at a time.
const homeAnimTime = 180 * time.Millisecond

// homeSlideLocked starts the slide when the middle column is one opened
// from the last drawn (by the way from its centre to the new one's) or the
// one it was opened from (back); a jump elsewhere is shown at once.
func homeSlideLocked() {
	top := home.stack[len(home.stack)-1]
	w := homeColumnWidth(top.items)
	if was := home.drawn; was != nil {
		switch {
		case len(top.keys) == len(was)+1 && slices.Equal(top.keys[:len(was)], was):
			startAnimLocked(home.drawnW/2 + homeGap() + w/2)
		case len(was) == len(top.keys)+1 && slices.Equal(was[:len(top.keys)], top.keys):
			startAnimLocked(-(w/2 + homeGap() + home.drawnW/2))
		}
	}
	home.drawn, home.drawnW = append([]string{}, top.keys...), w
}

// startAnimLocked starts the columns d cells off (right for d > 0) and
// redraws them as they come back, until they are in place.
func startAnimLocked(d int) {
	home.animFrom, home.animAt = d, time.Now()
	go func() {
		t := time.NewTicker(16 * time.Millisecond)
		defer t.Stop()
		end := time.After(homeAnimTime + 20*time.Millisecond)
		for {
			select {
			case <-t.C:
				RequestRedraw()
			case <-end:
				RequestRedraw()
				return
			}
		}
	}()
}

// homeShiftLocked is how far off the columns are now (cells).
func homeShiftLocked() int {
	el := time.Since(home.animAt)
	if home.animFrom == 0 || el >= homeAnimTime {
		return 0
	}
	p := float64(el) / float64(homeAnimTime)
	left := (1 - p) * (1 - p) * (1 - p) // ease out: fast, then slower
	return int(math.Round(float64(home.animFrom) * left))
}

// homeDashRows are the rows (counted as a frame's Divider: the first item's
// is from) a dashed line goes across the top of in the window: each block
// set apart from those above it, but the one under the line above + < x.
func homeDashRows(items []api.Item, from int) []int {
	var rows []int
	sep := navFrom(items)
	for i, it := range items {
		if it.Apart && i > 0 && i != sep {
			rows = append(rows, from+homeSlot(items, i))
		}
	}
	return rows
}

// navFrom is where a column's last items, + and < and x, begin, a line
// drawn above them; -1 when the column has none, or nothing else.
func navFrom(items []api.Item) int { return model.NavFrom(items) }

// homeSlot is where item i of a column is drawn, counted in rows from its
// first: the line above + and < and x takes a row in a terminal; the window
// draws it between two rows (none taken).
func homeSlot(items []api.Item, i int) int {
	slot, width := 0, -1
	for k := 0; k < i && k < len(items); k++ {
		if items[k].Picture && width < 0 {
			width = homeColumnWidth(items)
		}
		slot += homeSpan(items[k], width)
	}
	if pixelMode {
		return slot
	}
	// A terminal has no room between rows: the dashed line over a block set
	// apart takes a row of its own, as the line above + < x does.
	sep := navFrom(items)
	for k := 1; k <= i && k < len(items); k++ {
		if items[k].Apart && k != sep {
			slot++
		}
	}
	if sep >= 0 && i >= sep {
		return slot + 1
	}
	return slot
}

// homePadCols and homePadRows are the blank inside a menu's frame round
// its items. The window as its call screen's status (statusPadCols): three
// cells each side; above and below it gives half a row itself
// (hud.ContentFrameOf, as round every content), none here. A terminal, whose frame's lines take cells
// of their own: two cells each side, no rows.
func homePadCols() int {
	if pixelMode {
		return 2 // a cell seen between the frame's line and the text (the line takes one)
	}
	return 1 // a terminal: a cell each side, as the classic menu's
}

func homePadRows() int { return 0 }

// homeGap is the blank between two columns' items: their frames' padding
// and lines, a space each side of the arrow between them (│ → │).
func homeGap() int { return 5 + 2*homePadCols() }

// renderHomeScreen draws the menu.
func renderHomeScreen(cols, rows int) string {
	home.Lock()
	defer home.Unlock()
	beginScreen(screenHome, cols, rows)
	paneCache.reset()
	statusClickClearAreas()

	var out strings.Builder
	writeFramePrefix(&out, true)
	appendBorderClear(&out, cols, rows)
	if termHUD {
		h := newHUDCanvas()
		if gfxHUD {
			gfxBegin()
			gfxBorder()
		}
		hudWindowBorder(h, cols, rows)
		if gfxHUD {
			h.blank()
		}
		h.draw(outAt(&out))
	}
	home.clicks = home.clicks[:0]
	if home.m == nil {
		return out.String()
	}
	homeSnapshotLocked()
	homeSlideLocked()
	home.shift = homeShiftLocked()
	defer func() { home.shift = 0 }()

	top, bottom := termBorder+1, rows-termBorder
	mid := (top + bottom) / 2
	centre := (cols + 1) / 2
	level := len(home.stack) - 1
	cur := home.stack[level]
	var chosen api.Item
	if cur.cur < len(cur.items) {
		chosen = cur.items[cur.cur]
	}
	tint := api.ChatColour()                     // the frames and the chosen line of every window without video (CLAUDE.md, Интерфейс 9)
	block := homeChosen(homePlate(chosen, tint)) // the chosen line's: its text's colour
	// The blocks of the columns around the middle one, left and right, are
	// grey, as faint text: only the middle one is what Enter does.
	muted := homeChosen(homeFaintColour)

	// Each column's chosen item is a block as wide as the column, in the
	// chosen line's colour, on the middle row; its text stays where the
	// column's other items are. Between the blocks, in the blank, an arrow.
	var blocks [][2]int                                      // left to right
	drawBlock := func(l, r int, style string, rows ...int) { // on the middle row; rows: from it, as many (a picture's)
		n := 1
		if len(rows) > 0 {
			n = rows[0]
		}
		for k := range n {
			if mid+k <= bottom {
				homePut(&out, mid+k, l, cols, strings.Repeat(" ", max(0, r-l+1)), style)
			}
		}
	}
	// Each column in a frame a cell out of its items' rows, first to last,
	// and its block's cells l..r (homeframe.go: drawn as the window draws
	// its frames, from the column's seed); the lines past the screen's top
	// or bottom are not drawn. The line above + and < and x joins the
	// frame's sides.
	drawFrame := func(items []api.Item, cur, l, r int, style string, colour [3]int, seed uint64) {
		homeMenuFrame(&out, items, cur, l, r, mid, top, bottom, cols, style, colour, seed)
	}
	// The middle column, centred; our camera's picture over it, both
	// centred then.
	width := homeColumnWidth(cur.items)
	left := centre - width/2
	if home.m.Camera() {
		if cc, cr, m, ok := homeCamPlace(cur.items, cur.cur, width, top, bottom); ok {
			mid = m
			writeHomeCam(&out, mid-homeSlot(cur.items, cur.cur), left+width/2, cc, cr, cols)
		}
	}
	for i, it := range cur.items {
		row := mid + homeSlot(cur.items, i) - homeSlot(cur.items, cur.cur)
		if (row < top && !it.Picture) || row > bottom {
			continue
		}
		if it.Picture { // the person's picture, the column's width, rows tall
			span := homeSpan(it, width)
			plate := (*[3]int)(nil)
			if i == cur.cur {
				drawBlock(left-homePadCols(), left+width-1+homePadCols(), block, span)
				p := homePlate(it, tint)
				plate = &p
			}
			c := tint
			if framed() {
				c = api.BrickColour(tint)
			}
			writeHomePicture(&out, it, row, left, width, span, top, bottom, cols, c, plate)
			for k := range span {
				home.clicks = append(home.clicks, homeClickArea{row + k, left + home.shift, left + width - 1 + home.shift, level, i})
			}
			continue
		}
		text, style := homeLine(it, i == cur.cur, true, tint)
		x := centre - hud.TextWidth(text)/2
		if homeAvatarOn(it) {
			x = homeAvatarText(it, left)
		}
		if homeIconWidth(it) > 0 || homeArrowOn(it) {
			x = left
		}
		if cx, ok := homeChoiceX(it, left); ok && homeChoices(cur.items) && !homeAvatarOn(it) {
			x = cx // a column of choices: the names in line under the marks
		}
		if i == cur.cur {
			drawBlock(left-homePadCols(), left+width-1+homePadCols(), block)
		}
		if cur.gone[i] {
			continue // to fill, blinking: gone this moment
		}
		homePut(&out, row, x, cols, text, style)
		putTick(&out, it, text, row, x, cols, style, i == cur.cur)
		if homeAvatarOn(it) {
			c := tint
			if framed() {
				c = api.BrickColour(tint)
			}
			writeHomeAvatar(&out, it, row, left+width-3, cols, style, c)
		}
		if homeIconWidth(it) > 0 {
			ic := style
			if i != cur.cur && framed() {
				ic = homeFg(api.BrickColour(tint))
			}
			writeHomeIcon(&out, it, row, homeIconCol(it, text, left, width), cols, ic)
		}
		if homeArrowOn(it) {
			ic := style
			if i != cur.cur && framed() {
				ic = homeFg(api.BrickColour(tint))
			}
			homePut(&out, row, left+width-1, cols, ">", ic)
		}
		home.clicks = append(home.clicks, homeClickArea{row, max(1, x) + home.shift, x + hud.TextWidth(text) - 1 + home.shift, level, i})
	}
	middle := [2]int{left, left + width - 1}
	// Each frame in its chosen line's block's colour: the middle one's the
	// chosen item's (it changes with it), the side ones' grey.
	drawFrame(cur.items, cur.cur, left, left+width-1, homeFg(tint), tint, api.MenuSeed(cur.keys))

	// The columns it was opened from, to the left: each its block homeGap()
	// blank from the next, its items centred in it, running off the left
	// edge.
	var before [][2]int
	right := left - 1 - homeGap() // the right end of the column's block
	for l := level - 1; l >= 0 && right > 1; l-- {
		col := home.stack[l]
		w := homeColumnWidth(col.items)
		edge := right - 1 // where its text ends
		for i, it := range col.items {
			row := mid + homeSlot(col.items, i) - homeSlot(col.items, col.cur)
			if (row < top && !it.Picture) || row > bottom {
				continue
			}
			if it.Picture {
				span := homeSpan(it, w)
				var plate *[3]int
				if i == col.cur {
					drawBlock(max(1, right-w+1-homePadCols()), right+homePadCols(), muted, span)
					plate = &homeFaintColour
				}
				writeHomePicture(&out, it, row, right-w+1, w, span, top, bottom, cols, homeFaintColour, plate)
				continue
			}
			text, style := homeLine(it, i == col.cur, false, tint)
			if i != col.cur {
				style = homeFaint()
			} else {
				style = muted
				drawBlock(max(1, right-w+1-homePadCols()), right+homePadCols(), muted)
			}
			// Centred in its column's block, as the middle column's are (a
			// name past the left edge is cut there).
			x := right - w + 1 + (w-hud.TextWidth(text))/2
			if homeIconWidth(it) > 0 {
				x = right - w + 1
				if right-1 >= 1 {
					writeHomeIcon(&out, it, row, homeIconCol(it, text, right-w+1, w), cols, style)
				}
			}
			if homeArrowOn(it) {
				x = right - w + 1
				if right >= 1 {
					homePut(&out, row, right, cols, ">", style)
				}
			}
			if cx, ok := homeChoiceX(it, right-w+1); ok && homeChoices(col.items) {
				x = cx // a column of choices: the names in line under the marks
			}
			if homeAvatarOn(it) {
				x = homeAvatarText(it, right-w+1)
				if right-2 >= 1 {
					writeHomeAvatar(&out, it, row, right-2, cols, style, homeFaintColour)
				}
			}
			homePut(&out, row, x, cols, text, style)
			home.clicks = append(home.clicks, homeClickArea{row, max(1, x) + home.shift, min(edge, x+hud.TextWidth(text)-1) + home.shift, l, i})
		}
		drawFrame(col.items, col.cur, right-w+1, right, homeFaint(), homeFaintColour, api.MenuSeed(col.keys))
		before = append([][2]int{{right - w + 1, right}}, before...)
		right -= w + homeGap()
	}
	blocks = append(append(blocks, before...), middle)

	// What the chosen item opens, faint, to the right (its block too).
	if c, ok := home.m.Next(); ok { // at the item it opens at; nothing when not to be chosen, a folder without folders
		next := homeColumnOf(home.m, level+1, c)
		w := homeColumnWidth(next.items)
		bl := left + width + homeGap()
		drawFrame(next.items, next.cur, bl, bl+w-1, homeFaint(), homeFaintColour, api.MenuSeed(next.keys))
		for i, it := range next.items {
			row := mid + homeSlot(next.items, i) - homeSlot(next.items, next.cur)
			if it.Picture {
				span := homeSpan(it, w)
				var plate *[3]int
				if row == mid {
					drawBlock(bl-homePadCols(), min(cols, bl+w-1+homePadCols()), muted, span)
					plate = &homeFaintColour
				}
				if bl+w-1 <= cols {
					writeHomePicture(&out, it, row, bl, w, span, top, bottom, cols, homeFaintColour, plate)
				}
				continue
			}
			text, style := homeText(it), homeFaint()
			x := bl + (w-hud.TextWidth(text))/2 // centred in its block
			if homeAvatarOn(it) {
				x = homeAvatarText(it, bl)
			}
			if homeIconWidth(it) > 0 || homeArrowOn(it) {
				x = bl
			}
			if cx, ok := homeChoiceX(it, bl); ok && homeChoices(next.items) && !homeAvatarOn(it) {
				x = cx
			}
			if row < top || row > bottom || x > cols {
				continue
			}
			if row == mid {
				style = muted
				drawBlock(bl-homePadCols(), min(cols, bl+w-1+homePadCols()), muted)
			}
			if hud.TextWidth(text) > cols-x+1 {
				text = hud.TextTruncate(text, cols-x+1)
			}
			homePut(&out, row, x, cols, text, style)
			if homeAvatarOn(it) && bl+w-1 <= cols {
				writeHomeAvatar(&out, it, row, bl+w-3, cols, style, homeFaintColour)
			}
			if homeIconWidth(it) > 0 && bl+w-1 <= cols {
				writeHomeIcon(&out, it, row, homeIconCol(it, text, bl, w), cols, style)
			}
			if homeArrowOn(it) && bl+w-1 <= cols {
				homePut(&out, row, bl+w-1, cols, ">", style)
			}
			home.clicks = append(home.clicks, homeClickArea{row, x + home.shift, x + hud.TextWidth(text) - 1 + home.shift, level + 1, i})
		}
		if next.cur < len(next.items) && bl+1+home.shift <= cols { // not to a block off the screen
			blocks = append(blocks, [2]int{bl, bl + w - 1})
		}
	}

	// The arrows, in the blank between blocks, as the menu's text.
	for k := 0; k+1 < len(blocks); k++ {
		if at := (blocks[k][1] + blocks[k+1][0]) / 2; at > blocks[k][1] && at < blocks[k+1][0] {
			homePut(&out, mid, at, cols, "→", homeNormal())
		}
	}
	out.WriteString("\x1b[0m")
	return out.String()
}

// homeMark is the mark before an item's text, a cell and a space: ✓ the
// one chosen of its kind (as the call's menu marks what is on), ● a person
// online; "" none.
func homeMark(it api.Item) string { return model.Mark(it) }

// homeMenuFrame frames a menu's column (the home screen's, a call view's):
// its items' rows, the chosen one (cur) on row mid, and its block's cells
// l..r, with the padding round them (homePadCols, homePadRows); a
// terminal draws it in lines from seed
// (homeframe.go), the window as its panes' (OSC 5581), the line above +
// and < and x with it. Rows past top and bottom are not drawn.
func homeMenuFrame(out *strings.Builder, items []api.Item, cur, l, r, mid, top, bottom, cols int, style string, colour [3]int, seed uint64) {
	n := len(items)
	if n == 0 {
		return
	}
	fs := frameLinesOf(seed, false, false)
	first := mid - homeSlot(items, cur)
	last := first + homeSlot(items, n-1) + homeSpan(items[n-1], -1) - 1
	// The frame round the items and their padding.
	l, r, first, last = l-homePadCols(), r+homePadCols(), first-homePadRows(), last+homePadRows()
	w := max(0, r-l+1)
	if pixelMode {
		// The window draws the frame itself, as its panes' (OSC 5581),
		// the line above + and < and x with it.
		divider := 0
		if sep := navFrom(items); sep >= 0 {
			divider = homePadRows() + homeSlot(items, sep) + 1
		}
		writePixelMenu(out, first, l+home.shift, w, last-first+1, seed, colour, divider, homeDashRows(items, homePadRows()+1))
		return
	}
	if first-1 >= top {
		homePut(out, first-1, l-1, cols, string(fs.corner(0))+fs.hLine(0, w)+string(fs.corner(1)), style)
	}
	if last+1 <= bottom {
		homePut(out, last+1, l-1, cols, string(fs.corner(3))+fs.hLine(2, w)+string(fs.corner(2)), style)
	}
	across := homeLines(items, first+homePadRows(), w)
	h := float64(last - first + 1)
	for row := max(top, first); row <= min(bottom, last); row++ {
		at := (float64(row-first) + 0.5) / h
		lw, rw := fs.weight(3, at), fs.weight(1, at)
		if line, ok := across[row]; ok { // joined to the sides (├ ┤ by their weight)
			homePut(out, row, l-1, cols, string(leftTs[lw])+line+string(rightTs[rw]), style)
			continue
		}
		homePut(out, row, l-1, cols, string(vLines[lw]), style)
		homePut(out, row, r+1, cols, string(vLines[rw]), style)
	}
}

// homeLines are a column's lines across in a terminal (the window draws
// its own), w cells, by their rows (first: the first item's): above + and
// < and x whole, over a block set apart dashed; each on the row homeSlot
// keeps free above its item.
func homeLines(items []api.Item, first, w int) map[int]string {
	lines := map[int]string{}
	sep := navFrom(items)
	for i := 1; i < len(items); i++ {
		switch {
		case i == sep:
			lines[first+homeSlot(items, i)-1] = strings.Repeat("─", w)
		case items[i].Apart:
			lines[first+homeSlot(items, i)-1] = strings.Repeat("- ", (w+1)/2)[:w] // plain hyphens: every terminal's font has them
		}
	}
	return lines
}

// homeText is an item's text as shown when not chosen (its mark before it).
func homeText(it api.Item) string {
	if m := homeMark(it); m != "" {
		return m + " " + homeTextPlain(it)
	}
	return homeTextPlain(it)
}

// homeCloseColour is a lone x's orange in every menu (it closes, hangs up,
// cancels; x with words, Decline, is red); homeRedColour, what deletes and who is not there.
var (
	homeCloseColour = api.Orange
	homeRedColour   = api.Red
)

// putTick colours the mark of an item of the active menu (the middle
// column, a call view's) drawn at row, x with style (its block's background
// kept): green; and x, red. The side columns' marks are as grey as their
// text.
// The chosen item's marks (on its block) are its text's colour.
func putTick(out *strings.Builder, it api.Item, text string, row, x, cols int, style string, chosen bool) {
	put := func(m string, c [3]int) {
		if chosen {
			return
		}
		homePut(out, row, x, cols, m, style+homeFg(c))
	}
	if it.Close && text == "x" {
		put("x", homeCloseColour)
		return
	}
	if it.Danger {
		put(text, homeRedColour)
		return
	}
	if it.Bottom && text == "+" { // adds: green
		put("+", api.Green)
		return
	}
	if m := homeMark(it); m != "" && strings.HasPrefix(text, m+" ") {
		c := api.Green
		switch {
		case it.Mark != "":
			c = markColour(it)
		case it.Offline:
			c = homeRedColour
		case it.Here:
			c = homeHereColour // this device's grey
		}
		put(m, c)
	}
}

func homeTextPlain(it api.Item) string {
	switch {
	case it.Back:
		return "<"
	case it.Close:
		return "x"
	case it.Field != nil && it.Field.Value == "":
		return it.Field.Placeholder
	case it.Field != nil:
		return it.Field.Value + it.Field.Suffix
	case it.Text == api.Trash && !pixelMode:
		return "−" // a terminal: its own font would draw the trash can as a picture
	}
	return it.Text
}

// homeLine is an item's text and style: chosen in the middle column it is
// on its block (homePlate). A field chosen there shows what is typed and
// the chat's blinking cursor, no placeholder.
func homeLine(it api.Item, chosen, middle bool, tint [3]int) (string, string) {
	text := homeText(it)
	if chosen && middle && it.Field != nil && !(homeChooses(it) && !home.editing) { // no placeholder: what is typed and the cursor
		value := it.Field.Value + it.Field.Suffix
		if home.editing {
			value = home.edit
		}
		return value + inputCursor(), homeChosen(homePlate(it, tint))
	}
	if chosen && middle {
		return text, homeChosen(homePlate(it, tint)) // on its block: where the others are
	}
	if chosen {
		return text, homeChosen(tint)
	}
	if middle && framed() {
		// The active menu's text is its frame's colour inverted
		// (BrickColour), as the status's in its frame; a field's
		// placeholder too: it reads as a menu item.
		return text, homeFg(api.BrickColour(tint))
	}
	return text, homeNormal()
}

// homePlate is the colour of the chosen line's block in an active menu:
// its mark's colour where it has one (a red ● red, a green ✓ or ● green;
// CLAUDE.md, Интерфейс 9), else its text's: x's and −'s red, +'s green, the other items'
// their frame's colour inverted (BrickColour); a terminal without frames,
// whose text is its own colour, the frame's.
func homePlate(it api.Item, tint [3]int) [3]int {
	switch {
	case it.Close:
		return homeCloseColour
	case it.Danger, it.Offline:
		return homeRedColour
	case it.Bottom && it.Text == "+":
		return api.Green
	case it.Mark != "":
		return markColour(it) // a call view's ✓, x, →
	case it.Tick, it.Online:
		return api.Green
	case framed():
		return api.BrickColour(tint)
	}
	return tint
}

// homeColumnWidth is the widest item of a column (the padding is round it).
func homeColumnWidth(items []api.Item) int {
	w := 0
	for _, it := range items {
		if it.Picture {
			continue // as wide as the others make the column
		}
		extra := 0
		if _, ok := homeChoiceX(it, 0); ok && homeMark(it) == "" && !homeAvatarOn(it) && homeChoices(items) {
			extra = 2 // where a tick would be
		}
		w = max(w, hud.TextWidth(homeText(it))+homeAvatarWidth(it)+homeIconWidth(it)+homeArrowWidth(it)+extra)
	}
	for _, it := range items {
		if it.Field != nil { // a field's cursor, chosen
			w = max(w, hud.TextWidth(homeText(it))+1)
		}
	}
	if home.editing {
		w = max(w, hud.TextWidth(home.edit)+1) // its cursor
	}
	// A sign alone under the line (+ ⧉ 🗑 < x, a cell each) in the middle
	// cell: the column as many cells as leave one there.
	if w%2 == 0 && slices.ContainsFunc(items, func(it api.Item) bool {
		return (it.Bottom || it.Back || it.Close) && hud.TextWidth(homeText(it))%2 == 1
	}) {
		w++
	}
	return homePictureWidth(items, w)
}

func homePut(out *strings.Builder, row, col, cols int, text, style string) {
	text = strings.Map(func(r rune) rune { // a name from a card is text, never a terminal's sequence
		if r < 0x20 || (r >= 0x7f && r < 0xa0) {
			return -1
		}
		return r
	}, text)
	col += home.shift // the columns sliding (the lock is held)
	if col > cols || text == "" {
		return
	}
	if col < 1 {
		text = hud.TextTail(text, hud.TextWidth(text)+col-1)
		col = 1
	}
	if hud.TextWidth(text) > cols-col+1 {
		text = hud.TextTruncate(text, cols-col+1)
	}
	fmt.Fprintf(out, "\x1b[%d;%dH\x1b[0m%s%s\x1b[0m", row, col, style, text)
}

// homeNormal, homeFaint and homeChosen are the styles of a line.
func homeNormal() string {
	if !framed() {
		return ""
	}
	return homeFg(homeNormalColour)
}

// homeNormalColour is the menu's text colour.
var homeNormalColour = [3]int{215, 215, 215}

// homeFaintColour is faint text's colour (and the side columns' blocks').
var homeFaintColour = [3]int{70, 70, 76}

func homeFaint() string {
	if !framed() {
		return "\x1b[2m"
	}
	return homeFg(homeFaintColour)
}

// homeChosen is the chosen line: on its colour, in black on a light one
// (yellow, cyan, green) and in white on a dark one.
func homeChosen(c [3]int) string {
	if ansiColors() {
		p := ansiPalette[nearestPlain(c[0], c[1], c[2], 16)]
		if p := ansiPalette[nearestPlain(c[0], c[1], c[2], 8)]; luma(p) > homeLightBg {
			return "\x1b[" + string(appendANSIBg(nil, p)) + ";22;30m"
		}
		return "\x1b[" + string(appendANSIBg(nil, p)) + ";1;37m"
	}
	if luma(c) > homeLightBg {
		return fmt.Sprintf("\x1b[48;2;%d;%d;%dm\x1b[1m\x1b[38;2;0;0;0m", c[0], c[1], c[2])
	}
	return fmt.Sprintf("\x1b[48;2;%d;%d;%dm\x1b[1m\x1b[38;2;255;255;255m", c[0], c[1], c[2])
}

// homeLightBg is the luma (luma's scale, 0..255000) above which a colour
// is light: white text on it does not read.
const homeLightBg = 135000

func homeFg(c [3]int) string {
	if ansiColors() {
		p := ansiPalette[nearestPlain(c[0], c[1], c[2], 16)]
		return "\x1b[" + string(appendANSIFg(nil, p)) + "m"
	}
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", c[0], c[1], c[2])
}

// dialing reports whether a call is being dialled (its status shows x).
func dialing() bool {
	_, ok := callView().Dialing()
	return ok || shotDialing.Load()
}

// shotDialing: a screenshot's call being dialled (ShotDialing).
var shotDialing atomic.Bool

// ShotDialing draws the status as of a call being dialled, its x (for
// screenshots: none is).
func ShotDialing(on bool) { shotDialing.Store(on) }

// cancelDial cancels the call being dialled (Esc, x on its status, the
// window closed); none: nothing.
func cancelDial() {
	if dialing() {
		go hangUp()
	}
}

// hangUp cancels the call dialled (a test's own in its place).
var hangUp = api.HangUp

// markColour is an item's own mark's colour.
func markColour(it api.Item) [3]int {
	var c [3]int
	copy(c[:], it.MarkColour)
	return c
}

// ---- the menus' sounds (tones/menu.go) ----

// menuSound plays a menu's sound by name (SetMenuSound); nil: none.
var menuSound struct {
	sync.Mutex
	play func(name string)
}

// SetMenuSound is how the menus' sounds are played (nil: silent).
func SetMenuSound(play func(name string)) {
	menuSound.Lock()
	menuSound.play = play
	menuSound.Unlock()
}

func playMenuSound(name string) {
	menuSound.Lock()
	play := menuSound.play
	menuSound.Unlock()
	if play != nil {
		play(name)
	}
}

// homeHereColour is this device's ● (it is not called).
var homeHereColour = [3]int{128, 128, 128}
