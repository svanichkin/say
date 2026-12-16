//go:build windows

package win

import (
	"fmt"
	"github.com/svanichkin/say/desk/paint"
	"image"
	"image/color"
	"image/draw"
	"slices"
	"unsafe"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
)

// The window's way through the menu, laid out and acting as the Mac's
// (SidebarTab), of Windows' own controls: at the top the first column's
// pages as tabs (a flat toolbar, one of its buttons pressed, as Explorer's
// bar), + of the tab at their left (another), what can be done with the
// page shown at their right (delete, share); at the left, dark whatever the window's colours, the tab's
// parts as a list view; under them the network's mark. A tab always has a
// part open at the right: the one chosen there last, else its Start, else
// its first.

type navTab struct{ key, name string }

// navPart is a part as the list was last given it.
type navPart struct {
	key, name, look string // look: what it is drawn from besides its name
	person          bool   // whether they are there is known, or asked
	there           uint32 // the dot's colour that tells it
	about           bool   // a call in the history: the row calls back, its i at the right is the contact
}

var nav struct {
	way        *model.Way // what is chosen
	bar        hwnd       // the tabs' toolbar
	tabs       []navTab
	parts      []navPart
	plus       hwnd    // the tab's +
	images     uintptr // the parts' pictures (an image list)
	of         string  // the tab the list was given
	giving     bool    // the list is being given its items: what it tells is not the user's
	justChosen bool    // the click under way chose its row (a call's: called already)
}

const (
	idPlus = 299
	idTab  = 300
)

func makeNav() {
	nav.way = model.NewWay(wnd.m)
	nav.way.Flush = func() { // a toolbar's button takes no focus: the field typed in is given first
		at := call(pGetFocus)
		for i, r := range wnd.rows {
			if r.kind == model.RowField && r.edit == at {
				set(i, false)
			}
		}
	}
	nav.way.Ask = func(yes func()) { // a form not filled: leave it, losing what is typed?
		if ask(lang.T(lang.FormLeave)) {
			yes()
		}
	}
	wnd.bar = create(wsExControlParent, "SayPane", "", wsChild|wsVisible|wsClipChildren, 0, 0, 0, 0, wnd.main)
	handlers[wnd.bar] = barProc
	nav.plus = control(wnd.bar, "BUTTON", glyphs[menus.ActAdd], bsOwnerDraw|wsTabStop, idPlus)
	nav.bar = toolbar(wnd.bar)
	send(nav.bar, tbSetParent, uintptr(wnd.bar), 0) // its clicks and colours the bar's, wherever it stands
	wnd.tabs = create(wsExControlParent, "SayPane", "", wsChild|wsClipChildren|wsClipSiblings, 0, 0, 0, 0, wnd.main)
	handlers[wnd.tabs] = tabsProc
	wnd.nav = create(0, "SysListView32", "", wsChild|wsVisible|wsTabStop|wsClipSiblings|lvsReport|lvsSingleSel|lvsShowSelAlways|lvsNoColumnHeader, 0, 0, 0, 0, wnd.main)
	send(wnd.nav, lvmSetExtendedStyle, 0, lvsExFullRowSelect|lvsExDoubleBuffer)
	col := lvColumn{}
	send(wnd.nav, lvmInsertColumn, 0, ptr(&col))
	makeSplit()
	navFonts()
	navTheme()
}

// navFonts gives the tabs and the list the window's fonts (another screen's:
// again); the list's pictures are made again in its size.
func navFonts() {
	send(nav.plus, wmSetFont, fonts.icon, 1)
	send(nav.bar, wmSetFont, fonts.nav, 1)
	nav.tabs = nil // made again in it
	send(wnd.nav, wmSetFont, fonts.nav, 1)
	old := nav.images
	nav.images = call(pImageListCreate, uintptr(partHigh()), uintptr(partHigh()), ilcColor32, 8, 8)
	if old != 0 {
		call(pImageListDestroy, old)
	}
	// The list's own pictures are empty, as high as its rows are to be.
	rows := call(pImageListCreate, 1, uintptr(px(44, wnd.dpi)), ilcColor32, 0, 1)
	if was := send(wnd.nav, lvmSetImageList, lvsilSmall, rows); was != 0 {
		call(pImageListDestroy, was)
	}
	nav.of = ""
}

