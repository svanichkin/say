//go:build windows

package win

import (
	"github.com/svanichkin/say/desk/paint"
	"github.com/svanichkin/say/menus"
	"reflect"
	"slices"
	"strconv"
	"unsafe"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/saycore/api"
)

// A row is a line of the page (model.Page) as Windows' controls:
//   - one that opens a column, does something, is a person, a switch, a
//     choice or words alone: a card, as Settings' rows (card_windows.go);
//   - a field: a card, its name at the left, an edit field at the right
//     (Enter gives it, as leaving it);
//   - a card's field read: the same, its words in the edit's place;
//   - a file or a folder to choose, what is copied: a card, its words, the
//     button that does it at the right;
//   - a slider: a card, its name, a track bar, its value;
//   - a choice among several: a card, its name, a button that opens
//     Windows' menu of them (choice_windows.go), at its right a pencil opening the one chosen, what can be done besides;
//   - the items under the line (+, delete, copy, share): buttons at
//     the right of the bar over the page, their signs Windows' icons; a delete's second press reads
//     its Confirm. < and x are not rows: the window's back button, the tabs
//     and the list at the left are theirs;
//   - the ways to call a person, ghost mode's switch with them: round buttons
//     in a row (round_windows.go);
//   - a person's picture alone: the picture;
//   - the page's own name, what is said under it, its one button: on the page
//     itself, in the middle (hello_windows.go).
type row struct {
	kind  model.RowKind
	it    menus.Item
	line  model.PageLine
	head  hwnd   // the section's name over it
	foot  hwnd   // what the section is for, under it
	more  []hwnd // a choice's buttons: what can be done besides
	open  hwnd   // a choice's pencil; a link's … (the column it opens)
	ctl   hwnd   // the control (a field's: its name)
	edit  hwnd   // a field's edit, a slider's track bar, a choice's button
	value hwnd   // a slider's value
	text  string // a card's words
	shown string // the words it was last drawn with
	card  rect   // a field's or a slider's card, drawn on the page under its controls
	icon  uintptr
	iw    int // its face's width, device pixels (its height: ih)
	ih    int
	face  portrayed   // a picture's
	shape paint.Shape // the face's shape it was drawn in
	high  int         // its height, device pixels
}

const (
	idBack = 100
	idRow  = 1000 // + rowIDs × row, + the control's part
	rowIDs = 16

	partOpen = 3 // a choice's pencil
	partMore = 4 // and on: what can be done besides
)

// drawRows shows the page's lines in the pane: made again when its rows are
// others, else changed in place.
func drawRows(lines []model.PageLine) {
	kinds, like := model.Rows(lines)
	if like != wnd.shape {
		if wnd.sliding { // those still there shown as they are now
			for i := range wnd.rows {
				if k := model.SameRow(lines, kinds, wnd.rows[i].line, wnd.rows[i].kind); k >= 0 {
					fillRow(&wnd.rows[i], lines[k])
				}
			}
			return
		}
		for _, r := range wnd.rows {
			for _, w := range append([]hwnd{r.ctl, r.edit, r.value, r.head, r.foot, r.open}, r.more...) {
				if w != 0 {
					call(pDestroyWindow, w)
					forget(w)
				}
			}
			if r.icon != 0 {
				call(pDestroyIcon, r.icon)
			}
		}
		wnd.rows = wnd.rows[:0]
		for i, l := range lines {
			wnd.rows = append(wnd.rows, makeRow(i, kinds[i], l))
		}
		wnd.shape = like
	}
	moving := false
	for i, l := range lines {
		fillRow(&wnd.rows[i], l)
		r := &wnd.rows[i]
		moving = moving || r.kind == model.RowPicture && r.face.face.Shine().Motion > 0
	}
	placeTabs()
	placeRows()
	shineOn(wnd.pane, moving)
}

