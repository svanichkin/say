//go:build windows

package win

import (
	"github.com/svanichkin/say/internal/mediasink"
	native "github.com/svanichkin/say/internal/surface"
	"slices"
	"strconv"

	"github.com/svanichkin/say/desk/model"
)

// Say's window, laid out as the Mac's: the menu's first column as tabs at
// the top, the tab's items at the left (nav_windows.go), the one chosen at
// the right: its title, back where a column was opened from it, and its
// items as Windows' controls, one under another, scrolled when they do not
// fit. Everything the user does goes to the model; what it shows is the
// model's as it changes.

// Options is what the window tells: shown (on the screen, or no more).
type Options struct {
	Shown func(on bool)
	// Place and SetPlace: Say's window's place, one for both looks' (place_windows.go).
	Place    func() (p model.Place, ok bool)
	SetPlace func(p model.Place)
	// Side and SetSide: the parts' column's width kept (model.Side).
	Side    func() int
	SetSide func(int)
	Logo    []byte // Say's icon (a PNG), over the welcome's name
}

var wnd struct {
	was     model.Shown // the page drawn last: the next slides from it (slide_windows.go)
	m       *model.Menu
	o       Options
	main    hwnd
	bar     hwnd // the tabs, over the rest
	tabs    hwnd // one column: the tabs floating at the bottom, a capsule
	nav     hwnd // the tab's items
	pane    hwnd // the column on top, scrolled
	head    hwnd // its title
	back    hwnd // back to the column before
	backOn  bool // it is shown
	headed  bool // a title or back over the page (a page with a name of its own, RowTitle: none)
	hello   bool // the page is the welcome: in the middle, under Say's icon
	logo    logo // Say's icon there
	list    bool // one column: the parts shown, not the page
	wall    bool // the first start's page shown, alone
	barred  bool // the bar over the page is there: the tabs', or the page's buttons
	rows    []row
	shape   string // the rows' kinds and keys: made again only when it changes
	place   string // the page at the right: its column's keys, the item it is of
	top     int    // the pane scrolled down by
	tall    int    // the pane's rows, as high as they are
	cards   []rect // where the cards under fields were drawn
	dirty   bool   // drawn again soon (the model changed)
	sliding bool   // a track bar is held: the rows are made again when it is let go
	shown   bool
	iconic  bool
	dpi     uint32
}

// Open makes Say's window for m (once), hidden.
func Open(m *model.Menu, o Options) {
	do(func() {
		wnd.m, wnd.o = m, o
		if wnd.main != 0 {
			return
		}
		wnd.main = create(wsExControlParent, "SayWindow", "Say", wsOverlappedWindow|wsClipChildren, int(cwUseDefault), int(cwUseDefault), 0, 0, 0)
		handlers[wnd.main] = mainProc
		wnd.dpi = uint32(call(pGetDpiForWindow, wnd.main))
		makeFonts(wnd.dpi)
		applyTheme(windowsPalette())
		backdrop := uint32(dwmsbtMain) // Windows 11's Mica behind the window's frame
		call(pDwmSetWindowAttribute, wnd.main, dwmwaBackdrop, ptr(&backdrop), 4)
		makeNav()
		wnd.pane = create(wsExControlParent, "SayPane", "", wsChild|wsVisible|wsVScroll|wsClipChildren|wsClipSiblings, 0, 0, 0, 0, wnd.main)
		handlers[wnd.pane] = paneProc
		wnd.back = control(wnd.pane, "BUTTON", "\uE72B", bsOwnerDraw|wsTabStop, idBack)
		send(wnd.back, wmSetFont, fonts.icon, 1)
		wnd.head = control(wnd.pane, "STATIC", "", ssLeft|ssNoPrefix|ssEndEllipsis, 0)
		send(wnd.head, wmSetFont, fonts.head, 1)
		dialog = wnd.main
		move(wnd.main, px(120, wnd.dpi), px(80, wnd.dpi), px(900, wnd.dpi), px(640, wnd.dpi)) // sized once its parts are made: its size lays them out (layout)
		layout()
		callScreen() // a call begun before the window was made
	})
}

// Window shows Say's window, in front, or hides it.
func Window(on bool) {
	do(func() {
		if wnd.main == 0 {
			return
		}
		if on {
			if call(pIsIconic, wnd.main) != 0 {
				call(pShowWindow, wnd.main, swRestore)
			}
			if !wnd.shown && call(pIsWindowVisible, wnd.main) == 0 {
				takePlace()
			}
			startJoining()
			shown(on) // its page drawn before it is seen: not its empty parts for a moment
			call(pShowWindow, wnd.main, swShow)
			call(pSetForegroundWindow, wnd.main)
		} else {
			tellPlace()
			call(pShowWindow, wnd.main, swHide)
			shown(on)
		}
	})
}