// navTheme gives the list its colours: always dark (not in high contrast).
func navTheme() {
	if wnd.nav == 0 {
		return
	}
	if len(nav.tabs) > 0 {
		tabPictures(nav.tabs)
	}
	call(pInvalidateRect, nav.bar, 0, 1)
	call(pInvalidateRect, nav.plus, 0, 1)
	themed(wnd.nav, side.dark)
	send(wnd.nav, lvmSetBkColor, 0, uintptr(side.cPage))
	send(wnd.nav, lvmSetTextBkColor, 0, uintptr(^uint32(0))) // CLR_NONE: what is behind shows
	send(wnd.nav, lvmSetTextColor, 0, uintptr(side.cText))
	nav.of = "" // the pictures in the list's colours
}

// toolbar is Windows' flat toolbar in parent, put and sized by us.
func toolbar(parent hwnd) hwnd {
	w := create(0, "ToolbarWindow32", "", wsChild|wsVisible|wsTabStop|tbstyleFlat|tbstyleTransparent|tbstyleList|ccsNoResize|ccsNoParentAlign|ccsNoDivider, 0, 0, 0, 0, parent)
	send(w, tbButtonStructSize, unsafe.Sizeof(tbButton{}), 0)
	return w
}

// Windows' icons of the tabs, by their keys.
var tabIcons = map[string]string{"contacts": "\uE716", "dial": "\uE717", "settings": "\uE713"}

// tabPictures gives the tabs' toolbar their icons, in the window's colours.
func tabPictures(tabs []navTab) {
	side1 := px(16, wnd.dpi)
	list := call(pImageListCreate, uintptr(side1), uintptr(side1), ilcColor32, uintptr(len(tabs)), 0)
	for _, t := range tabs {
		icon := iconOf(straight{glyphed(firstNonEmpty(tabIcons[t.key], "\uE712"), side1, side1, theme.cText)})
		call(pImageListReplaceIcon, list, ^uintptr(0), icon)
		call(pDestroyIcon, icon)
	}
	if was := send(nav.bar, tbSetImageList, 0, list); was != 0 {
		call(pImageListDestroy, was)
	}
}

// glyphed is one of Windows' icons, high pixels, in colour c in the middle of
// a picture side1 wide and high (its alpha not multiplied in).
func glyphed(g string, side1, high int, c uint32) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, side1, side1))
	font := faceFont(high, true)
	lettered(img, g, font, 0)
	call(pDeleteObject, font)
	ink := inked(c, 0, 0)
	for i := 0; i < len(img.Pix); i += 4 { // white on black: how much of it is ink
		a := img.Pix[i+1]
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = ink.R, ink.G, ink.B, a
	}
	return img
}

// fillBar gives a toolbar buttons of a picture and words, their ids from id on.
func fillBar(w hwnd, style byte, id int, names []string) {
	for send(w, tbDeleteButton, 0, 0) != 0 {
	}
	send(w, tbSetPadding, 0, uintptr(px(28, wnd.dpi)|px(12, wnd.dpi)<<16))
	for i, n := range names {
		b := tbButton{Bitmap: int32(i), Command: int32(id + i), State: tbstateEnabled, Style: style | btnsShowText, Text: utf16(n)}
		send(w, tbAddButtons, 1, ptr(&b))
	}
	send(w, tbAutoSize, 0, 0)
}

// barSize is how large a toolbar's buttons are together.
func barSize(w hwnd) (int, int) {
	var s point
	send(w, tbGetMaxSize, 0, ptr(&s))
	return int(s.X), int(s.Y)
}