func makeRow(i int, kind model.RowKind, l model.PageLine) row {
	it := l.Item
	r := row{kind: kind, it: it, line: l}
	id := idRow + rowIDs*i
	name := func() hwnd {
		w := control(wnd.pane, "STATIC", "", ssLeft|ssNoPrefix|ssEndEllipsis, id)
		send(w, wmSetFont, fonts.nav, 1)
		return w
	}
	if l.Head != "" {
		r.head = control(wnd.pane, "STATIC", l.Head, ssLeft|ssNoPrefix|ssEndEllipsis, 0)
		send(r.head, wmSetFont, fonts.part, 1)
	}
	if l.Foot != "" {
		r.foot = control(wnd.pane, "STATIC", l.Foot, ssLeft|ssNoPrefix, 0)
		send(r.foot, wmSetFont, fonts.text, 1)
	}
	switch r.kind {
	case model.RowLink, model.RowCheck:
		r.ctl = control(wnd.pane, "BUTTON", "", bsOwnerDraw|wsTabStop, id)
		if r.kind == model.RowLink && model.OpensFurther(it) { // its … opens it; the row does what it does, if anything, as the Mac's
			r.open = control(wnd.pane, "BUTTON", furtherSign(it), bsOwnerDraw|wsTabStop, id+partOpen)
		}
	case model.RowField:
		r.ctl = name()
		r.edit = create(0, "EDIT", "", wsChild|wsVisible|wsTabStop|esAutoHScroll, 0, 0, 0, 0, wnd.pane)
		setID(r.edit, id+1)
		send(r.edit, wmSetFont, fonts.text, 1)
	case model.RowValue:
		r.ctl = name()
		r.value = control(wnd.pane, "STATIC", "", ssLeft|ssNoPrefix|ssEndEllipsis, id+2)
		send(r.value, wmSetFont, fonts.text, 1)
	case model.RowSlider:
		r.ctl = name()
		r.edit = control(wnd.pane, "msctls_trackbar32", "", wsTabStop|tbsHorz|tbsNoTicks|tbsBoth, id+1)
		r.value = control(wnd.pane, "STATIC", "", ssRight|ssNoPrefix, id+2)
		send(r.value, wmSetFont, fonts.nav, 1)
		most, step := len(l.Choices)-1, 1
		if !l.Scale {
			most, step = it.Field.Max, max(1, it.Field.Step)
		}
		send(r.edit, tbmSetRange, 1, uintptr(most)<<16)
		send(r.edit, tbmSetLine, 0, uintptr(step))
		send(r.edit, tbmSetPage, 0, uintptr(step))
	case model.RowChoice:
		r.ctl = name()
		r.edit = control(wnd.pane, "BUTTON", "", bsOwnerDraw|wsTabStop, id+1)
		if l.Edit {
			r.open = control(wnd.pane, "BUTTON", "\uE70F", bsOwnerDraw|wsTabStop, id+partOpen) // Edit
		}
		for k := range min(len(l.More), rowIDs-partMore) {
			r.more = append(r.more, control(wnd.pane, "BUTTON", "", bsOwnerDraw|wsTabStop, id+partMore+k))
		}
	case model.RowAct, model.RowMenu:
		r.ctl = name()
		r.open = control(wnd.pane, "BUTTON", "", bsOwnerDraw|wsTabStop, id+partOpen)
	case model.RowPicture: // pressed: another one chosen
		r.ctl = control(wnd.pane, "STATIC", "", ssOwnerDraw|ssNotify, id)
	case model.RowBar:
		r.ctl = control(wnd.bar, "BUTTON", "", bsOwnerDraw|wsTabStop, id)
	case model.RowRound:
		r.ctl = control(wnd.pane, "BUTTON", "", bsOwnerDraw|wsTabStop, id)
	case model.RowTitle, model.RowWords:
		r.ctl = control(wnd.pane, "STATIC", "", ssCenter|ssNoPrefix, id)
		send(r.ctl, wmSetFont, saidFont(r.kind), 1)
	case model.RowNext:
		r.ctl = control(wnd.pane, "BUTTON", "", bsOwnerDraw|wsTabStop, id)
	case model.RowLabel: // words alone: a card, nothing done when it is clicked
		r.ctl = control(wnd.pane, "STATIC", "", ssOwnerDraw, id)
	}
	return r
}