func shown(on bool) {
	if wnd.shown == on {
		return
	}
	wnd.shown = on
	wnd.m.SetVisible(on)
	if on {
		mediasink.SetVideo(video{}) // a call's frames come here while the window is shown
	} else {
		mediasink.SetVideo(nil)
		stopPreview()
	}
	if on {
		wnd.m.Use()
		redraw()
	}
	if f := wnd.o.Shown; f != nil {
		go f(on)
	}
}

func stopPreview() {
	showOwn(false, false)
	if wnd.pane != 0 {
		shineOn(wnd.pane, false)
	}
}

// Changed: the model is not what it was: drawn again (once, soon).
func Changed() {
	do(func() {
		if wnd.dirty || wnd.main == 0 || !wnd.shown || wnd.iconic {
			return
		}
		wnd.dirty = true
		call(pPostMessage, runner, wmRun, 0, 0)
		queueMu.Lock()
		queue = append(queue, func() { wnd.dirty = false; redraw() })
		queueMu.Unlock()
	})
}

func mainProc(m uint32, wp, lp uintptr) (uintptr, bool) {
	switch m {
	case wmCommand:
		return 0, int(loword(wp)) == idOK && pressNext() // Enter with nothing in the page chosen
	case 0x001A, 0x0015, 0x031A: // WM_SETTINGCHANGE, WM_SYSCOLORCHANGE, WM_THEMECHANGED
		applyTheme(windowsPalette())
		return 0, false
	case wmClose: // hidden, Say goes on waiting for calls
		tellPlace()
		call(pShowWindow, wnd.main, swHide)
		if grid.child != 0 {
			grid.Emit(native.Event{Kind: "close"})
		} else {
			shown(false)
		}
		return 0, true
	case wmTimer:
		if wp == joinTimer {
			askJoining()
			return 0, true
		}
		return 0, false
	case wmEnterSizeMove:
		moving = true
		return 0, true
	case wmExitSizeMove:
		moving = false
		tellPlace()
		return 0, true
	case wmMove:
		tellPlace()
		return 0, true
	case wmSize:
		const minimized = 1
		wasIconic := wnd.iconic
		wnd.iconic = wp == minimized
		if grid.child != 0 {
			grid.Emit(native.Event{Kind: "hidden", X: b2i(wnd.iconic, 1, 0)})
			sizeGrid()
			tellPlace()
			return 0, true
		}
		if wnd.iconic {
			stopPreview()
		}
		wnd.m.SetVisible(wnd.shown && wp != minimized) // minimized: our camera let go
		tellPlace()
		placeJoining()
		if wasIconic && !wnd.iconic {
			redraw()
		}
		layout()
		if talk.panel != 0 {
			placeCall()
		}
		return 0, true
	case wmGetMinMaxInfo:
		mm := at[[5]point](lp)
		mm[3] = point{int32(px(model.Narrowest, wnd.dpi)), int32(px(420, wnd.dpi))}
		return 0, true
	case wmDpiChanged:
		wnd.dpi = uint32(hiword(wp))
		makeFonts(wnd.dpi)
		r := at[rect](lp)
		move(wnd.main, int(r.Left), int(r.Top), int(r.Right-r.Left), int(r.Bottom-r.Top))
		navFonts()
		layout()
		for _, w := range []hwnd{wnd.bar, wnd.nav} {
			call(pInvalidateRect, w, 0, 1)
		}
		send(wnd.back, wmSetFont, fonts.icon, 1)
		send(wnd.head, wmSetFont, fonts.head, 1)
		if dial.edit != 0 {
			send(dial.edit, wmSetFont, fonts.text, 1)
		}
		if talk.panel != 0 {
			callFonts()
			fillCall()
			chatTo(chat.top)
		}
		wnd.shape = "" // every row made again in the new fonts
		redraw()
		return 0, true
	case wmNotify:
		if at[nmHdr](lp).From == wnd.nav {
			return navNotify(lp), true
		}
		return 0, false
	case wmCtlColorStat:
		return call(pGetSysColorBrush, colorWindow), true
	}
	return 0, false
}

