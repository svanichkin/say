package ui

import (
	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/internal/actions"
	"github.com/svanichkin/say/internal/uiprobe"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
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
	items []menus.Item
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

	drawn      []string // the path of the column drawn last in the middle (nil: none yet)
	drawnW     int      // its width: the slide
	drawnShift int      // horizontal adjustment of the previous column
	animFrom   int      // the columns' offset as the slide began (cells)
	animAt     time.Time
	anim       *time.Timer
}

// homeLayout contains the columns and edit state for one rendering. The
// input model, animation timer and click dispatch stay with the host.
type homeLayout struct {
	// What this drawing shows, taken from the model as it begins.
	stack   []homeColumn
	editing bool   // the chosen field is being typed in
	edit    string // what is typed
	cursor  int

	menuShift     int // leave room for the QR preview on a narrow screen
	termQR        terminalQR
	mediaWidth    int // fitted to the grid before the column slides into view
	next          *homeColumn
	camera, whole bool
	from          int
	at            time.Time
}

// StartHome shows the core's menu (menus.StartMenu made it) in the window or
// the terminal; quit is what x on the first column does (nil: no x there,
// nothing to close). The files to choose are the window's chooser's
// (SetChooseFile, before).
func StartHome(quit func()) {
	uiprobe.Home.Inc()
	m := model.NewClassicMenu()
	m.Changed = RequestRedraw
	m.Show = ShowHome
	m.Sound = playMenuSound
	if pixelMode {
		m.ChooseFile = chooser()
		m.Chooses = func(kind string) bool { return kind == "image" || kind == "folder" || kind == "pairing" } // a window's files: no contacts, no settings
	}
	if quit != nil {
		m.Close = quit
	} else {
		m.NoClose()
	}
	home.Lock()
	old := home.m
	stopAnimLocked()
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
	home.clicks, home.drawn = nil, nil
	stopAnimLocked()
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
	if !on {
		stopAnimLocked()
	}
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

// HomeNavigation takes a detached copy before retiring the view.
func HomeNavigation() model.Navigation {
	if m := homeModel(); m != nil {
		return m.Navigation()
	}
	return model.Navigation{}
}

// RestoreHome never submits an unfinished field when changing views.
func RestoreHome(nav model.Navigation) {
	if m := homeModel(); m != nil {
		m.Restore(nav)
	}
}

// HomeAt is the keys of the menu's column on top, from the first column down
// (none: the first).
func HomeAt() []string {
	m := homeModel()
	if m == nil {
		return nil
	}
	cs := m.Columns()
	return cs[len(cs)-1].Keys
}

// HomeHoversDone waits for what the cursor's moves told the core to be
// done (a voice heard as it is chosen).
func HomeHoversDone() {
	if m := homeModel(); m != nil {
		m.HoversDone()
	}
}

// homeCurrent is the item chosen in the column on top (false: none).
func homeCurrent(m *model.Menu) (menus.Item, bool) {
	cs := m.Columns()
	top := cs[len(cs)-1]
	if top.Cur < 0 || top.Cur >= len(top.Items) {
		return menus.Item{}, false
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
	return ok && model.Types(it)
}

// HomeShown reports whether the home screen is what the screen shows.
func HomeShown() bool {
	if api.ChatConnected() || ringingOn() {
		return false
	}
	if _, on := joinShown(); on {
		return false // the menu once Say is in the network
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
	case keys.Left:
		if !m.Slide(-1) {
			m.Back()
		}
	case keys.Esc:
		m.Back()
	case 0x7f, 0x08:
		m.Backspace()
	case '\r', '\n':
		m.Enter()
	case keys.Right:
		if m.Slide(1) {
			return
		}
		if it, ok := homeCurrent(m); ok && it.Field == nil {
			if it.About {
				m.Further() // Enter does it, → tells about it
			} else {
				m.Enter()
			}
		}
	default:
		if r < 0x20 || unicode.IsControl(r) || keys.Special(r) {
			return
		}
		m.Type(r)
	}
}

// MenuTakesKeys reports whether a menu is what the keys move in: the home
// screen's, or a call view's. A finger's swipes are its arrows then, and a
// tap is on its chosen item (TapMenu).
func MenuTakesKeys() bool { return HomeShown() || api.ChatConnected() && menuOpen() }

// TapMenu is a finger's tap anywhere while a menu takes the keys: on its
// chosen item. keyboard: that is a line typed in, the phone's keyboard comes
// up for it; with it up already (typing), the tap is Enter.
func TapMenu(typing bool) (keyboard bool) {
	if !HomeShown() {
		KeyInput('\r')
		return false
	}
	field := func() bool {
		it, ok := homeCurrent(homeModel())
		return ok && model.Types(it) && !homeChooses(it)
	}
	if field() && !typing {
		return true
	}
	KeyInput('\r')
	return HomeShown() && field()
}

// homePaste is a paste while the home screen is shown: into the field
// chosen, else an address to call.
func homePaste(s string) {
	if m := homeModel(); m != nil {
		m.Paste(s)
	}
}

// Only the pairing menu keeps the rows fixed for pointer selection.
// Hovering never enters a column or triggers its action.
func hoverPairing(col, row int) {
	home.Lock()
	m := home.m
	level := len(home.drawn)
	i := -1
	if home.shown && m != nil && slices.Equal(home.drawn, []string{"settings", "sync", "+"}) {
		for _, hit := range home.clicks {
			if hit.level == level && hit.row == row && col >= hit.c0 && col <= hit.c1 {
				i = hit.item
				break
			}
		}
	}
	home.Unlock()
	if i < 0 {
		return
	}
	cs := m.Columns()
	if len(cs) == level+1 && inlinePairing(cs[level].Items) {
		m.Choose(i)
	}
}

// homeClick is a click while the home screen is shown: an item in the
// middle is chosen and done, one to the left goes back to its column, one
// to the right opens the chosen item at it; elsewhere, a field typed in is
// left.
func homeClick(col, row int) {
	home.Lock()
	m, level, item, from := home.m, -1, -1, 0
	for _, a := range home.clicks {
		if a.row == row && col >= a.c0 && col <= a.c1 {
			level, item, from = a.level, a.item, a.c0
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
	if cs := m.Columns(); level == len(cs)-1 && item < len(cs[level].Items) && model.Slides(cs[level].Items[item]) {
		// A slider: where its bar is clicked; its name or its number, chosen.
		if at := col - from - hud.TextWidth(cs[level].Items[item].Field.Placeholder) - 1; at >= 0 && at < model.SlideCells {
			m.SlideAt(item, at)
		} else {
			m.Choose(item)
		}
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
func homeChooses(it menus.Item) bool {
	return it.Field != nil && it.Field.Choose != "" && it.Field.Submit && pixelMode && chooser() != nil
}

func readHomeLayout(m *model.Menu) homeLayout {
	if m == nil {
		return homeLayout{}
	}
	snapshot := m.Snapshot()
	layout := homeLayout{editing: snapshot.Navigation.Editing, edit: snapshot.Navigation.Text, cursor: snapshot.Navigation.Cursor, camera: m.Camera(), whole: m.Whole()}
	for l, c := range snapshot.Columns {
		layout.stack = append(layout.stack, homeColumnOf(m, l, c))
	}
	if c, ok := m.Next(); ok {
		next := homeColumnOf(m, len(layout.stack), c)
		layout.next = &next
	}
	return layout
}

// homeColumnOf is column l as it reads now: an item reading other than its
// own (a first press's Confirm, a flash) shows that, as text.
func homeColumnOf(m *model.Menu, l int, c model.Column) homeColumn {
	col := homeColumn{keys: c.Keys, items: make([]menus.Item, len(c.Items)), cur: c.Cur}
	for i, it := range c.Items {
		text, gone := m.Shown(l, it)
		if it.Busy {
			m.Turn() // its sign turns (writeHomeIcon)
		}
		if gone {
			if col.gone == nil {
				col.gone = map[int]bool{}
			}
			col.gone[i] = true
		}
		if text != model.Reads(it) {
			it.Text, it.Field = text, nil
		}
		col.items[i] = it
	}
	return col
}

// The frame used to be seeded by the contact name as well as the UID.
// Keep that appearance independent of keys used to restore selection.
func (layout *homeLayout) frameSeed(col homeColumn) uint64 {
	path := col.keys
	for i, key := range col.keys {
		if i >= len(layout.stack) {
			break
		}
		parent := layout.stack[i]
		if parent.cur >= 0 && parent.cur < len(parent.items) {
			if item := parent.items[parent.cur]; item.Key == key && item.FrameKey != "" {
				path = slices.Clone(path)
				path[i] = item.FrameKey
			}
		}
	}
	return look.MenuSeed(path)
}

// The columns slide when one is opened (from where it was shown, to the
// right, into the middle) or closed (back out to the right): homeAnimTime
// long, slowing down, a cell at a time.
const homeAnimTime = 180 * time.Millisecond

// homeSlideLocked starts the slide when the middle column is one opened
// from the last drawn (by the way from its centre to the new one's) or the
// one it was opened from (back); a jump elsewhere is shown at once.
func homeSlideLocked(layout *homeLayout) {
	if len(layout.stack) == 0 {
		return
	}
	top := layout.stack[len(layout.stack)-1]
	w := layout.homeColumnWidth(top.items)
	if was := home.drawn; was != nil {
		switch {
		case len(top.keys) == len(was)+1 && slices.Equal(top.keys[:len(was)], was):
			startAnimLocked(home.drawnW - home.drawnW/2 + homeGap() + w/2 + home.drawnShift - layout.menuShift)
		case len(was) == len(top.keys)+1 && slices.Equal(was[:len(top.keys)], top.keys):
			startAnimLocked(-(w - w/2 + homeGap() + home.drawnW/2) + home.drawnShift - layout.menuShift)
		}
	}
	home.drawnShift = layout.menuShift
	home.drawn, home.drawnW = append([]string{}, top.keys...), w
}

// startAnimLocked starts the columns d cells off (right for d > 0) and
// redraws them as they come back, until they are in place.
func startAnimLocked(d int) {
	stopAnimLocked()
	if windowHidden.Load() {
		return
	}
	home.animFrom, home.animAt = d, time.Now()
	const tick = 16 * time.Millisecond
	var timer *time.Timer
	timer = time.AfterFunc(tick, func() {
		home.Lock()
		defer home.Unlock()
		if home.anim != timer { // already replaced or detached
			return
		}
		RequestRedraw()
		if time.Since(home.animAt) >= homeAnimTime {
			stopAnimLocked()
			return
		}
		timer.Reset(tick)
	})
	home.anim = timer
}

func stopAnimLocked() {
	if home.anim != nil {
		home.anim.Stop()
		home.anim = nil
	}
	home.animFrom = 0
}

func (layout *homeLayout) offset(now time.Time) int {
	el := max(0, now.Sub(layout.at))
	if layout.from == 0 || el >= homeAnimTime {
		return 0
	}
	p := float64(el) / float64(homeAnimTime)
	left := (1 - p) * (1 - p) * (1 - p) // ease out: fast, then slower
	return int(math.Round(float64(layout.from) * left))
}

// homeDashRows are the rows (counted as a frame's Divider: the first item's
// is from) a dashed line goes across the top of in the window: each block
// set apart from those above it, but the one under the line above + < x.
func (layout homeLayout) homeDashRows(items []menus.Item, from int) []int {
	var rows []int
	sep := model.NavFrom(items)
	for i, it := range items {
		if it.Apart && i > 0 && i != sep {
			rows = append(rows, from+layout.homeSlot(items, i))
		}
	}
	return rows
}

// homeSlot is where item i of a column is drawn, counted in rows from its
// first: the line above + and < and x takes a row in a terminal; the window
// draws it between two rows (none taken).
func (layout homeLayout) homeSlot(items []menus.Item, i int) int {
	slot, width := 0, -1
	for k := 0; k < i && k < len(items); k++ {
		if items[k].Picture && width < 0 {
			width = layout.homeColumnWidth(items)
		}
		slot += layout.span(items[k], width)
	}
	if pixelMode {
		return slot
	}
	// A terminal has no room between rows: the dashed line over a block set
	// apart takes a row of its own, as the line above + < x does.
	sep := model.NavFrom(items)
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

// Size the QR once from the space next to its parent, even when open.
// Both sides of the slide must use the same square and navigation rows.
func (layout *homeLayout) fitMedia(cols, rows int) {
	if len(layout.stack) == 0 {
		return
	}
	layout.mediaWidth, layout.menuShift = 0, 0
	layout.termQR = terminalQR{}
	level := len(layout.stack) - 1
	items := layout.stack[level].items
	preview := layout.next != nil && (qrColumn(layout.next.items) || inviteTag(layout.next.items) != "")
	if preview {
		items = layout.next.items
		level++
	} else if !pixelMode && inlinePairing(items) {
		for _, it := range items {
			if it.HoverQR && it.QRTag != "" {
				free := rows - 2*termBorder - layout.homeSlot(items, len(items)-1) - 1 - 4
				layout.termQR = fitTerminalQR(it.QRTag, cols, rows, free)
				layout.termQR.lift = layout.qrClearance(level, free)
				break
			}
		}
		return
	} else if !qrColumn(items) && inviteTag(items) == "" {
		return
	}
	picture := items[0]
	available := rows - 2*termBorder - (len(items) - 1)
	if tag := inviteTag(items); tag != "" {
		picture = invitePicture(tag)
		available = rows - 2*termBorder - layout.homeSlot(items, len(items)-1) - 1 - inviteGap
	}
	width := min(41, cols-2*(termSide+homePadCols()))
	if !pixelMode {
		available -= 2 // top and bottom frame lines
		if qrColumn(items) {
			available-- // divider
		}
		layout.termQR = fitTerminalQR(picture.Avatar.Tag, cols, rows, available)
		width = layout.termQR.cols
		if inviteTag(items) != "" {
			layout.termQR.lift = layout.qrClearance(level, available)
		}
		if preview {
			parent := layout.homeColumnWidth(layout.stack[level-1].items)
			left := (cols+1)/2 - parent/2
			margin := termSide + homePadCols() + 1
			room := cols - margin + 1 - parent - homeGap()
			if room-margin-1 < width {
				// Only the action column has to fit beside the parent.
				// The code has its own pane above both columns.
				if room-margin-1 < 9 || qrColumn(items) {
					layout.next = nil
					return
				}
				width = room - margin - 1
				if width%2 == 0 {
					width--
				}
			}
			layout.menuShift = min(0, room-left-width)
		}
		layout.mediaWidth = width
		return
	}
	if level > 0 {
		parent := layout.homeColumnWidth(layout.stack[level-1].items)
		margin := termSide + homePadCols()
		left := (cols+1)/2 - parent/2
		room := cols - margin + 1 - parent - homeGap()
		// Keep the parent centred whenever possible. If the columns cannot
		// fit side by side, keep the full-size code accessible on Enter.
		if room-margin-1 < 9 {
			if preview {
				layout.next = nil
				return
			}
		} else {
			width = min(width, max(17, room-left), room-margin-1)
			if preview {
				layout.menuShift = min(0, room-left-width)
			}
		}
	}
	if width%2 == 0 {
		width--
	}
	for width > 1 && layout.span(picture, width) > available {
		width -= 2
	}
	layout.mediaWidth = max(1, width)
}

const inviteGap = 3 // two frame edges and a blank row, as for the camera

func inviteTag(items []menus.Item) string {
	for _, it := range items {
		if it.QRTag != "" && !it.HoverQR {
			return it.QRTag
		}
	}
	return ""
}

func invitePicture(tag string) menus.Item {
	return menus.Item{Picture: true, Avatar: &api.Avatar{UID: menus.MenuQR, Tag: tag}}
}

// The QR determines the selection row for the whole path, including
// when the column is still a preview. Never reset it between columns.
func (layout *homeLayout) mediaMid(col homeColumn, top, bottom int) (int, bool) {
	extra := 0
	if tag := inviteTag(col.items); tag != "" {
		extra = layout.span(invitePicture(tag), layout.mediaWidth) + inviteGap + layout.termQR.lift
	} else if !qrColumn(col.items) {
		return 0, false
	}
	height := extra + layout.homeSlot(col.items, len(col.items)-1) + 1
	first := top + max(0, (bottom-top+1-height)/2) + extra
	return first + layout.homeSlot(col.items, col.cur), true
}

func (layout *homeLayout) drawInviteQR(cv *canvas, col homeColumn, tag string, left, width, mid, top, bottom int, style ink, tint [3]int) {
	w := layout.mediaWidth
	if !pixelMode {
		w = layout.termQR.cols
	}
	x := left + (width-w)/2
	if !pixelMode {
		margin := termSide + homePadCols() + 1
		x = max(margin+1, min(x, cv.g.Cols-margin-w+1))
	}
	row := mid - layout.homeSlot(col.items, col.cur) - inviteGap - layout.termQR.lift - layout.span(invitePicture(tag), w)
	layout.drawQR(cv, col, tag, x, w, row, top, bottom, style, tint)
}

func (layout *homeLayout) drawQR(cv *canvas, col homeColumn, tag string, x, w, row, top, bottom int, style ink, tint [3]int) {
	picture := invitePicture(tag)
	span := layout.span(picture, w)
	layout.homeMenuFrame(cv, []menus.Item{picture}, 0, x, x+w-1, row, top, bottom, cv.g.Cols, style, tint, layout.frameSeed(col))
	if pixelMode {
		// The QR includes its quiet zone. Use all the cells of
		// the dedicated pane without changing the menu or its hit areas.
		cv.g.MarkAvatar(cells.Avatar{PaneQR: true, Key: photoKey(picture.Avatar), Ratio: 1,
			Row: row - 1, Col: x + cv.shift - 1 - homePadCols(), Cols: w + 2*homePadCols(), Rows: span})
		return
	}
	layout.termQR.draw(cv, row, x, w, span, top, bottom)
}

// Keep the pairing controls stationary while the highlighted row changes.
func inlinePairing(items []menus.Item) bool {
	return slices.ContainsFunc(items, func(it menus.Item) bool { return it.HoverQR || it.Camera && !it.Opens && !it.Off })
}

func qrColumn(items []menus.Item) bool {
	return len(items) > 0 && items[0].Picture && items[0].Avatar != nil && items[0].Avatar.UID == menus.MenuQR
}

// renderHomeScreen draws the menu.
func renderHomeScreen(cv *canvas, cols, rows int) {
	home.Lock()
	defer home.Unlock()
	statusClickClearAreas()

	layout := readHomeLayout(home.m)
	layout.fitMedia(cols, rows)
	homeSlideLocked(&layout)
	layout.from, layout.at = home.animFrom, home.animAt
	home.clicks = layout.draw(cv, time.Now())
}

func (layout *homeLayout) draw(cv *canvas, now time.Time) []homeClickArea {
	cols, rows := cv.g.Cols, cv.g.Rows
	var clicks []homeClickArea
	cv.clearAll()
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
		h.draw(cv)
	}
	if len(layout.stack) == 0 {
		return nil
	}
	cv.shift = layout.offset(now)
	defer func() { cv.shift = 0 }()

	top, bottom := termBorder+1, rows-termBorder
	mid := (top + bottom) / 2
	centre := (cols + 1) / 2
	level := len(layout.stack) - 1
	cur := layout.stack[level]
	var chosen menus.Item
	if cur.cur < len(cur.items) {
		chosen = cur.items[cur.cur]
	}
	tint := look.Chat()                          // the frames and the chosen line of every window without video (CLAUDE.md, Интерфейс 9)
	block := homeChosen(homePlate(chosen, tint)) // the chosen line's: its text's colour
	// The blocks of the columns around the middle one, left and right, are
	// grey, as faint text: only the middle one is what Enter does.
	muted := homeChosen(homeFaintColour)

	// Each column's chosen item is a block as wide as the column, in the
	// chosen line's colour, on the middle row; its text stays where the
	// column's other items are. Between the blocks, in the blank, an arrow.
	var blocks [][2]int                                   // left to right
	drawBlock := func(l, r int, style ink, rows ...int) { // on the middle row; rows: from it, as many (a picture's)
		n := 1
		if len(rows) > 0 {
			n = rows[0]
		}
		for k := range n {
			if mid+k <= bottom {
				homePut(cv, mid+k, l, cols, strings.Repeat(" ", max(0, r-l+1)), style)
			}
		}
	}
	// Each column in a frame a cell out of its items' rows, first to last,
	// and its block's cells l..r (homeframe.go: drawn as the window draws
	// its frames, from the column's seed); the lines past the screen's top
	// or bottom are not drawn. The line above + and < and x joins the
	// frame's sides.
	drawFrame := func(items []menus.Item, cur, l, r int, style ink, colour [3]int, seed uint64) {
		frameTop := top
		if top > termBorder+1 {
			// Reserve the first row beneath the QR for the menu border.
			frameTop--
		}
		layout.homeMenuFrame(cv, items, cur, l, r, mid, frameTop, bottom, cols, style, colour, seed)
	}
	// The middle column, centred; our camera's picture over it, both
	// centred then.
	width := layout.homeColumnWidth(cur.items)
	media := cur
	if layout.next != nil {
		media = *layout.next
	}
	if m, ok := layout.mediaMid(media, top, bottom); ok {
		mid = m
	}
	centre += layout.menuShift
	left := centre - width/2
	if tag := inviteTag(media.items); tag != "" {
		if layout.next == nil {
			layout.drawInviteQR(cv, cur, tag, left, width, mid, top, bottom, homeFg(tint), tint)
		} else {
			layout.drawInviteQR(cv, media, tag, left+width+homeGap(), layout.homeColumnWidth(media.items), mid, top, bottom, homeFaint(), homeFaintColour)
		}
		if !pixelMode {
			// Very long lists scroll below the QR, including their frames.
			top = mid - layout.homeSlot(media.items, media.cur) - layout.termQR.lift
		}
	}
	pairing := inlinePairing(cur.items)
	if pairing {
		if cc, cr, w, first, ok := layout.pairingPlace(cur.items, width, top, bottom); ok {
			mid = first + layout.homeSlot(cur.items, cur.cur)
			if chosen.Camera && !chosen.Off && cr > 0 {
				writeHomeCam(cv, first, left+width/2, cc, cr, cols, 0, true, now)
			} else if chosen.HoverQR && chosen.QRTag != "" && !chosen.Off {
				row := first - inviteGap - layout.termQR.lift - layout.span(invitePicture(chosen.QRTag), w)
				layout.drawQR(cv, cur, chosen.QRTag, left+(width-w)/2, w, row, top, bottom, homeFg(tint), tint)
				if !pixelMode {
					top = first - layout.termQR.lift
				}
			}
		}
	} else if layout.camera {
		ratio, round := homeCamShape(layout.whole)
		if cc, cr, under, m, ok := layout.homeCamPlace(cur.items, cur.cur, width, top, bottom, ratio); ok {
			mid = m
			writeHomeCam(cv, mid-layout.homeSlot(cur.items, cur.cur)-under, left+width/2, cc, cr, cols, round, layout.whole, now)
		}
	}
	for i, it := range cur.items {
		row := mid + layout.homeSlot(cur.items, i) - layout.homeSlot(cur.items, cur.cur)
		if (row < top && !it.Picture) || row > bottom {
			continue
		}
		if it.Picture { // the person's picture, the column's width, rows tall
			span := layout.span(it, width)
			plate := (*[3]int)(nil)
			if i == cur.cur {
				drawBlock(left-homePadCols(), left+width-1+homePadCols(), block, span)
				p := homePlate(it, tint)
				plate = &p
			}
			c := tint
			if framed() {
				c = look.Brick(tint)
			}
			layout.writePicture(cv, it, row, left, width, span, top, bottom, cols, c, plate)
			for k := range span {
				clicks = append(clicks, homeClickArea{row + k, left + cv.shift, left + width - 1 + cv.shift, level, i})
			}
			continue
		}
		text, style := layout.homeLine(it, i == cur.cur, true, tint)
		x := centre - hud.TextWidth(text)/2
		if homeAvatarOn(it) {
			x = homeAvatarText(it, left)
		}
		if homeIconWidth(it) > 0 || model.OpensFurther(it) {
			x = left
		}
		if cx, ok := homeChoiceX(it, left); ok && homeChoices(cur.items) && !homeAvatarOn(it) {
			x = cx // a column of choices: the names in line under the marks
		}
		// Validation may blink the row, but never hide its input or hint.
		if cur.gone[i] && model.Types(it) {
			style = homeFg(look.Red)
			if i == cur.cur {
				style = homeChosen(look.Red)
				block = style
			}
		}
		if i == cur.cur {
			drawBlock(left-homePadCols(), left+width-1+homePadCols(), block)
		}
		if cur.gone[i] && !model.Types(it) {
			continue
		}
		homePut(cv, row, x, cols, text, style)
		putTick(cv, it, text, row, x, cols, style, i == cur.cur)
		if homeAvatarOn(it) {
			c := tint
			if framed() {
				c = look.Brick(tint)
			}
			writeHomeAvatar(cv, it, row, left+width-3, cols, style, c)
		}
		if homeIconWidth(it) > 0 {
			ic := style
			if i != cur.cur && framed() {
				ic = homeFg(look.Brick(tint))
			}
			writeHomeIcon(cv, it, row, homeIconCol(it, text, left, width), cols, ic)
		}
		if model.OpensFurther(it) {
			ic := style
			if i != cur.cur && framed() {
				ic = homeFg(look.Brick(tint))
			}
			homePut(cv, row, left+width-1, cols, ">", ic)
		}
		if pairing {
			clicks = append(clicks, homeClickArea{row, left - homePadCols() + cv.shift, left + width - 1 + homePadCols() + cv.shift, level, i})
		} else {
			clicks = append(clicks, homeClickArea{row, max(1, x) + cv.shift, x + hud.TextWidth(text) - 1 + cv.shift, level, i})
		}
	}
	middle := [2]int{left, left + width - 1}
	// Each frame in its chosen line's block's colour: the middle one's the
	// chosen item's (it changes with it), the side ones' grey.
	drawFrame(cur.items, cur.cur, left, left+width-1, homeFg(tint), tint, layout.frameSeed(cur))

	// The columns it was opened from, to the left: each its block homeGap()
	// blank from the next, its items centred in it, running off the left
	// edge.
	var before [][2]int
	right := left - 1 - homeGap() // the right end of the column's block
	for l := level - 1; l >= 0 && right > 1; l-- {
		col := layout.stack[l]
		w := layout.homeColumnWidth(col.items)
		edge := right - 1 // where its text ends
		for i, it := range col.items {
			row := mid + layout.homeSlot(col.items, i) - layout.homeSlot(col.items, col.cur)
			if (row < top && !it.Picture) || row > bottom {
				continue
			}
			if it.Picture {
				span := layout.span(it, w)
				var plate *[3]int
				if i == col.cur {
					drawBlock(max(1, right-w+1-homePadCols()), right+homePadCols(), muted, span)
					plate = &homeFaintColour
				}
				layout.writePicture(cv, it, row, right-w+1, w, span, top, bottom, cols, homeFaintColour, plate)
				continue
			}
			text, style := layout.homeLine(it, i == col.cur, false, tint)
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
					writeHomeIcon(cv, it, row, homeIconCol(it, text, right-w+1, w), cols, style)
				}
			}
			if model.OpensFurther(it) {
				x = right - w + 1
				if right >= 1 {
					homePut(cv, row, right, cols, ">", style)
				}
			}
			if cx, ok := homeChoiceX(it, right-w+1); ok && homeChoices(col.items) {
				x = cx // a column of choices: the names in line under the marks
			}
			if homeAvatarOn(it) {
				x = homeAvatarText(it, right-w+1)
				if right-2 >= 1 {
					writeHomeAvatar(cv, it, row, right-2, cols, style, homeFaintColour)
				}
			}
			homePut(cv, row, x, cols, text, style)
			clicks = append(clicks, homeClickArea{row, max(1, x) + cv.shift, min(edge, x+hud.TextWidth(text)-1) + cv.shift, l, i})
		}
		drawFrame(col.items, col.cur, right-w+1, right, homeFaint(), homeFaintColour, layout.frameSeed(col))
		before = append([][2]int{{right - w + 1, right}}, before...)
		right -= w + homeGap()
	}
	blocks = append(append(blocks, before...), middle)

	// What the chosen item opens, faint, to the right (its block too).
	if layout.next != nil {
		next := *layout.next
		w := layout.homeColumnWidth(next.items)
		bl := left + width + homeGap()
		drawFrame(next.items, next.cur, bl, bl+w-1, homeFaint(), homeFaintColour, layout.frameSeed(next))
		for i, it := range next.items {
			row := mid + layout.homeSlot(next.items, i) - layout.homeSlot(next.items, next.cur)
			if it.Picture {
				span := layout.span(it, w)
				var plate *[3]int
				if row == mid {
					drawBlock(bl-homePadCols(), min(cols, bl+w-1+homePadCols()), muted, span)
					plate = &homeFaintColour
				}
				if bl+w-1 <= cols {
					layout.writePicture(cv, it, row, bl, w, span, top, bottom, cols, homeFaintColour, plate)
					if qrColumn(next.items) {
						for k := range span {
							clicks = append(clicks, homeClickArea{row + k, bl + cv.shift, bl + w - 1 + cv.shift, level + 1, i})
						}
					}
				}
				continue
			}
			text, style := homeText(it), homeFaint()
			x := bl + (w-hud.TextWidth(text))/2 // centred in its block
			if homeAvatarOn(it) {
				x = homeAvatarText(it, bl)
			}
			if homeIconWidth(it) > 0 || model.OpensFurther(it) {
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
			homePut(cv, row, x, cols, text, style)
			if homeAvatarOn(it) && bl+w-1 <= cols {
				writeHomeAvatar(cv, it, row, bl+w-3, cols, style, homeFaintColour)
			}
			if homeIconWidth(it) > 0 && bl+w-1 <= cols {
				writeHomeIcon(cv, it, row, homeIconCol(it, text, bl, w), cols, style)
			}
			if model.OpensFurther(it) && bl+w-1 <= cols {
				homePut(cv, row, bl+w-1, cols, ">", style)
			}
			clicks = append(clicks, homeClickArea{row, x + cv.shift, x + hud.TextWidth(text) - 1 + cv.shift, level + 1, i})
		}
		if next.cur < len(next.items) && bl+1+cv.shift <= cols { // not to a block off the screen
			blocks = append(blocks, [2]int{bl, bl + w - 1})
		}
	}

	// The arrows, in the blank between blocks, as the menu's text.
	for k := 0; k+1 < len(blocks); k++ {
		if at := (blocks[k][1] + blocks[k+1][0]) / 2; at > blocks[k][1] && at < blocks[k+1][0] {
			homePut(cv, mid, at, cols, "→", homeNormal())
		}
	}
	return clicks
}

// homeMenuFrame frames a menu's column (the home screen's, a call view's):
// its items' rows, the chosen one (cur) on row mid, and its block's cells
// l..r, with the padding round them (homePadCols, homePadRows); a
// terminal draws it in lines from seed
// (homeframe.go), the window as its panes' (a menu column marked on the grid), the line above +
// and < and x with it. Rows past top and bottom are not drawn.
func (layout homeLayout) homeMenuFrame(cv *canvas, items []menus.Item, cur, l, r, mid, top, bottom, cols int, style ink, colour [3]int, seed uint64) {
	n := len(items)
	if n == 0 {
		return
	}
	fs := frameLinesOf(seed, false, false)
	first := mid - layout.homeSlot(items, cur)
	last := first + layout.homeSlot(items, n-1) + layout.span(items[n-1], r-l+1) - 1
	// The frame round the items and their padding.
	l, r, first, last = l-homePadCols(), r+homePadCols(), first-homePadRows(), last+homePadRows()
	w := max(0, r-l+1)
	if pixelMode {
		// The window draws the frame itself, as its panes' (the column marked on the grid),
		// the line above + and < and x with it.
		divider := 0
		if sep := model.NavFrom(items); sep >= 0 {
			divider = homePadRows() + layout.homeSlot(items, sep) + 1
		}
		cv.g.MarkMenu(cells.Pane{Row: first - 1, Col: l + cv.shift - 1, Cols: w, Rows: last - first + 1, Seed: seed, Colour: rgb(colour), Divider: divider, Dashes: layout.homeDashRows(items, homePadRows()+1)})
		return
	}
	if gfxHUD { // as the window's, an image; a line across has a row of its own
		divider := 0
		if sep := model.NavFrom(items); sep >= 0 {
			divider = homePadRows() + layout.homeSlot(items, sep)
		}
		gfxMenus = append(gfxMenus, gfxMenu{
			pane: hud.Pane{Rect: hud.Rect{Row: first - 1, Col: l + cv.shift - 1, Cols: w, Rows: last - first + 1}, Content: true,
				Seed: seed, Colour: rgba(colour), Divider: divider, Dashes: layout.homeDashRows(items, homePadRows()), OwnRows: true},
			top: top - 1, bottom: bottom - 1,
		})
		return
	}
	if first-1 >= top {
		homePut(cv, first-1, l-1, cols, string(fs.corner(0))+fs.hLine(0, w)+string(fs.corner(1)), style)
	}
	if last+1 <= bottom {
		homePut(cv, last+1, l-1, cols, string(fs.corner(3))+fs.hLine(2, w)+string(fs.corner(2)), style)
	}
	across := layout.homeLines(items, first+homePadRows(), w)
	h := float64(last - first + 1)
	for row := max(top, first); row <= min(bottom, last); row++ {
		at := (float64(row-first) + 0.5) / h
		lw, rw := fs.weight(3, at), fs.weight(1, at)
		if line, ok := across[row]; ok { // joined to the sides (├ ┤ by their weight)
			homePut(cv, row, l-1, cols, string(leftTs[lw])+line+string(rightTs[rw]), style)
			continue
		}
		homePut(cv, row, l-1, cols, string(vLines[lw]), style)
		homePut(cv, row, r+1, cols, string(vLines[rw]), style)
	}
}

// homeLines are a column's lines across in a terminal (the window draws
// its own), w cells, by their rows (first: the first item's): above + and
// < and x whole, over a block set apart dashed; each on the row homeSlot
// keeps free above its item.
func (layout homeLayout) homeLines(items []menus.Item, first, w int) map[int]string {
	lines := map[int]string{}
	sep := model.NavFrom(items)
	for i := 1; i < len(items); i++ {
		switch {
		case i == sep:
			lines[first+layout.homeSlot(items, i)-1] = strings.Repeat("─", w)
		case items[i].Apart:
			lines[first+layout.homeSlot(items, i)-1] = strings.Repeat("- ", (w+1)/2)[:w] // plain hyphens: every terminal's font has them
		}
	}
	return lines
}

// homeText is an item's text as shown when not chosen (its mark before it).
func homeText(it menus.Item) string {
	if m := model.Mark(it); m != "" {
		return m + " " + homeTextPlain(it)
	}
	return homeTextPlain(it)
}

// putTick colours the mark of an item of the active menu (the middle
// column, a call view's) drawn at row, x with style (its block's background
// kept): green; and x, red. The side columns' marks are as grey as their
// text.
// The chosen item's marks (on its block) are its text's colour.
func putTick(cv *canvas, it menus.Item, text string, row, x, cols int, style ink, chosen bool) {
	put := func(m string, c [3]int) {
		if chosen {
			return
		}
		homePut(cv, row, x, cols, m, style.then(homeFg(c)))
	}
	if it.Close && text == "x" {
		put("x", look.Orange)
		return
	}
	if it.Danger {
		put(text, look.Red)
		return
	}
	if it.Act == menus.ActAdd { // adds: green
		put("+", look.Green)
		return
	}
	if m := model.Mark(it); m != "" && strings.HasPrefix(text, m+" ") {
		c := look.Green
		switch {
		case it.State == menus.SwitchOff, it.Offline:
			c = look.Red
		case it.Asking:
			c = homeGrey // not known yet
		}
		put(m, c)
	}
}

func homeTextPlain(it menus.Item) string {
	// A footer icon is the entire row. Use the same glyph for layout,
	// drawing and pointer hits, including in neighbouring columns.
	if it.Bottom && it.Icon != "" && it.Text == "" {
		if pixelMode {
			return homeIconRunes[it.Icon]
		}
		return homeTermIcons[it.Icon]
	}
	if model.Slides(it) && ansiColors() {
		return model.SlideReads(it, "-", "o") // an old terminal's font
	}
	if text := model.Reads(it); text != model.Trash || pixelMode {
		return text
	}
	return "−" // a terminal: its own font would draw the trash can as a picture
}

// homeLine is an item's text and style: chosen in the middle column it is
// on its block (homePlate). Keep the hint alongside the cursor until the
// first character is entered. It never becomes part of the edit buffer.
func (layout homeLayout) homeLine(it menus.Item, chosen, middle bool, tint [3]int) (string, ink) {
	text := homeText(it)
	if chosen && middle && model.Types(it) && !(homeChooses(it) && !layout.editing) {
		style := homeChosen(homePlate(it, tint))
		value := it.Field.Value
		if layout.editing {
			value = layout.edit
		}
		if value == "" && it.Field.Placeholder != "" {
			return inputCursor() + it.Field.Placeholder, style
		}
		if layout.editing {
			runes := []rune(value)
			cursor := min(len(runes), max(0, layout.cursor))
			return string(runes[:cursor]) + inputCursor() + string(runes[cursor:]), style
		}
		return value + it.Field.Suffix + inputCursor(), style
	}
	if chosen && middle {
		return text, homeChosen(homePlate(it, tint)) // on its block: where the others are
	}
	if chosen {
		return text, homeChosen(tint)
	}
	if middle && model.Types(it) && it.Field.Value == "" && !homeChooses(it) { // to fill in: its placeholder
		if !framed() {
			return text, dimInk
		}
		return text, homeFg(homeGrey)
	}
	if middle && framed() {
		// The active menu's text is its frame's colour inverted
		// (look.Brick), as the status's in its frame.
		return text, homeFg(look.Brick(tint))
	}
	return text, homeNormal()
}

// homePlate is the colour of the chosen line's block in an active menu:
// its mark's colour where it has one (a red ● red, a green ✓ or ● green;
// CLAUDE.md, Интерфейс 9), else its text's: x's and −'s red, +'s green, the other items'
// their frame's colour inverted (look.Brick); a terminal without frames,
// whose text is its own colour, the frame's.
func homePlate(it menus.Item, tint [3]int) [3]int {
	switch {
	case it.Close:
		return look.Orange
	case it.Danger, it.Offline, it.State == menus.SwitchOff:
		return look.Red
	case it.Act == menus.ActAdd, it.Act == menus.ActSave, it.State == menus.SwitchOn, it.Tick, it.Online:
		return look.Green
	case framed():
		return look.Brick(tint)
	}
	return tint
}

// homeColumnWidth is the widest item of a column (the padding is round it).
func (layout homeLayout) homeColumnWidth(items []menus.Item) int {
	if layout.mediaWidth > 0 && qrColumn(items) {
		return layout.mediaWidth
	}
	w := 0
	for _, it := range items {
		if it.QRTag != "" && !it.HoverQR {
			w = max(w, layout.mediaWidth)
		}
		if it.Picture {
			continue // as wide as the others make the column
		}
		extra := 0
		if _, ok := homeChoiceX(it, 0); ok && model.Mark(it) == "" && !homeAvatarOn(it) && homeChoices(items) {
			extra = 2 // where a tick would be
		}
		w = max(w, hud.TextWidth(homeText(it))+homeAvatarWidth(it)+homeIconWidth(it)+homeArrowWidth(it)+extra)
	}
	for _, it := range items {
		if model.Types(it) { // a field's cursor, chosen
			w = max(w, hud.TextWidth(homeText(it))+1)
			if it.Tick || layout.editing && layout.edit == "" {
				w = max(w, hud.TextWidth(it.Field.Placeholder)+1)
			}
		}
	}
	if layout.editing {
		w = max(w, hud.TextWidth(layout.edit)+1) // its cursor
	}
	// A sign alone under the line (+ ⧉ 🗑 < x, a cell each) in the middle
	// cell: the column as many cells as leave one there.
	if w%2 == 0 && slices.ContainsFunc(items, func(it menus.Item) bool {
		return (it.Bottom || it.Back || it.Close) && hud.TextWidth(homeText(it))%2 == 1
	}) {
		w++
	}
	return homePictureWidth(items, w)
}

func homePut(cv *canvas, row, col, cols int, text string, style ink) {
	text = strings.Map(func(r rune) rune { // a name from a card is text, never a terminal's sequence
		if r < 0x20 || (r >= 0x7f && r < 0xa0) {
			return -1
		}
		return r
	}, text)
	col += cv.shift // the columns sliding (the lock is held)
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
	cv.at(row, col).ink(resetInk.then(style)).text(text).ink(resetInk)
}

// homeNormal, homeFaint and homeChosen are the styles of a line.
func homeNormal() ink {
	if !framed() {
		return ink{}
	}
	return homeFg(homeNormalColour)
}

// homeNormalColour is the menu's text colour.
var homeNormalColour = [3]int{215, 215, 215}

// homeFaintColour is faint text's colour (and the side columns' blocks').
var homeFaintColour = [3]int{70, 70, 76}

func homeFaint() ink {
	if !framed() {
		return dimInk
	}
	return homeFg(homeFaintColour)
}

// homeChosen is the chosen line: on its colour, in black on a light one
// (yellow, cyan, green) and in white on a dark one.
func homeChosen(c [3]int) ink {
	if ansiColors() {
		bg := ansiBgInk(nearestPlain(c[0], c[1], c[2], 16))
		if p := ansiPalette[nearestPlain(c[0], c[1], c[2], 8)]; luma(p) > homeLightBg {
			return bg.then(ansiFgInk(0)) // SGR 22;30
		}
		return bg.then(ansiFgInk(7)).then(boldInk) // SGR 1;37
	}
	if luma(c) > homeLightBg {
		return bgInk(c).then(boldInk).then(fgInk([3]int{0, 0, 0}))
	}
	return bgInk(c).then(boldInk).then(fgInk([3]int{255, 255, 255}))
}

// homeLightBg is the luma (luma's scale, 0..255000) above which a colour
// is light: white text on it does not read.
const homeLightBg = 135000

func homeFg(c [3]int) ink {
	if ansiColors() {
		return ansiFgInk(nearestPlain(c[0], c[1], c[2], 16))
	}
	return fgInk(c)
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
var hangUp = func() { actions.Current().HangUp() }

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

// homeGrey is the ● of one being asked and of this device, and an empty field's
// placeholder.
var homeGrey = [3]int{128, 128, 128}