// barColours: a toolbar's button in the window's colours: the one pressed or
// under the pointer on a plate, as Explorer's.
func barColours(lp uintptr) uintptr {
	d := at[nmBarDraw](lp)
	switch d.Stage {
	case cddsPrePaint:
		return cdrfNotifyItem
	case cddsItemPrePaint:
		d.Text = theme.cText
		plate := uint32(0)
		switch {
		case d.State&(cdisChecked|cdisSelected) != 0:
			plate = theme.cSelected
			if theme.contrast {
				plate, d.Text = accent(), contrasting(accent())
			}
		case d.State&cdisHot != 0:
			plate = theme.cPressed
		default:
			return tbcdrfNoEdges | tbcdrfNoBackground | tbcdrfNoOffset | tbcdrfUseColours
		}
		rounded(d.DC, d.Rc, px(5, wnd.dpi), plate, plate)
		if d.State&cdisChecked != 0 && !theme.contrast { // Windows 11's mark of the page shown
			w := int32(px(16, wnd.dpi))
			mid, low := (d.Rc.Left+d.Rc.Right)/2, d.Rc.Bottom-1
			rounded(d.DC, rect{mid - w/2, low - int32(px(3, wnd.dpi)), mid + w/2, low}, px(1, wnd.dpi), accent(), accent())
		}
		return tbcdrfNoEdges | tbcdrfNoBackground | tbcdrfNoOffset | tbcdrfUseColours
	}
	return 0
}

func themed(w hwnd, dark bool) {
	name := "Explorer"
	if dark {
		name = "DarkMode_Explorer"
	}
	call(pSetWindowTheme, w, uintptr(unsafe.Pointer(utf16(name))), 0)
}

// drawTabs shows the first column's pages as tabs, their short names.
func drawTabs(c model.Column) {
	var now []navTab
	for _, it := range model.Tabs(c) {
		now = append(now, navTab{key: it.Key, name: firstNonEmpty(it.Short, model.ItemName(it))})
	}
	same := len(now) == len(nav.tabs)
	for i := range now {
		same = same && now[i].key == nav.tabs[i].key && now[i].name == nav.tabs[i].name
	}
	if !same {
		var names []string
		for _, t := range now {
			names = append(names, t.name)
		}
		tabPictures(now)
		fillBar(nav.bar, btnsCheckGroup|btnsAutoSize, idTab, names)
		nav.tabs = now
		placeTabs()
	}
	for i, t := range nav.tabs {
		if t.key == nav.way.Tab && send(nav.bar, tbIsChecked, uintptr(idTab+i), 0) == 0 {
			send(nav.bar, tbCheckButton, uintptr(idTab+i), 1)
		}
	}
}

// placeTabs puts + at the bar's left, the page's buttons at its right, the
// tabs in the window's middle, or as near it as the buttons let them.
func placeTabs() {
	w, h := clientSize(wnd.bar)
	side, edge, gap := px(32, wnd.dpi), px(16, wnd.dpi), px(8, wnd.dpi)
	move(nav.plus, edge, (h-side)/2, side, side)
	right := w - edge
	for _, r := range slices.Backward(wnd.rows) {
		if r.kind == model.RowBar {
			listed := nav.way.Alone() && wnd.list // the page's buttons over its page alone
			call(pShowWindow, r.ctl, uintptr(b2i(!listed, swShow, swHide)))
			if listed {
				continue
			}
			bw := buttonWide(text(r.ctl))
			right -= bw
			move(r.ctl, right, (h-side)/2, bw, side)
			right -= gap
		}
	}
	if nav.way.Alone() { // floating at the bottom (floatTabs)
		return
	}
	bw, bh := barSize(nav.bar)
	move(nav.bar, max(edge+side+gap, min((w-bw)/2, right-bw)), (h-bh)/2, bw, bh)
}

