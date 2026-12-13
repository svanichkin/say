//go:build windows

package win

import (
	"slices"
	"strconv"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/saycore/api"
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
	Place    func() (x, y, w, h int, ok bool)
	SetPlace func(x, y, w, h int)
}

var wnd struct {
	m       *model.Menu
	o       Options
	main    hwnd
	bar     hwnd // the tabs, over the rest
	nav     hwnd // the tab's items
	foot    hwnd // under them: the network's mark
	pane    hwnd // the column on top, scrolled
	head    hwnd // its title
	back    hwnd // back to the column before
	backOn  bool // it is shown
	rows    []row
	shape   string // the rows' kinds and keys: made again only when it changes
	place   string // the page at the right: its column's keys, the item it is of
	top     int    // the pane scrolled down by
	tall    int    // the pane's rows, as high as they are
	cards   []rect // where the cards under fields were drawn
	dirty   bool   // drawn again soon (the model changed)
	sliding bool   // a track bar is held: the rows are made again when it is let go
	shown   bool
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
		move(wnd.main, px(120, wnd.dpi), px(80, wnd.dpi), px(900, wnd.dpi), px(640, wnd.dpi))
		backdrop := uint32(dwmsbtMain) // Windows 11's Mica behind the window's frame
		call(pDwmSetWindowAttribute, wnd.main, dwmwaBackdrop, ptr(&backdrop), 4)
		makeNav()
		wnd.pane = create(wsExControlParent, "SayPane", "", wsChild|wsVisible|wsVScroll|wsClipChildren, 0, 0, 0, 0, wnd.main)
		handlers[wnd.pane] = paneProc
		wnd.back = control(wnd.pane, "BUTTON", "\uE72B", bsOwnerDraw|wsTabStop, idBack)
		send(wnd.back, wmSetFont, fonts.icon, 1)
		wnd.head = control(wnd.pane, "STATIC", "", ssLeft|ssNoPrefix|ssEndEllipsis, 0)
		send(wnd.head, wmSetFont, fonts.head, 1)
		dialog = wnd.main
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
			if !wnd.shown {
				takePlace()
			}
			startJoining()
			call(pShowWindow, wnd.main, swShow)
			call(pSetForegroundWindow, wnd.main)
		} else {
			tellPlace()
			call(pShowWindow, wnd.main, swHide)
		}
		shown(on)
	})
}

func shown(on bool) {
	if wnd.shown == on {
		return
	}
	wnd.shown = on
	wnd.m.SetVisible(on)
	if on {
		api.SetVideo(video{}) // a call's frames come here while the window is shown
	} else {
		api.SetVideo(nil)
		showOwn(false, false) // our camera let go with the window
	}
	if on {
		wnd.m.Use()
		redraw()
	}
	if f := wnd.o.Shown; f != nil {
		go f(on)
	}
}

// Changed: the model is not what it was: drawn again (once, soon).
func Changed() {
	do(func() {
		if wnd.dirty || wnd.main == 0 {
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
	case 0x001A, 0x0015, 0x031A: // WM_SETTINGCHANGE, WM_SYSCOLORCHANGE, WM_THEMECHANGED
		applyTheme(windowsPalette())
		return 0, false
	case wmClose: // hidden, Say goes on waiting for calls
		tellPlace()
		call(pShowWindow, wnd.main, swHide)
		shown(false)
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
		wnd.m.SetVisible(wnd.shown && wp != minimized) // minimized: our camera let go
		tellPlace()
		placeJoining()
		layout()
		if talk.panel != 0 {
			placeCall()
		}
		return 0, true
	case wmGetMinMaxInfo:
		mm := at[[5]point](lp)
		mm[3] = point{int32(px(560, wnd.dpi)), int32(px(420, wnd.dpi))}
		return 0, true
	case wmDpiChanged:
		wnd.dpi = uint32(hiword(wp))
		makeFonts(wnd.dpi)
		r := at[rect](lp)
		move(wnd.main, int(r.Left), int(r.Top), int(r.Right-r.Left), int(r.Bottom-r.Top))
		navFonts()
		layout()
		for _, w := range []hwnd{wnd.bar, wnd.nav, wnd.foot} {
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
	w, h := clientSize(wnd.main)
	if w <= 0 || h <= 0 {
		return
	}
	navW, barH, footH := min(px(220, wnd.dpi), w/3), px(48, wnd.dpi), px(44, wnd.dpi)
	move(wnd.bar, 0, 0, w, barH)
	move(wnd.nav, 0, barH, navW, max(1, h-barH-footH))
	move(wnd.foot, 0, h-footH, navW, footH)
	placeTabs()
	placeParts()
	move(wnd.pane, navW, barH, w-navW, max(1, h-barH))
	placeRows()
}

// redraw shows the model as it is now.
func redraw() {
	if wnd.main == 0 || joining.on || talk.on || talk.dial || talk.ring != nil { // the call's screen is shown
		return
	}
	s := nav.way.Now(wnd.shown)
	drawTabs(s.Columns[0])
	drawParts(s.Columns)
	if s.Place != wnd.place {
		wnd.place, wnd.top = s.Place, 0 // another page: from its top
	}
	showDial(s.Dial, s.From)
	showOwn(!s.Dial && wnd.m.Camera(), s.From.Whole)
	setText(wnd.head, s.Title)
	wnd.backOn = s.Back
	call(pShowWindow, wnd.back, uintptr(b2i(wnd.backOn, swShow, swHide)))
	setText(wnd.main, firstNonEmpty(s.Title, "Say"))
	drawRows(s.Lines)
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