// onCard: the row is controls over a card drawn on the page.
func onCard(k model.RowKind) bool {
	return k == model.RowField || k == model.RowValue || k == model.RowSlider || k == model.RowChoice || k == model.RowAct || k == model.RowMenu
}

// clicked: row i pressed.
func clicked(i int) { nav.way.Press(wnd.rows[i].line) }

// chose: the slider of row i moved to value k.
func chose(i, k int) {
	if l := wnd.rows[i].line; k >= 0 && k < len(l.Choices) && !l.Choices[k].Tick {
		wnd.m.Do(l.Keys, l.Choices[k])
	}
}

// fillRow puts item it into the row's controls (it may have changed: its
// text, a switch, who is online).
func fillRow(r *row, l model.PageLine) {
	was, it := r.it, l.Item
	r.it, r.line = it, l
	shown, _ := wnd.m.ShownAt(l.Keys, it)
	switch r.kind {
	case model.RowLink, model.RowCheck, model.RowLabel:
		r.text = shown
		setText(r.ctl, r.text) // what a screen reader says
		if it.Avatar != nil && (r.icon == 0 || !model.SameFace(was, it) || r.shape != paint.ShapeNow(it.Avatar)) {
			if r.icon != 0 {
				call(pDestroyIcon, r.icon)
			}
			img := paint.RowFace(it.Avatar, px(42, wnd.dpi), px(14, wnd.dpi))
			r.iw, r.ih = img.Rect.Dx(), img.Rect.Dy()
			r.icon = iconOf(img)
			r.shape = paint.ShapeNow(it.Avatar)
			r.shown = "" // drawn again with it
		}
		if r.shown != r.text || !reflect.DeepEqual(was, it) {
			r.shown = r.text
			call(pInvalidateRect, r.ctl, 0, 0) // drawn again only when it changed (not with each frame of our video)
		}
	case model.RowField:
		setText(r.ctl, model.FieldName(it.Field))
		if call(pGetFocus) != r.edit && text(r.edit) != it.Field.Value { // not while typed in
			setText(r.edit, it.Field.Value)
		}
	case model.RowValue:
		setText(r.ctl, model.FieldName(it.Field))
		setText(r.value, it.Field.Value)
	case model.RowAct:
		words, sign := it.Text, signCopy
		if it.Field != nil {
			words, sign = it.Field.Placeholder, signPicture
			if it.Field.Choose == "folder" {
				sign = signFolder
			} else if it.Field.Choose == "contact" {
				sign = signPerson
			}
		} else if shown != it.Text { // done: its flash
			sign = signDone
			tip(r.open, shown)
		}
		setText(r.ctl, words)
		if r.text != sign {
			r.text = sign
			invalidate(r.open)
		}
		enable(r.open, !it.Off && !it.Busy)
		if it.Busy != was.Busy {
			invalidate(r.open)
			call(pSetTimer, wnd.pane, turnTimer, 1000/12, 0) // ends by itself (wmTimer)
		}
	case model.RowMenu: // its words, the … showing what it does
		setText(r.ctl, it.Text)
		if r.text != signMore {
			r.text = signMore
			invalidate(r.open)
		}
	case model.RowChoice:
		setText(r.ctl, model.ItemName(it))
		at := model.Ticked(l.Choices)
		if name, _ := wnd.m.ShownAt(l.Keys, l.Choices[at]); text(r.edit) != name {
			setText(r.edit, name)
			invalidate(r.edit)
		}
		for k, w := range r.more {
			name, _ := wnd.m.ShownAt(l.Keys, l.More[k])
			if text(w) != name {
				setText(w, name)
				invalidate(w)
			}
		}
	case model.RowSlider:
		if l.Scale {
			at := model.Ticked(l.Choices)
			setText(r.ctl, model.ItemName(it))
			if send(r.edit, tbmGetPos, 0, 0) != uintptr(at) {
				send(r.edit, tbmSetPos, 1, uintptr(at))
			}
			setText(r.value, l.Choices[at].Text)
			break
		}
		setText(r.ctl, it.Field.Placeholder)
		v, _ := strconv.Atoi(it.Field.Value)
		if send(r.edit, tbmGetPos, 0, 0) != uintptr(v) {
			send(r.edit, tbmSetPos, 1, uintptr(v))
		}
		setText(r.value, it.Field.Value+it.Field.Suffix)
	case model.RowPicture:
		if r.face.img == nil || !model.SameFace(was, it) || r.shape != paint.ShapeNow(it.Avatar) {
			r.face = cardFace(it.Avatar)
			r.iw, r.ih = r.face.size()
			r.shape = paint.ShapeNow(it.Avatar)
			invalidate(r.ctl)
		}
		if r.face.turns = it.Busy; it.Busy != was.Busy {
			invalidate(r.ctl)
			call(pSetTimer, wnd.pane, turnTimer, 1000/12, 0) // ends by itself (wmTimer)
		}
	case model.RowTitle, model.RowWords, model.RowNext:
		if text(r.ctl) != shown {
			setText(r.ctl, shown)
			invalidate(r.ctl)
		}
	case model.RowRound:
		tip(r.ctl, shown)
		if was.State != it.State {
			invalidate(r.ctl)
		}
	case model.RowBar:
		setText(r.ctl, barText(it, shown))
		font := fonts.text
		if barIcon(it, shown) {
			font = fonts.icon
		}
		send(r.ctl, wmSetFont, font, 1)
	}
	enable(r.ctl, !it.Off)
	if r.edit != 0 {
		enable(r.edit, !it.Off)
	}
}

