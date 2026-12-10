//go:build windows

package win

import (
	"github.com/svanichkin/say/menus"
	"strconv"
	"strings"
	"unsafe"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/saycore/api"
)

// Say's window: the menu's first column at the left (a list, as Settings'
// pages), the column opened from it at the right: its title, back to the
// column before, and its items as Windows' controls, one under another,
// scrolled when they do not fit. Everything the user does goes to the
// model; what it shows is the model's as it changes.

// Options is what the window tells: shown (on the screen, or no more).
type Options struct {
	Shown func(on bool)
}

var wnd struct {
	m     *model.Menu
	o     Options
	main  hwnd
	nav   hwnd // the first column's list
	pane  hwnd // the column on top, scrolled
	head  hwnd // its title
	back  hwnd // back to the column before
	rows  []row
	shape string // the rows' kinds and keys: made again only when it changes
	keys  []string
	navAt []int  // the first column's items in the list, by their place in it
	top   int    // the pane scrolled down by
	tall  int    // the pane's rows, as high as they are
	cards []rect // where the cards under fields were drawn
	dirty bool   // drawn again soon (the model changed)
	shown bool
	dpi   uint32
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
		move(wnd.main, px(120, wnd.dpi), px(80, wnd.dpi), px(900, wnd.dpi), px(640, wnd.dpi))
		backdrop := uint32(dwmsbtMain) // Windows 11's Mica behind the window's frame
		call(pDwmSetWindowAttribute, wnd.main, dwmwaBackdrop, ptr(&backdrop), 4)
		wnd.nav = create(0, "SysListView32", "", wsChild|wsVisible|wsTabStop|lvsReport|lvsNoColumnHeader|lvsSingleSel|lvsShowSelAlways, 0, 0, 0, 0, wnd.main)
		call(pSetWindowTheme, wnd.nav, uintptr(unsafe.Pointer(utf16("Explorer"))), 0)
		send(wnd.nav, lvmSetExtendedStyle, lvsExFullRowSelect|lvsExDoubleBuffer, lvsExFullRowSelect|lvsExDoubleBuffer)
		send(wnd.nav, wmSetFont, fonts.nav, 1)
		send(wnd.nav, lvmSetBkColor, 0, cPage) // the list on the page's grey, as Settings'
		send(wnd.nav, lvmSetTextBkColor, 0, cPage)
		col := lvColumn{Mask: lvcfWidth, Cx: int32(px(220, wnd.dpi))}
		send(wnd.nav, lvmInsertColumn, 0, ptr(&col))
		wnd.pane = create(wsExControlParent, "SayPane", "", wsChild|wsVisible|wsVScroll|wsClipChildren, 0, 0, 0, 0, wnd.main)
		handlers[wnd.pane] = paneProc
		wnd.back = control(wnd.pane, "BUTTON", "", bsPushButton|wsTabStop, idBack)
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
			call(pShowWindow, wnd.main, swShow)
			call(pSetForegroundWindow, wnd.main)
		} else {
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
		if cs := wnd.m.Columns(); len(cs) == 1 && cs[0].Items[cs[0].Cur].Opens { // a page open at the right: the first column's chosen one
			wnd.m.Enter()
		}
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
	case wmClose: // hidden, Say goes on waiting for calls
		call(pShowWindow, wnd.main, swHide)
		shown(false)
		return 0, true
	case wmSize:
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
		send(wnd.nav, wmSetFont, fonts.nav, 1)
		send(wnd.back, wmSetFont, fonts.icon, 1)
		send(wnd.head, wmSetFont, fonts.head, 1)
		wnd.shape = "" // every row made again in the new fonts
		redraw()
		return 0, true
	case wmNotify:
		h := at[nmListView](lp)
		if h.Hdr.From == wnd.nav && h.Hdr.Code == lvnItemChanged && h.NewState&lvisSelected != 0 && h.OldState&lvisSelected == 0 {
			navChose(int(h.Item))
		}
		return 0, false
	case wmCtlColorStat:
		return call(pGetSysColorBrush, colorWindow), true
	}
	return 0, false
}

// layout puts the list and the pane where the window's size has them.
func layout() {
	w, h := clientSize(wnd.main)
	navW := px(260, wnd.dpi)
	move(wnd.nav, 0, 0, navW, h)
	move(wnd.pane, navW, 0, w-navW, h)
	placeRows()
}