func barProc(m uint32, wp, lp uintptr) (uintptr, bool) {
	switch m {
	case wmEraseBkgnd:
		var all rect
		call(pGetClientRect, wnd.bar, ptr(&all))
		surface(wp, wnd.bar, all)
		return 1, true
	case wmNotify:
		if at[nmHdr](lp).Code == nmCustomDraw {
			return barColours(lp), true
		}
	case wmDrawItem:
		if d := at[drawItem](lp); d.Ctl == nav.plus {
			action(d, text(d.Ctl), primary)
			return 1, true
		}
		return paneProc(m, wp, lp) // the page's buttons: its rows
	case wmCommand:
		if hiword(wp) != bnClicked {
			return 0, true
		}
		if int(loword(wp)) >= idRow {
			return paneProc(m, wp, lp)
		}
		if id := int(loword(wp)); id == idPlus {
			nav.way.Another()
			redraw()
		} else if i := id - idTab; i >= 0 && i < len(nav.tabs) {
			nav.way.ChooseTab(nav.tabs[i].key)
			redraw()
		}
		return 0, true
	}
	return 0, false
}

// drawParts gives the list the tab's parts: all again when they are others,
// else only what changed.
func drawParts(cs []model.Column) {
	items := model.Parts(cs)
	call(pShowWindow, nav.plus, uintptr(b2i(nav.way.Plus(), swShow, swHide)))
	now := make([]navPart, len(items))
	for i, it := range items {
		now[i] = navPart{key: it.Key, name: model.ItemName(it), look: fmt.Sprint(it.Online, it.Offline, it.Asking, it.Here, it.About), about: it.About}
		now[i].person, now[i].there = it.Online || it.Offline || it.Asking || it.Here, side.cGrey
		if it.Online {
			now[i].there = colorOf(look.Green)
		} else if it.Offline {
			now[i].there = colorOf(look.Red)
		}
		if it.Avatar != nil {
			now[i].look += fmt.Sprint(*it.Avatar)
		}
	}
	same := nav.of == nav.way.Tab && len(now) == len(nav.parts)
	for i := range now {
		same = same && now[i].key == nav.parts[i].key
	}
	nav.giving = true
	if !same {
		send(wnd.nav, wmSetRedraw, 0, 0)
		send(wnd.nav, lvmDeleteAllItems, 0, 0)
		call(pImageListRemove, nav.images, ^uintptr(0))
		for i, p := range now {
			it := lvItem{Mask: lvifText, Item: int32(i), Text: utf16(p.name)}
			icon := partPicture(items[i])
			call(pImageListReplaceIcon, nav.images, ^uintptr(0), icon)
			call(pDestroyIcon, icon)
			send(wnd.nav, lvmInsertItem, 0, ptr(&it))
		}
		send(wnd.nav, wmSetRedraw, 1, 0)
		call(pInvalidateRect, wnd.nav, 0, 1)
	} else {
		for i, p := range now {
			if p.name != nav.parts[i].name {
				it := lvItem{Text: utf16(p.name)}
				send(wnd.nav, lvmSetItemText, uintptr(i), ptr(&it))
			}
			if p.look != nav.parts[i].look {
				icon := partPicture(items[i])
				call(pImageListReplaceIcon, nav.images, uintptr(i), icon)
				call(pDestroyIcon, icon)
				send(wnd.nav, lvmRedrawItems, uintptr(i), uintptr(i))
			}
		}
	}
	nav.parts, nav.of = now, nav.way.Tab
	for i, p := range now {
		if p.key == nav.way.Part && send(wnd.nav, lvmGetItemState, uintptr(i), lvisSelected) == 0 {
			it := lvItem{State: lvisSelected | lvisFocused, StateMask: lvisSelected | lvisFocused}
			send(wnd.nav, lvmSetItemState, uintptr(i), ptr(&it))
			send(wnd.nav, lvmEnsureVisible, uintptr(i), 0)
		}
	}
	nav.giving = false
	placeParts()
}