// Windows' icons (Segoe Fluent Icons) for the items under the line.
var glyphs = map[string]string{
	menus.ActAdd:    "\uE710",
	menus.ActDelete: "\uE74D",
	menus.ActShare:  "\uE72D",
	menus.ActCopy:   "\uE8C8",
	menus.ActSave:   "\uE74E",
	model.ActEdit:   "\uE70F",
	model.ActDone:   "\uE73E",
}

// barIcon: the item under the line reads its sign (an icon), not words (a
// delete pressed once reads its Confirm).
func barIcon(it menus.Item, shown string) bool {
	return glyphs[it.Act] != "" && shown == model.Sign(it)
}

func barText(it menus.Item, shown string) string {
	switch {
	case barIcon(it, shown):
		return glyphs[it.Act]
	}
	return shown
}

// placeRows lays the rows out one under another from the pane's top (its
// title and back first), scrolled by wnd.top.
func placeRows() {
	if wnd.pane == 0 {
		return
	}
	w, h := clientSize(wnd.pane)
	pad := px(24, wnd.dpi)
	gap := px(8, wnd.dpi)
	line := px(32, wnd.dpi)
	y := pad - wnd.top
	x := pad
	if wnd.backOn {
		move(wnd.back, x, y, line, line)
		x += line + gap
	}
	inner := min(w-2*pad, px(1000, wnd.dpi)) // as wide as Settings' cards go
	if wnd.hello {
		placeHello(w, h)
		return
	}
	if wnd.headed {
		move(wnd.head, x, y, max(1, pad+inner-x), px(40, wnd.dpi))
		y += px(56, wnd.dpi)
	}
	if dial.on {
		y = placeDial(pad, y, inner)
	}
	if own.on { // our video over the column
		ow, oh := ownSize()
		ow, oh = ow+2*ownRound(), oh+2*ownRound()
		room := px(paint.PictureSide+2*paint.GlowRound, wnd.dpi) // the same whatever its shape: what is under it stays
		move(own.view, pad+(inner-ow)/2, y+(room-oh)/2, ow, oh)
		y += room
	}
	var round []hwnd
	for i := range wnd.rows {
		r := &wnd.rows[i]
		if r.kind == model.RowBar {
			continue
		}
		if r.kind == model.RowRound { // one row of them, laid out with its last
			round = append(round, r.ctl)
			if i+1 == len(wnd.rows) || wnd.rows[i+1].kind != model.RowRound {
				y = placeRound(pad, y+gap, inner, round) + px(16, wnd.dpi)
				round = nil
			}
			continue
		}
		if i > 0 && r.line.Apart {
			y += px(20, wnd.dpi) // a block of its own
		}
		if r.head != 0 {
			move(r.head, pad, y, inner, px(22, wnd.dpi))
			y += px(28, wnd.dpi)
		}
		switch r.kind {
		case model.RowLink, model.RowCheck, model.RowLabel:
			r.high = px(56, wnd.dpi)
			move(r.ctl, pad, y, inner, r.high)
			if r.open != 0 { // its …, over the card at its right
				move(r.open, pad+inner-px(16, wnd.dpi)-line, y+(r.high-line)/2, line, line)
				call(pSetWindowPos, r.open, 0, 0, 0, 0, 0, swpNoMove|swpNoSize)
			}
			y = placeFoot(r, pad, y+r.high+px(4, wnd.dpi), inner) // cards nearly touch
			continue
		case model.RowField, model.RowValue, model.RowSlider, model.RowChoice, model.RowAct, model.RowMenu: // a card: the name at the left, the control at the right
			r.high = px(56, wnd.dpi)
			r.card = rect{int32(pad), int32(y), int32(pad + inner), int32(y + r.high)}
			in := px(16, wnd.dpi)
			mid := y + r.high/2
			cw := min(inner/2, px(360, wnd.dpi)) // the control's width
			right := pad + inner - in
			if r.kind == model.RowAct || r.kind == model.RowMenu {
				right -= line
				move(r.open, right, mid-line/2, line, line)
				right += cw // no control but the button: the words up to it
			} else if r.kind == model.RowChoice {
				for k := len(r.more) - 1; k >= 0; k-- {
					bw := buttonWide(text(r.more[k]))
					right -= bw
					move(r.more[k], right, mid-line/2, bw, line)
					right -= gap
				}
				if r.open != 0 {
					right -= line
					move(r.open, right, mid-line/2, line, line)
					right -= gap
				}
				cw = min(cw, px(260, wnd.dpi), max(px(80, wnd.dpi), (right-pad-in)*3/5))
				move(r.edit, right-cw, mid-line/2, cw, line)
			} else if r.kind == model.RowSlider {
				vw := px(48, wnd.dpi)
				move(r.value, right-vw, mid-px(10, wnd.dpi), vw, px(20, wnd.dpi))
				right -= vw + gap
				move(r.edit, right-cw, mid-line/2, cw, line)
			} else {
				w := r.edit
				if r.kind == model.RowValue {
					w = r.value
				}
				move(w, right-cw+gap, mid-px(9, wnd.dpi), max(1, cw-2*gap), px(19, wnd.dpi))
			}
			move(r.ctl, pad+in, mid-px(11, wnd.dpi), right-cw-gap-pad-in, px(22, wnd.dpi))
			y = placeFoot(r, pad, y+r.high+px(4, wnd.dpi), inner)
			continue
		case model.RowTitle, model.RowWords:
			r.high = saidHigh(r, inner)
			move(r.ctl, pad, y, inner, r.high)
			r.high += px(8, wnd.dpi)
		case model.RowNext:
			r.high = placeNext(r, pad, y, inner)
		case model.RowPicture:
			r.high = max(r.ih, px(40, wnd.dpi))
			move(r.ctl, pad+(inner-r.iw)/2, y, max(r.iw, px(40, wnd.dpi)), r.high)
			r.high += px(8, wnd.dpi)
		}
		y += r.high + gap
	}
	wnd.tall = y + wnd.top + pad
	var cards []rect
	for _, r := range wnd.rows {
		cards = append(cards, r.card)
	}
	if !reflect.DeepEqual(cards, wnd.cards) { // the cards under fields drawn where they are now
		wnd.cards = cards
		call(pInvalidateRect, wnd.pane, 0, 1)
	}
	scrollTo(wnd.top, h)
	// Showing or hiding the scrollbar changes the available card width.
	if width, _ := clientSize(wnd.pane); width != w {
		placeRows()
	}
}

