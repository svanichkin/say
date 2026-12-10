//go:build windows

package win

import (
	"github.com/svanichkin/say/menus"
	"image"
	"reflect"
	"strconv"
	"strings"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/saycore/api"
)

// A row is an item of the column on top as Windows' controls:
//   - one that opens a column, does something, is a person, a switch, a
//     choice or words alone: a card, as Settings' rows (card_windows.go);
//   - a field: a card, its name at the left, an edit field at the right
//     (Enter gives it, as leaving it);
//     a file of a kind: a command link that opens Windows' chooser;
//   - a slider: a card, its name, a track bar, its value;
//   - the items under the line (+, delete, copy, share): buttons in a row
//     at the end, their signs Windows' icons; a delete's second press reads
//     its Confirm. < and x are not rows: the window's back button and the
//     list at the left are theirs;
//   - a person's picture alone: the picture.
type row struct {
	kind  int
	it    menus.Item
	i     int    // its item's place in the column
	ctl   hwnd   // the control (a field's: its name)
	edit  hwnd   // a field's edit, a slider's track bar
	value hwnd   // a slider's value
	text  string // a card's words
	shown string // the words it was last drawn with
	card  rect   // a field's or a slider's card, drawn on the page under its controls
	icon  uintptr
	iw    int // its face's width, device pixels (its height: ih)
	ih    int
	shape [2]int // the face's shape it was drawn in (faceNow)
	high  int    // its height, device pixels
}

const (
	kLink  = iota // a card that does something
	kCheck        // a card with a switch
	kField
	kSlider
	kLabel
	kPicture
	kBar
)

const (
	idBack = 100
	idRow  = 1000 // + 4 × row, + the control's part
)

// kindOf is the row an item makes.
func kindOf(it menus.Item) int {
	switch {
	case it.Bottom || it.Act != "" && it.Text == "":
		return kBar
	case it.Picture:
		return kPicture
	case it.Field != nil && it.Field.Choose != "":
		return kLink
	case model.Slides(it):
		return kSlider
	case model.Types(it):
		return kField
	case it.State != "":
		return kCheck
	case it.Opens || it.Does || it.Icon != "" || it.Avatar != nil || model.Chosen(it):
		return kLink
	}
	return kLabel
}

// drawRows shows column c (at index at of the model's columns) in the pane:
// made again when its rows are others, else changed in place.
func drawRows(at int, c model.Column) {
	var at2 []int // the items shown, by their place in the column
	for i, it := range c.Items {
		if !it.Back && !it.Close {
			at2 = append(at2, i)
		}
	}
	var shape strings.Builder
	for _, i := range at2 {
		it := c.Items[i]
		shape.WriteString(strconv.Itoa(kindOf(it)) + it.Key + "\x00")
	}
	if shape.String() != wnd.shape {
		for _, r := range wnd.rows {
			for _, w := range []hwnd{r.ctl, r.edit, r.value} {
				if w != 0 {
					call(pDestroyWindow, w)
					delete(placed, w) // its handle may come again, for another
				}
			}
			if r.icon != 0 {
				call(pDestroyIcon, r.icon)
			}
		}
		wnd.rows = wnd.rows[:0]
		for k, i := range at2 {
			r := makeRow(k, c.Items[i])
			r.i = i
			wnd.rows = append(wnd.rows, r)
		}
		wnd.shape = shape.String()
	}
	for k, i := range at2 {
		fillRow(&wnd.rows[k], at, c.Items[i])
	}
	placeRows()
}

func makeRow(i int, it menus.Item) row {
	r := row{kind: kindOf(it), it: it}
	id := idRow + 4*i
	switch r.kind {
	case kLink, kCheck:
		r.ctl = control(wnd.pane, "BUTTON", "", bsOwnerDraw|wsTabStop, id)
	case kField:
		r.ctl = control(wnd.pane, "STATIC", "", ssLeft|ssNoPrefix|ssEndEllipsis, id)
		send(r.ctl, wmSetFont, fonts.nav, 1)
		r.edit = create(wsExClientEdge, "EDIT", "", wsChild|wsVisible|wsTabStop|esAutoHScroll, 0, 0, 0, 0, wnd.pane)
		setID(r.edit, id+1)
		send(r.edit, wmSetFont, fonts.text, 1)
	case kSlider:
		r.ctl = control(wnd.pane, "STATIC", "", ssLeft|ssNoPrefix|ssEndEllipsis, id)
		send(r.ctl, wmSetFont, fonts.nav, 1)
		r.edit = control(wnd.pane, "msctls_trackbar32", "", wsTabStop|tbsHorz|tbsNoTicks|tbsBoth, id+1)
		r.value = control(wnd.pane, "STATIC", "", ssRight|ssNoPrefix, id+2)
		send(r.value, wmSetFont, fonts.nav, 1)
		send(r.edit, tbmSetRange, 1, uintptr(it.Field.Max)<<16)
		step := max(1, it.Field.Step)
		send(r.edit, tbmSetLine, 0, uintptr(step))
		send(r.edit, tbmSetPage, 0, uintptr(step))
	case kPicture:
		r.ctl = control(wnd.pane, "STATIC", "", ssBitmap|ssCenterImage, id)
	case kBar:
		r.ctl = control(wnd.pane, "BUTTON", "", bsPushButton|wsTabStop, id)
	default: // words alone: a card, nothing done when it is clicked
		r.ctl = control(wnd.pane, "BUTTON", "", bsOwnerDraw, id)
	}
	return r
}