// partHigh is the side of a part's picture.
func partHigh() int { return px(36, wnd.dpi) }

// placeParts: the list's one column as wide as the list.
func placeParts() {
	if wnd.nav != 0 {
		w, _ := clientSize(wnd.nav)
		send(wnd.nav, lvmSetColumnWidth, 0, uintptr(w))
	}
}

// Windows' icons of the parts that are not people, by their keys.
var partIcons = map[string]string{
	"dial": "\uE717", "me": "\uE77B", "pending": "\uE8FA",
	"contacts": "\uE716", "device": "\uE770", "interface": "\uE790",
	"look": "\uE77B", "voices": "\uE720", "diag": "\uE9D9",
}

// partPicture is a part's picture (an icon): a person's; else Windows' icon of it.
func partPicture(it menus.Item) uintptr {
	side1 := partHigh()
	img := image.NewRGBA(image.Rect(0, 0, side1, side1))
	if it.Avatar != nil || it.Online || it.Offline || it.Asking || it.Here {
		in := px(2, wnd.dpi)
		face := paint.ListFace(it.Avatar, side1-2*in, px(14, wnd.dpi))
		draw.Draw(img, face.Bounds().Add(image.Pt(in, in)), straight{face}, image.Point{}, draw.Src)
	} else {
		img = glyphed(firstNonEmpty(partIcons[it.Key], "\uE8B7"), side1, px(18, wnd.dpi), side.cText) // else a folder
	}
	return iconOf(straight{img})
}

// straight is a picture whose alpha is not multiplied in, for image/draw.
type straight struct{ *image.RGBA }

func (s straight) ColorModel() color.Model { return color.NRGBAModel }
func (s straight) At(x, y int) color.Color { c := s.RGBAAt(x, y); return color.NRGBA(c) }

// navNotify is what the list tells the window.
func navNotify(lp uintptr) uintptr {
	n := at[nmListView](lp)
	chose := func(i int32) {
		if !nav.giving && i >= 0 && int(i) < len(nav.parts) {
			key := nav.parts[i].key
			if nav.parts[i].about && onInfo(int(i)) { // its i: the contact, not a call
				do(func() { nav.way.AboutPart(key); redraw() })
				return
			}
			do(func() { nav.way.ChoosePart(key); redraw() }) // after the list is done with it
		}
	}
	switch n.Hdr.Code {
	case lvnItemChanged:
		if n.NewState&lvisSelected != 0 && n.OldState&lvisSelected == 0 {
			nav.justChosen = true
			chose(n.Item)
		}
	case nmClick: // the one chosen again: back from what was opened from it; none: it stays chosen
		just := nav.justChosen
		nav.justChosen = false
		if n.Item >= 0 {
			if int(n.Item) < len(nav.parts) && nav.parts[n.Item].key == nav.way.Part && !(nav.parts[n.Item].about && just) {
				chose(n.Item) // a call's row chosen by this click is done already
			}
		} else {
			do(redraw)
		}
	case nmCustomDraw:
		switch d := at[nmListDraw](lp); d.Stage {
		case cddsPrePaint: // the waves behind the items
			var all rect
			call(pGetClientRect, wnd.nav, ptr(&all))
			surface(d.DC, wnd.nav, all)
			return cdrfNotifyItem
		case cddsItemPrePaint:
			drawPart(d.DC, int(d.Spec))
			return cdrfSkipDefault
		}
	}
	return 0
}