// placeFoot puts what row r's section is for, if anything, at y under it, as
// many lines as it takes; where the next row goes.
func placeFoot(r *row, x, y, w int) int {
	if r.foot == 0 {
		return y
	}
	in := px(4, wnd.dpi)
	h := highIn(r.line.Foot, fonts.text, w-2*in)
	move(r.foot, x+in, y+in, w-2*in, h)
	return y + in + h + px(4, wnd.dpi)
}

// highIn is how high s is in font, broken into lines w wide.
func highIn(s string, font uintptr, w int) int {
	dc := call(pCreateCompatibleDC, 0)
	defer call(pDeleteDC, dc)
	old := call(pSelectObject, dc, font)
	r := rect{Right: int32(max(1, w))}
	call(pDrawText, dc, uintptr(unsafe.Pointer(utf16(s))), ^uintptr(0), ptr(&r), dtCalcRect|dtWordBreak|dtNoPrefix)
	call(pSelectObject, dc, old)
	return int(r.Bottom - r.Top)
}

// buttonWide is how wide a button of words is (a sign: square).
func buttonWide(t string) int {
	if len([]rune(t)) <= 1 {
		return px(32, wnd.dpi)
	}
	return wide(t, fonts.text) + px(24, wnd.dpi)
}

// wide is how wide s is in font.
func wide(s string, font uintptr) int {
	dc := call(pCreateCompatibleDC, 0)
	defer call(pDeleteDC, dc)
	old := call(pSelectObject, dc, font)
	var r rect
	call(pDrawText, dc, uintptr(unsafe.Pointer(utf16(s))), ^uintptr(0), ptr(&r), dtCalcRect|dtSingleLine|dtNoPrefix)
	call(pSelectObject, dc, old)
	return int(r.Right - r.Left)
}