// fillRow puts item it into the row's controls (it may have changed: its
// text, a switch, who is online).
func fillRow(r *row, at int, it menus.Item) {
	was := r.it
	r.it = it
	shown, _ := wnd.m.Shown(at, it)
	switch r.kind {
	case kLink, kCheck, kLabel:
		r.text = shown
		if it.Field != nil && it.Field.Choose != "" {
			r.text = it.Field.Placeholder
		}
		setText(r.ctl, r.text) // what a screen reader says
		if it.Avatar != nil && (r.icon == 0 || !sameAvatar(was, it) || r.shape != faceNow()) {
			if r.icon != 0 {
				call(pDestroyIcon, r.icon)
			}
			var img *image.RGBA
			img, r.iw, r.ih = rowFace(it.Avatar, px(40, wnd.dpi))
			r.icon = iconOf(img)
			r.shape = faceNow()
			r.shown = "" // drawn again with it
		}
		if r.shown != r.text || !reflect.DeepEqual(was, it) {
			r.shown = r.text
			call(pInvalidateRect, r.ctl, 0, 0) // drawn again only when it changed (not with each frame of our video)
		}
	case kField:
		setText(r.ctl, it.Field.Placeholder+suffix(it.Field))
		if call(pGetFocus) != r.edit && text(r.edit) != it.Field.Value { // not while typed in
			setText(r.edit, it.Field.Value)
		}
	case kSlider:
		setText(r.ctl, it.Field.Placeholder)
		v, _ := strconv.Atoi(it.Field.Value)
		send(r.edit, tbmSetPos, 1, uintptr(v))
		setText(r.value, it.Field.Value+it.Field.Suffix)
	case kPicture:
		if r.icon == 0 || !sameAvatar(was, it) || r.shape != faceNow() {
			if r.icon != 0 {
				call(pDeleteObject, r.icon)
			}
			img := cardFace(it.Avatar, px(160, wnd.dpi))
			r.iw, r.ih = img.Bounds().Dx(), img.Bounds().Dy()
			r.icon = dibOf(img)
			r.shape = faceNow()
			send(r.ctl, stmSetImage, imageBitmap, r.icon)
		}
	case kBar:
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

func suffix(f *menus.Field) string {
	if f.Suffix == "" {
		return ""
	}
	return ", " + strings.TrimSpace(f.Suffix)
}

// Windows' icons (Segoe Fluent Icons) for the items under the line.
var glyphs = map[string]string{
	menus.ActAdd:    "",
	menus.ActDelete: "",
	menus.ActShare:  "",
	menus.ActCopy:   "",
	menus.ActSave:   "",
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

func sameAvatar(a, b menus.Item) bool {
	if a.Avatar == nil || b.Avatar == nil {
		return false
	}
	return *a.Avatar == *b.Avatar && a.Online == b.Online && a.Offline == b.Offline && a.Asking == b.Asking && a.Here == b.Here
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
	if call(pIsWindowVisible, wnd.back) != 0 {
		move(wnd.back, x, y, line, line)
		x += line + gap
	}
	move(wnd.head, x, y, w-x-pad, px(40, wnd.dpi))
	y += px(56, wnd.dpi)
	inner := min(w-2*pad, px(1000, wnd.dpi)) // as wide as Settings' cards go
	if dial.on {
		y = placeDial(pad, y, inner)
	}
	if own.view != 0 && call(pIsWindowVisible, own.view) != 0 { // our video over the column
		ow, oh := ownSize()
		move(own.view, pad, y, ow, oh)
		y += oh + px(16, wnd.dpi)
	}
	barX := pad
	for i := range wnd.rows {
		r := &wnd.rows[i]
		if i > 0 && r.it.Apart && r.kind != kBar {
			y += px(20, wnd.dpi) // a block of its own
		}
		switch r.kind {
		case kBar:
			if i == 0 || wnd.rows[i-1].kind != kBar {
				y += px(12, wnd.dpi)
				barX = pad
			}
			bw := px(44, wnd.dpi)
			if t := text(r.ctl); len([]rune(t)) > 1 {
				bw = px(16, wnd.dpi) + px(8, wnd.dpi)*len([]rune(t))
			}
			move(r.ctl, barX, y, bw, line)
			barX += bw + gap
			if i == len(wnd.rows)-1 || wnd.rows[i+1].kind != kBar {
				y += line + gap
			}
			continue
		case kLink, kCheck, kLabel:
			r.high = px(48, wnd.dpi)
			move(r.ctl, pad, y, inner, r.high)
			y += r.high + px(4, wnd.dpi) // cards nearly touch
			continue
		case kField, kSlider: // a card: the name at the left, the control at the right
			r.high = px(56, wnd.dpi)
			r.card = rect{int32(pad), int32(y), int32(pad + inner), int32(y + r.high)}
			in := px(16, wnd.dpi)
			mid := y + r.high/2
			cw := min(inner/2, px(360, wnd.dpi)) // the control's width
			right := pad + inner - in
			if r.kind == kSlider {
				vw := px(48, wnd.dpi)
				move(r.value, right-vw, mid-px(10, wnd.dpi), vw, px(20, wnd.dpi))
				right -= vw + gap
				move(r.edit, right-cw, mid-line/2, cw, line)
			} else {
				move(r.edit, right-cw, mid-px(13, wnd.dpi), cw, px(26, wnd.dpi))
			}
			move(r.ctl, pad+in, mid-px(11, wnd.dpi), right-cw-gap-pad-in, px(22, wnd.dpi))
			y += r.high + px(4, wnd.dpi)
			continue
		case kPicture: // at the left, where the cards begin, as Settings' own picture
			r.high = max(r.ih, px(40, wnd.dpi))
			move(r.ctl, pad, y, max(r.iw, px(40, wnd.dpi)), r.high)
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
}

// scrollTo scrolls the pane to top (as far as the rows go), its bar told.
func scrollTo(top, h int) {
	top = max(0, min(top, wnd.tall-h))
	si := scrollInfo{Mask: sifAll, Max: int32(wnd.tall), Page: uint32(h), Pos: int32(top)}
	si.Size = uint32(28)
	call(pSetScrollInfo, wnd.pane, sbVert, ptr(&si), 1)
	if top != wnd.top {
		wnd.top = top
		placeRows()
	}
}

func paneProc(m uint32, wp, lp uintptr) (uintptr, bool) {
	switch m {
	case wmCommand:
		id, code := int(loword(wp)), int(hiword(wp))
		if id == idBack && code == bnClicked {
			wnd.m.Back()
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
				}
			}
			return 0, true
		}
		i, part := (id-idRow)/4, (id-idRow)%4
		if id < idRow || i >= len(wnd.rows) {
			return 0, false
		}
		switch {
		case part == 1 && code == enKillFocus:
			set(i, false)
		case part == 0 && code == bnClicked:
			wnd.m.Click(wnd.rows[i].i)
		}
		return 0, true
	case wmHScroll: // a track bar moved
		for i, r := range wnd.rows {
			if r.kind == kSlider && r.edit == lp {
				slid(i, int(send(r.edit, tbmGetPos, 0, 0)))
			}
		}
		return 0, true
	case wmVScroll:
		_, h := clientSize(wnd.pane)
		top := wnd.top
		switch loword(wp) {
		case sbLineUp:
			top -= px(40, wnd.dpi)
		case sbLineDown:
			top += px(40, wnd.dpi)
		case sbPageUp:
			top -= h
		case sbPageDown:
			top += h
		case sbThumbTrk, sbThumbPos:
			top = int(hiword(wp))
		case sbTop:
			top = 0
		case sbBottom:
			top = wnd.tall
		}
		scrollTo(top, h)
		return 0, true
	case wmMouseWheel:
		_, h := clientSize(wnd.pane)
		scrollTo(wnd.top-int(int16(hiword(wp)))*px(48, wnd.dpi)/wheelDelta, h)
		return 0, true
	case wmDrawItem:
		d := at[drawItem](lp)
		for i := range wnd.rows {
			if wnd.rows[i].ctl == d.Ctl {
				drawCard(d, &wnd.rows[i])
				return 1, true
			}
		}
		return 0, false
	case wmEraseBkgnd: // the page's grey, the cards under fields and sliders
		dc := wp
		var all rect
		call(pGetClientRect, wnd.pane, ptr(&all))
		call(pFillRect, dc, ptr(&all), brushOf(cPage))
		for _, r := range wnd.rows {
			if r.card != (rect{}) && (r.kind == kField || r.kind == kSlider) {
				drawPlate(dc, r.card)
			}
		}
		return 1, true
	case wmCtlColorStat, wmCtlColorBtn: // on the page's grey, or on a card
		call(pSetBkMode, wp, transparent)
		for _, r := range wnd.rows {
			if (r.kind == kField || r.kind == kSlider) && (lp == r.ctl || lp == r.edit || lp == r.value) {
				return brushOf(cCard), true
			}
		}
		return brushOf(cPage), true
	}
	return 0, false
}

func setID(w hwnd, id int) {
	const gwlpID = ^uintptr(11) // GWLP_ID: -12
	call(pSetWindowLongPtr, w, gwlpID, uintptr(id))
}