// navChose: an item of the first column chosen in the list: its column
// opened at the right (the one open closed first).
func navChose(at int) {
	if at < 0 || at >= len(wnd.navAt) {
		return
	}
	i := wnd.navAt[at]
	cs := wnd.m.Columns()
	if cs[0].Cur == i && (len(cs) > 1 || cs[0].Items[i].Field != nil) {
		return // the list told what the model already has
	}
	if cs[0].Items[i].Field != nil { // the address to call: its own page, nothing entered
		if len(cs) > 1 {
			wnd.m.ClickIn(0, i)
		} else {
			wnd.m.Choose(i)
		}
		return
	}
	if len(cs) == 1 {
		wnd.m.Click(i)
		return
	}
	wnd.m.ClickIn(0, i)
	wnd.m.Enter()
}

// redraw shows the model as it is now.
func redraw() {
	if wnd.main == 0 || talk.on || talk.dial || talk.ring != nil { // the call's screen is shown
		return
	}
	cs := wnd.m.Columns()
	drawNav(cs[0])
	top := cs[len(cs)-1]
	title := ""
	if len(cs) > 1 {
		parent := cs[len(cs)-2]
		last := top.Keys[len(top.Keys)-1]
		for _, it := range parent.Items {
			if it.Key == last {
				title = it.Text
			}
		}
		if wnd.keys == nil || strings.Join(wnd.keys, "\x00") != strings.Join(top.Keys, "\x00") {
			wnd.top = 0 // another column: from its top
		}
		wnd.keys = top.Keys
	} else {
		top = model.Column{}
	}
	page := cs[0].Items[cs[0].Cur]
	onDial := len(cs) == 1 && page.Field != nil
	if onDial {
		title = navName(page)
	}
	showDial(onDial, page)
	whole := false
	if len(cs) > 1 {
		parent := cs[len(cs)-2]
		whole = parent.Cur < len(parent.Items) && parent.Items[parent.Cur].Whole
	}
	showOwn(!onDial && wnd.m.Camera(), whole)
	setText(wnd.head, title)
	call(pShowWindow, wnd.back, uintptr(b2i(len(cs) > 2, swShow, swHide)))
	setText(wnd.main, firstNonEmpty(title, "Say"))
	drawRows(len(cs)-1, top)
}

// drawNav fills the list with the first column's items that are pages, as
// the Mac's tabs: those opening a column and the address to call (not Open
// Say and Quit, the icon's; nor x); their short names, the chosen one selected.
func drawNav(c model.Column) {
	var at []int
	var names []string
	for i, it := range c.Items {
		if !it.Opens && it.Field == nil {
			continue
		}
		at = append(at, i)
		names = append(names, navName(it))
	}
	if !same(names, navNames) {
		send(wnd.nav, lvmDeleteAllItems, 0, 0)
		for k, n := range names {
			item := lvItem{Mask: lvifText, Item: int32(k), Text: utf16(n)}
			send(wnd.nav, lvmInsertItem, 0, ptr(&item))
		}
		navNames = names
	}
	wnd.navAt = at
	for k, i := range at {
		if i == c.Cur {
			state := lvItem{StateMask: lvisSelected | lvisFocused, State: lvisSelected | lvisFocused}
			send(wnd.nav, lvmSetItemState, uintptr(k), ptr(&state))
		}
	}
}

var navNames []string

// navName is a page's name in the list: its short one (a tab's), its text,
// a field's placeholder.
func navName(it menus.Item) string {
	ph := ""
	if it.Field != nil {
		ph = it.Field.Placeholder
	}
	return firstNonEmpty(it.Short, it.Text, ph)
}

func same(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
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
	if r.edit == 0 {
		return
	}
	v := text(r.edit)
	keys := append(append([]string(nil), wnd.keys...), r.it.Key)
	wnd.m.SetField(keys, v, done)
	if done && r.it.Field.Submit {
		setText(r.edit, "")
	}
}

// slid: the track bar of row i moved to pos.
func slid(i, pos int) {
	if i < 0 || i >= len(wnd.rows) || wnd.rows[i].it.Field == nil {
		return
	}
	r := wnd.rows[i]
	keys := append(append([]string(nil), wnd.keys...), r.it.Key)
	wnd.m.SetField(keys, strconv.Itoa(pos), false)
}