// scrollTo scrolls the pane to top (as far as the rows go), its bar told.
func scrollTo(top, h int) {
	top = scrollBar(wnd.pane, top, h, wnd.tall)
	if top != wnd.top {
		wnd.top = top
		placeRows()
		call(pInvalidateRect, wnd.pane, 0, 1) // the pattern behind the cards goes with them
	}
}

// scrollBar sets the bar of w, h high, its content tall, scrolled to top; as
// far as it goes.
func scrollBar(w hwnd, top, h, tall int) int {
	top = max(0, min(top, tall-h))
	si := scrollInfo{Mask: sifAll, Max: int32(max(0, tall-1)), Page: uint32(h), Pos: int32(top)}
	si.Size = uint32(28)
	call(pSetScrollInfo, w, sbVert, ptr(&si), 1)
	return top
}

// barTo is where a scroll bar's message takes what is scrolled to top.
func barTo(wp uintptr, top, h, tall int) int {
	switch loword(wp) {
	case sbLineUp:
		return top - px(40, wnd.dpi)
	case sbLineDown:
		return top + px(40, wnd.dpi)
	case sbPageUp:
		return top - h
	case sbPageDown:
		return top + h
	case sbThumbTrk, sbThumbPos:
		return int(hiword(wp))
	case sbTop:
		return 0
	case sbBottom:
		return tall
	}
	return top
}