// drawPart draws the list's item i as Windows 11's Settings draw theirs: the
// one chosen on a soft plate with the accent's mark at its left, the others
// on none.
func drawPart(dc uintptr, i int) {
	if i < 0 || i >= len(nav.parts) {
		return
	}
	var rc rect
	send(wnd.nav, lvmGetItemRect, uintptr(i), ptr(&rc))
	in, gap := int32(px(8, wnd.dpi)), int32(px(2, wnd.dpi))
	plate := rect{rc.Left + in, rc.Top + gap, rc.Right - in, rc.Bottom - gap}
	on := send(wnd.nav, lvmGetItemState, uintptr(i), lvisSelected) != 0 && !nav.way.Alone() // one column: the list alone, none chosen in it
	ink := side.cText
	switch {
	case on && side.contrast:
		rounded(dc, plate, px(5, wnd.dpi), accent(), accent())
		ink = contrasting(accent())
	case on:
		rounded(dc, plate, px(5, wnd.dpi), side.cSelected, side.cSelected)
		mid, half := (plate.Top+plate.Bottom)/2, int32(px(9, wnd.dpi))
		rounded(dc, rect{plate.Left, mid - half, plate.Left + int32(px(4, wnd.dpi)), mid + half}, px(2, wnd.dpi), accent(), accent())
	}
	high := int32(partHigh())
	x := plate.Left + int32(px(6, wnd.dpi))
	call(pImageListDraw, nav.images, uintptr(i), dc, uintptr(x), uintptr((rc.Top+rc.Bottom-high)/2), ildTransparent)
	right := plate.Right - in
	if nav.parts[i].about { // its i, at the right edge
		w := int32(infoWide())
		label(dc, rect{right - w, rc.Top, right, rc.Bottom}, fonts.icon, ink, signInfo, dtCenter)
		right -= w + int32(px(4, wnd.dpi))
	}
	if p := nav.parts[i]; p.person { // whether they are there, at the right edge
		dot := px(10, wnd.dpi)
		right -= int32(dot)
		img := image.NewRGBA(image.Rect(0, 0, dot, dot))
		paint.Disc(img, float64(dot)/2, float64(dot)/2, float64(dot)/2, inked(p.there, 0, 0))
		icon := iconOf(img)
		call(pDrawIconEx, dc, uintptr(right), uintptr((rc.Top+rc.Bottom-int32(dot))/2), icon, uintptr(dot), uintptr(dot), 0, 0, diNormal)
		call(pDestroyIcon, icon)
		right -= int32(px(8, wnd.dpi))
	}
	label(dc, rect{x + high + int32(px(6, wnd.dpi)), rc.Top, right, rc.Bottom}, fonts.nav, ink, nav.parts[i].name, dtLeft)
	if on && call(pGetFocus) == wnd.nav && send(wnd.nav, wmQueryUIState, 0, 0)&uisfHideFocus == 0 {
		call(pDrawFocusRect, dc, ptr(&plate)) // reached by the keys
	}
}

// infoWide is the width of a call's i at its row's right.
func infoWide() int { return px(28, wnd.dpi) }

// onInfo reports whether the cursor is on part i's i (a click on it).
func onInfo(i int) bool {
	var p point
	call(pGetCursorPos, ptr(&p))
	call(pScreenToClient, wnd.nav, ptr(&p))
	var rc rect
	send(wnd.nav, lvmGetItemRect, uintptr(i), ptr(&rc))
	in := int32(px(8, wnd.dpi))
	return p.Y >= rc.Top && p.Y < rc.Bottom && p.X >= rc.Right-2*in-int32(infoWide())
}

// listTop is how far the list is scrolled down.
func listTop() int {
	if len(nav.parts) == 0 {
		return 0
	}
	var r rect // Left: 0, the item's whole row
	send(wnd.nav, lvmGetItemRect, 0, ptr(&r))
	return max(0, -int(r.Top))
}

// tabsProc: the floating tabs' capsule, the card's colour with its line.
func tabsProc(m uint32, wp, lp uintptr) (uintptr, bool) {
	if m != wmEraseBkgnd {
		return 0, false
	}
	var all rect
	call(pGetClientRect, wnd.tabs, ptr(&all))
	call(pFillRect, wp, ptr(&all), brushOf(theme.cCard))
	rounded(wp, all, int(all.Bottom)/2, theme.cCard, theme.cLine)
	return 1, true
}