// layout puts the tabs, the list and the pane where the window's size has them.
func layout() {
	if grid.child != 0 {
		sizeGrid()
		return
	}
	w, h := clientSize(wnd.main)
	if w <= 0 || h <= 0 {
		return
	}
	changed := nav.way.Narrow(w * 96 / int(wnd.dpi))
	navW, barH := min(px(split.side, wnd.dpi), w-px(model.OneColumn-model.SideMost, wnd.dpi)), px(48, wnd.dpi) // the page keeps the rest
	if !wnd.barred {
		barH = 0
	}
	switch { // one column: the parts, or the page over them
	case nav.way.Alone() && wnd.list:
		navW = w
	case nav.way.Alone():
		navW = 0
	}
	call(pShowWindow, wnd.nav, uintptr(b2i(navW > 0, swShow, swHide)))
	call(pShowWindow, wnd.pane, uintptr(b2i(navW < w, swShow, swHide)))
	move(wnd.bar, 0, 0, w, barH)
	move(wnd.nav, 0, barH, navW, max(1, h-barH))
	placeTabs()
	placeParts()
	move(wnd.pane, navW, barH, w-navW, max(1, h-barH))
	placeSplit(b2i(navW < w, navW, 0), barH, h)
	placeRows()
	floatTabs(w, h)
	if changed {
		redraw()
	}
}

// floatTabs: in one column the tabs float at the bottom over the rest, on a
// capsule of their own (a phone's); else in the bar at the top.
func floatTabs(w, h int) {
	if !nav.way.Alone() {
		call(pSetParent, nav.bar, wnd.bar)
		call(pShowWindow, wnd.tabs, swHide)
		placeTabs()
		return
	}
	call(pSetParent, nav.bar, wnd.tabs)
	if wnd.wall { // no tabs yet
		call(pShowWindow, wnd.tabs, swHide)
		return
	}
	bw, bh := barSize(nav.bar)
	pad := px(4, wnd.dpi)
	cw, ch := bw+2*pad, bh+2*pad
	move(wnd.tabs, (w-cw)/2, h-ch-px(12, wnd.dpi), cw, ch)
	call(pSetWindowRgn, wnd.tabs, call(pCreateRoundRectRgn, 0, 0, uintptr(cw+1), uintptr(ch+1), uintptr(ch), uintptr(ch)), 1) // the window owns the region
	move(nav.bar, pad, pad, bw, bh)
	call(pSetWindowPos, wnd.tabs, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpShowWindow) // over its siblings
}

// redraw shows the model as it is now.
func redraw() {
	if _, on := model.JoinShown(); on != joining.on && joining.pane != 0 { // the first start's steps over: into the network, not the menu
		askJoining()
	}
	if wnd.main == 0 || !wnd.shown || wnd.iconic || joining.on || talk.on || talk.dial || talk.ring != nil { // the call's screen is shown
		return
	}
	s := nav.way.Now(wnd.shown)
	way := slideOf(s)
	if way != 0 {
		holdPage() // as it was, over what is drawn now
	}
	if s.Wall {
		call(pShowWindow, nav.plus, swHide)
	} else {
		drawTabs(s.Columns[0])
		drawParts(s.Columns)
	}
	if s.Place != wnd.place {
		wnd.place, wnd.top = s.Place, 0 // another page: from its top
	}
	showDial(s.Kind == model.PageDial, s.From)
	showOwn(s.Kind != model.PageDial && wnd.m.Camera(), s.From.Whole)
	setText(wnd.head, s.Title)
	wnd.backOn, wnd.headed, wnd.hello = s.Back, s.Back || s.Title != "", s.Kind == model.PageHello
	call(pShowWindow, wnd.head, uintptr(b2i(wnd.headed, swShow, swHide)))
	call(pShowWindow, wnd.back, uintptr(b2i(wnd.backOn, swShow, swHide)))
	setText(wnd.main, firstNonEmpty(s.Title, "Say"))
	drawRows(s.Lines)
	barred := !s.Wall || slices.ContainsFunc(wnd.rows, func(r row) bool { return r.kind == model.RowBar }) // no tabs at the first start: a bar with nothing on it is none
	if s.List != wnd.list || s.Wall != wnd.wall || barred != wnd.barred {                                  // one column: the parts in place of the page, or back; the first start's page alone, or over
		wnd.list, wnd.wall, wnd.barred = s.List, s.Wall, barred
		layout()
	}
	if way != 0 {
		slidePage(way)
	}
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

func b2i(b bool, yes, no int) int {
	if b {
		return yes
	}
	return no
}

// set gives the field at row i what was typed (done: Enter).
func set(i int, done bool) {
	if i < 0 || i >= len(wnd.rows) {
		return
	}
	r := wnd.rows[i]
	if r.kind != model.RowField {
		return
	}
	v := text(r.edit)
	wnd.m.SetField(append(slices.Clone(r.line.Keys), r.it.Key), v, done)
	if done && r.it.Field.Submit {
		setText(r.edit, "")
	}
}

// slid: the track bar of row i moved to pos.
func slid(i, pos int) {
	r := wnd.rows[i]
	if r.line.Scale {
		chose(i, pos)
		return
	}
	wnd.m.SetField(append(slices.Clone(r.line.Keys), r.it.Key), strconv.Itoa(pos), false)
}