// wheelTo is where the mouse's wheel takes it.
func wheelTo(wp uintptr, top int) int {
	return top - int(int16(hiword(wp)))*px(48, wnd.dpi)/wheelDelta
}

func paneProc(m uint32, wp, lp uintptr) (uintptr, bool) {
	switch m {
	case wmCommand:
		id, code := int(loword(wp)), int(hiword(wp))
		if code == 0x100 || code == 0x200 {
			call(pInvalidateRect, wnd.pane, 0, 1)
		}
		if id == idBack && code == bnClicked {
			nav.way.Back()
			return 0, true
		}
		if dialCommand(id, code) {
			return 0, true
		}
		if id == idOK && dial.on && call(pGetFocus) == dial.edit { // Enter in the address: a video call
			dialCall(api.WayVideo)
			return 0, true
		}
		if id == idOK { // Enter, in a field: it is given
			for i, r := range wnd.rows {
				if r.edit != 0 && call(pGetFocus) == r.edit {
					set(i, true)
					return 0, true
				}
			}
			pressNext() // in no field: the page's one button
			return 0, true
		}
		i, part := (id-idRow)/rowIDs, (id-idRow)%rowIDs
		if id < idRow || i >= len(wnd.rows) {
			return 0, false
		}
		switch {
		case wnd.rows[i].kind == model.RowChoice:
			r := wnd.rows[i]
			switch {
			case part == 1 && code == bnClicked:
				openChoice(i)
			case part == partOpen && code == bnClicked:
				wnd.m.Open(append(slices.Clone(r.line.Keys), r.line.Choices[model.Ticked(r.line.Choices)].Key), true)
			case part >= partMore && part-partMore < len(r.line.More) && code == bnClicked:
				wnd.m.Do(r.line.Keys, r.line.More[part-partMore])
			}
		case wnd.rows[i].kind == model.RowAct:
			if part == partOpen && code == bnClicked {
				clicked(i)
			}
		case wnd.rows[i].kind == model.RowLink && part == partOpen: // its …: the column it opens
			if code == bnClicked {
				nav.way.Open(wnd.rows[i].line)
			}
		case wnd.rows[i].kind == model.RowMenu: // the row itself does nothing
			if part == partOpen && code == bnClicked {
				openActs(i)
			}
		case part == 1 && code == enKillFocus && grid.child == 0:
			set(i, false)
		case part == 1 && code == enChange && wnd.rows[i].kind == model.RowField && wnd.rows[i].it.Field.Typed && call(pGetFocus) == wnd.rows[i].edit:
			set(i, false)
		case part == 0 && code == bnClicked:
			clicked(i)
		}
		return 0, true
	case wmTimer:
		if wp == turnTimer {
			turns := false
			for _, r := range wnd.rows {
				if r.it.Busy {
					turns = true
					invalidate(r.open)
					invalidate(r.ctl)
				}
			}
			if !turns {
				call(pKillTimer, wnd.pane, turnTimer)
			}
			return 0, true
		}
		// a picture's edge and neon move
		for _, r := range wnd.rows {
			if r.kind == model.RowPicture {
				invalidate(r.ctl)
			}
		}
		return 0, true
	case wmHScroll: // a track bar moved
		const thumbTrack, endTrack = 5, 8
		if c := int(loword(wp)); c == endTrack && wnd.sliding {
			wnd.sliding = false
			Changed()
			return 0, true
		} else if c == thumbTrack {
			wnd.sliding = true
		}
		for i, r := range wnd.rows {
			if r.kind == model.RowSlider && r.edit == lp {
				slid(i, int(send(r.edit, tbmGetPos, 0, 0)))
			}
		}
		return 0, true
	case wmVScroll:
		_, h := clientSize(wnd.pane)
		scrollTo(barTo(wp, wnd.top, h, wnd.tall), h)
		return 0, true
	case wmMouseWheel:
		_, h := clientSize(wnd.pane)
		scrollTo(wheelTo(wp, wnd.top), h)
		return 0, true
	case wmDrawItem:
		d := at[drawItem](lp)
		switch d.Ctl {
		case wnd.back:
			action(d, "\uE72B", normal)
			return 1, true
		case dial.info:
			roundButton(d, signInfo, roundPlain)
			return 1, true
		case dial.voice:
			roundButton(d, signVoice, roundPlain)
			return 1, true
		case dial.video:
			roundButton(d, signVideo, roundPlain)
			return 1, true
		case dial.ghost:
			roundButton(d, signGhost, ghostLook(dial.ghostOn))
			return 1, true
		}
		for i := range wnd.rows {
			if w := wnd.rows[i]; (w.kind == model.RowAct || w.kind == model.RowMenu) && d.Ctl == w.open {
				if w.it.Busy {
					actionOn(d, "", normal, theme.cCard)
					turning(d)
				} else {
					actionOn(d, w.text, normal, theme.cCard)
				}
				return 1, true
			} else if w.kind == model.RowLink && d.Ctl == w.open {
				actionOn(d, furtherSign(w.it), normal, theme.cCard)
				return 1, true
			} else if w.kind == model.RowChoice && d.Ctl == w.edit {
				drawChoice(d)
				return 1, true
			} else if w.kind == model.RowChoice && (d.Ctl == w.open || slices.Contains(w.more, d.Ctl)) {
				actionOn(d, text(d.Ctl), normal, theme.cCard)
				return 1, true
			}
			if wnd.rows[i].ctl == d.Ctl {
				r := &wnd.rows[i]
				if r.kind == model.RowPicture {
					r.face.draw(d)
				} else if r.kind == model.RowRound {
					drawRound(d, r)
				} else if r.kind == model.RowNext {
					drawNext(d, text(d.Ctl))
				} else if r.kind == model.RowBar {
					tone := normal
					if r.it.Act == menus.ActDelete {
						tone = danger
					} else if r.it.Act == menus.ActAdd || r.it.Act == menus.ActSave || r.it.Act == model.ActDone {
						tone = primary
					}
					action(d, text(d.Ctl), tone)
				} else {
					drawCard(d, r)
				}
				return 1, true
			}
		}
		return 0, false
	case wmEraseBkgnd: // the page's grey, the cards under fields and sliders
		dc := wp
		var all rect
		call(pGetClientRect, wnd.pane, ptr(&all))
		surface(dc, wnd.pane, all)
		if wnd.hello {
			wnd.logo.draw(dc)
		}
		if dial.on {
			inputPlate(dc, dial.edit, 12, 9)
		}
		for _, r := range wnd.rows {
			if r.card != (rect{}) && onCard(r.kind) {
				drawPlate(dc, r.card)
				if r.kind == model.RowField {
					inputPlate(dc, r.edit, 8, 7)
				}
			}
		}
		return 1, true
	case wmCtlColorEdit:
		return editColours(wp), true
	case wmCtlColorStat, wmCtlColorBtn: // on the page's grey, or on a card
		call(pSetTextColor, wp, uintptr(theme.cText))
		call(pSetBkMode, wp, transparent)
		for _, r := range wnd.rows {
			if onCard(r.kind) && (lp == r.ctl || lp == r.edit || lp == r.value) {
				return brushOf(theme.cCard), true
			}
			if r.foot != 0 && lp == r.foot || r.kind == model.RowWords && lp == r.ctl {
				call(pSetTextColor, wp, uintptr(theme.cGrey))
			}
		}
		return groundBrush(wp, lp), true
	}
	return 0, false
}

func setID(w hwnd, id int) {
	const gwlpID = ^uintptr(11) // GWLP_ID: -12
	call(pSetWindowLongPtr, w, gwlpID, uintptr(id))
}
