//go:build ((linux && !android) || freebsd || netbsd) && cgo

package gtk

/*
#include "say_gtk.h"
*/
import "C"

import (
	"github.com/svanichkin/say/internal/actions"
	"html"
	"image"
	"slices"
	"strconv"
	"strings"
	"unsafe"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/desk/paint"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
)

// The page at the right: its title (back beside it where a column was opened
// from it), and its lines as GNOME's preferences: boxed lists of rows
// (model.RowKind), a person's picture and the ways to call them over them.

const (
	listFace  = 42 // a person's picture in a row
	pageWide  = 680
	shineRate = 12 // a picture's frames a second while its edge or neon moves
	snowRate  = 30
)

var page struct {
	scroll widget
	back   widget
	title  widget
	head   widget // the back button, the page's name and, in one column, its buttons (nav.doing), as the iPhone's bar
	own    widget // our video over the column
	dial   widget // the address to call
	lines  widget
	rows   []*row
	like   string // the rows' kinds: made again only when it changes
	place  string // which page it is: another, shown from its top
	waits  bool   // a slider held: the rows are made again when it is let go
}

// row is a line of the page as its controls.
type row struct {
	kind  model.RowKind
	line  model.PageLine
	w     widget
	edit  widget // a slider's scale
	value widget // its value
	open  widget // what its button opens or does
	more  []widget
	dot   widget
	mark  widget // ✓
	face  widget
	turn  widget          // a picture's: another one being put
	names string          // a choice's, as given
	give  func(done bool) // a field's: what is typed given to the menu
	card  *image.RGBA
	round int
	shape paint.Shape // the face's shape it was drawn in
	was   menus.Item
}

func makePage() widget {
	page.back = class(iconButton("go-previous-symbolic", "", func() { nav.way.Back() }), "flat", "circular")
	page.title = class(expand(words("", 1, 0), true, false), "title-1")
	page.own = centred(portrait())
	page.dial = makeDial()
	page.lines = expand(boxOf(down, 0), true, true)                                                      // as high as the window: a welcome fills it
	room := sized(boxOf(down, 0, expand(page.own, true, true)), -1, paint.PictureSide+2*paint.GlowRound) // the same whatever its shape
	own.room = room
	page.head = boxOf(across, 8, page.back, page.title)
	all := margins(boxOf(down, 12, page.head, room, page.dial, page.lines), 18, 24, 24)
	clamp := C.adw_clamp_new()
	C.adw_clamp_set_maximum_size((*C.AdwClamp)(ptr(clamp)), pageWide)
	C.adw_clamp_set_child((*C.AdwClamp)(ptr(clamp)), all)
	page.scroll = class(expand(scrolled(clamp), true, true), "say-page")
	every(1000/shineRate, shine)
	return page.scroll
}

func drawPage(s model.Shown) {
	setWords(page.title, s.Title)
	show(page.back, s.Back)
	show(page.head, s.Title != "" || s.Back) // a page with a name of its own (RowTitle): none over it
	showDial(s.Kind == model.PageDial, s.From)
	showOwn(s.Kind != model.PageDial && win.m.Camera(), s.From.Whole)
	if s.Place != page.place {
		page.place, page.like = s.Place, "\x00" // all made again
		C.gtk_adjustment_set_value(C.gtk_scrolled_window_get_vadjustment((*C.GtkScrolledWindow)(ptr(page.scroll))), 0)
	}
	drawRows(s.Lines, s.Kind == model.PageHello)
}

// drawRows shows the page's lines: made again when its rows are others, else
// changed in place; hello: a welcome's, in the middle under Say's icon, its
// button at the bottom.
func drawRows(lines []model.PageLine, hello bool) {
	kinds, like := model.Rows(lines)
	if like != page.like {
		if held() { // the slider under the pointer stays until it is let go
			if !page.waits {
				page.waits = true
				every(60, func() bool {
					if held() {
						return true
					}
					page.waits = false
					Changed()
					return false
				})
			}
			win.giving = true
			for _, r := range page.rows { // those still there shown as they are now
				if k := model.SameRow(lines, kinds, r.line, r.kind); k >= 0 {
					r.fill(lines[k])
				}
			}
			win.giving = false
			return
		}
		clearBox(page.lines)
		clearBox(nav.doing)
		page.rows = page.rows[:0]
		var group, round, said widget
		if hello {
			said = expand(boxOf(down, 8), true, true)
			C.gtk_widget_set_valign(said, C.GTK_ALIGN_CENTER)
			if img := paint.Logo(win.o.Logo, px(paint.LogoSide)); img != nil {
				logo := sized(portrait(), paint.LogoSide, paint.LogoSide)
				picture(logo, img)
				C.gtk_box_append(box(said), margins(aside(logo), 0, 0, 16))
			}
			C.gtk_box_append(box(page.lines), said)
		}
		for i, l := range lines {
			r := makeRow(i, kinds[i], l)
			page.rows = append(page.rows, r)
			switch r.kind {
			case model.RowBar:
				C.gtk_box_append(box(nav.doing), r.w)
				continue
			case model.RowPicture:
				C.gtk_box_append(box(page.lines), r.w)
				group = nil
				continue
			case model.RowTitle, model.RowWords, model.RowNext: // on the page itself
				if hello && r.kind != model.RowNext {
					C.gtk_box_append(box(said), r.w)
				} else {
					C.gtk_box_append(box(page.lines), r.w)
				}
				group = nil
				continue
			case model.RowRound:
				if round == nil {
					round = margins(shares(), 10, 0, 6)
					C.gtk_box_append(box(page.lines), round)
				}
				C.gtk_box_append(box(round), r.w)
				group = nil
				continue
			}
			if group == nil || l.Apart || l.Head != "" {
				group = C.adw_preferences_group_new()
				if l.Head != "" {
					C.adw_preferences_group_set_title((*C.AdwPreferencesGroup)(ptr(group)), str(html.EscapeString(l.Head)))
				}
				if C.say_child(page.lines) != nil {
					margins(group, 18, 0, 0)
				}
				C.gtk_box_append(box(page.lines), group)
			}
			C.adw_preferences_group_add((*C.AdwPreferencesGroup)(ptr(group)), r.w)
			if l.Foot != "" { // what the section is for, under its last line
				C.gtk_box_append(box(page.lines), margins(class(words(l.Foot, 0, 0), "caption", "dim-label"), 6, 12, 0))
				group = nil
			}
		}
		page.like = like
	}
	win.giving = true
	for i, l := range lines {
		page.rows[i].fill(l)
	}
	win.giving = false
}

// held: a slider is being moved.
func held() bool {
	for _, r := range page.rows {
		if r.kind == model.RowSlider && C.gtk_widget_has_css_class(r.edit, str("dragging")) != 0 {
			return true
		}
	}
	return false
}

// press does row i's line as it is now.
func (r *row) press() {
	nav.way.Press(r.line)
	Changed()
}

func (r *row) suffix(w widget) { C.adw_action_row_add_suffix(actionOf(r.w), w) }

func makeRow(i int, kind model.RowKind, l model.PageLine) *row {
	r := &row{kind: kind, line: l}
	it := l.Item
	switch kind {
	case model.RowLink, model.RowLabel, model.RowAct:
		r.w = C.adw_action_row_new()
		r.face = centred(portrait())
		r.suffix(r.face)
		r.mark = class(icon("object-select-symbolic", 16), "accent")
		r.suffix(r.mark)
		if kind == model.RowAct {
			r.open = class(iconButton(actIcon(it), "", r.press), "flat")
			r.suffix(r.open)
		} else if kind == model.RowLink && model.OpensFurther(it) { // its … opens it; the row does what it does, if anything (a voice chosen), as the Mac's
			sign := "view-more-horizontal-symbolic"
			if it.About { // its column tells about what it does (a call in the history: its contact)
				sign = "dialog-information-symbolic"
			}
			r.open = class(iconButton(sign, "", func() { nav.way.Open(r.line); Changed() }), "flat")
			r.suffix(r.open)
			if it.Does {
				C.gtk_list_box_row_set_activatable((*C.GtkListBoxRow)(ptr(r.w)), 1)
				connect(ptr(r.w), "activated", r.press)
			}
		} else if kind == model.RowLink {
			C.gtk_list_box_row_set_activatable((*C.GtkListBoxRow)(ptr(r.w)), 1)
			connect(ptr(r.w), "activated", r.press)
		}
	case model.RowMenu: // its words; the … shows what it does, the row itself nothing
		r.w = C.adw_action_row_new()
		r.open = acts(r)
		r.suffix(r.open)
	case model.RowValue: // GNOME's row of a property: its name small over its words
		r.w = class(C.adw_action_row_new(), "property")
		C.adw_action_row_set_subtitle_selectable(actionOf(r.w), 1)
	case model.RowCheck:
		r.w = C.adw_switch_row_new()
		connect(ptr(r.w), "notify::active", func() {
			if !win.giving {
				r.press()
			}
		})
	case model.RowField:
		r.w = C.adw_entry_row_new()
		classIf(r.w, it.Field.Card, "say-card") // its card's button, no pencil of its own
		give := func(done bool) {
			if win.giving || grid.area != nil {
				return
			}
			v := textIn(r.w)
			win.m.SetField(append(slices.Clone(r.line.Keys), r.line.Item.Key), v, done)
			if done && r.line.Item.Field.Submit {
				setText(r.w, "")
			}
		}
		r.give = give
		connect(ptr(r.w), "entry-activated", func() { give(true) })
		C.say_focus_leave(r.w, handler(plain(func() { give(false) })))
		connect(ptr(r.w), "changed", func() {
			if r.line.Item.Field.Typed {
				give(false)
			}
		})
	case model.RowSlider:
		r.w = C.adw_action_row_new()
		most, step := len(l.Choices)-1, 1
		if !l.Scale {
			most, step = it.Field.Max, max(1, it.Field.Step)
		}
		r.edit = centred(sized(C.gtk_scale_new_with_range(across, 0, C.double(max(1, most)), C.double(step)), 240, -1))
		r.value = words("", 1, 1)
		C.gtk_label_set_width_chars(labelOf(r.value), 6)
		connect(ptr(r.edit), "value-changed", func() {
			if !win.giving {
				r.slid(step)
			}
		})
		r.suffix(r.edit)
		r.suffix(class(r.value, "numeric", "dim-label"))
	case model.RowChoice:
		r.w = C.adw_combo_row_new()
		connect(ptr(r.w), "notify::selected", func() {
			k := int(C.adw_combo_row_get_selected((*C.AdwComboRow)(ptr(r.w))))
			if cs := r.line.Choices; !win.giving && k >= 0 && k < len(cs) && !cs[k].Tick {
				win.m.Do(r.line.Keys, cs[k])
			}
		})
		for k := range l.More {
			b := C.gtk_button_new()
			connect(ptr(b), "clicked", func() { win.m.Do(r.line.Keys, r.line.More[k]) })
			r.more = append(r.more, class(centred(b), "flat"))
			r.suffix(b)
		}
		if l.Edit {
			r.suffix(class(iconButton("document-edit-symbolic", "", func() {
				cs := r.line.Choices
				win.m.Open(append(slices.Clone(r.line.Keys), cs[model.Ticked(cs)].Key), true)
				Changed()
			}), "flat"))
		}
	case model.RowPicture: // pressed: another one chosen
		r.face = portrait()
		over := C.gtk_overlay_new()
		C.gtk_overlay_set_child((*C.GtkOverlay)(ptr(over)), r.face)
		r.turn = C.gtk_spinner_new() // another picture being put
		C.gtk_overlay_add_overlay((*C.GtkOverlay)(ptr(over)), centred(sized(r.turn, 40, 40)))
		r.w = margins(aside(over), 0, 0, 4)
		C.say_clicked(r.w, handler(plain(r.press)))
	case model.RowRound:
		r.w = class(iconButton(wayIcon(it), "", r.press), "say-round")
	case model.RowBar:
		r.w = centred(C.gtk_button_new())
		connect(ptr(r.w), "clicked", r.press)
	case model.RowTitle: // the joining screen's type (join.go)
		r.w = margins(class(words("", 0, 0.5), "title-1"), 0, 0, 12)
		C.gtk_label_set_justify(labelOf(r.w), C.GTK_JUSTIFY_CENTER)
	case model.RowWords:
		r.w = class(words("", 0, 0.5), "dim-label")
		C.gtk_label_set_justify(labelOf(r.w), C.GTK_JUSTIFY_CENTER)
	case model.RowNext: // Enter presses it (the window's default)
		r.open = class(C.gtk_button_new(), "suggested-action", "pill", "say-next")
		connect(ptr(r.open), "clicked", r.press)
		r.w = margins(C.adw_clamp_new(), 24, 0, 8)
		C.adw_clamp_set_maximum_size((*C.AdwClamp)(ptr(r.w)), 420)
		C.adw_clamp_set_child((*C.AdwClamp)(ptr(r.w)), r.open)
	}
	switch kind {
	case model.RowPicture, model.RowRound, model.RowBar, model.RowTitle, model.RowWords, model.RowNext: // no rows of a list
	default:
		C.adw_preferences_row_set_use_markup(rowOf(r.w), 0)
	}
	return r
}

// slid: the slider was moved by the user, to one of its steps.
func (r *row) slid(step int) {
	at := int(C.gtk_range_get_value((*C.GtkRange)(ptr(r.edit)))+0.5*C.double(step)) / step * step
	if cs := r.line.Choices; r.line.Scale {
		if at >= 0 && at < len(cs) && !cs[at].Tick {
			win.m.Do(r.line.Keys, cs[at])
		}
		return
	}
	if f := r.line.Item.Field; strconv.Itoa(at) != f.Value {
		win.m.SetField(append(slices.Clone(r.line.Keys), r.line.Item.Key), strconv.Itoa(at), false)
	}
}

func actIcon(it menus.Item) string {
	switch {
	case it.Field == nil:
		return "edit-copy-symbolic"
	case it.Field.Choose == "folder":
		return "folder-open-symbolic"
	case it.Field.Choose == "image":
		return "image-x-generic-symbolic"
	case it.Field.Choose == "contact":
		return "avatar-default-symbolic"
	}
	return "document-open-symbolic"
}

func wayIcon(it menus.Item) string {
	switch it.Icon {
	case "phone":
		return "call-start-symbolic"
	case "video":
		return "camera-video-symbolic"
	}
	return "security-high-symbolic" // ghost mode's switch
}

// GNOME's icons of what is done with a page.
var doing = map[string]string{
	menus.ActAdd: "list-add-symbolic", menus.ActDelete: "user-trash-symbolic", menus.ActShare: "send-to-symbolic",
	menus.ActCopy: "edit-copy-symbolic", menus.ActSave: "document-save-symbolic",
	model.ActEdit: "document-edit-symbolic", model.ActDone: "object-select-symbolic",
}

// fill puts line l into the row's controls (it may have changed: its text, a
// switch, who is online).
func (r *row) fill(l model.PageLine) {
	was, it := r.was, l.Item
	r.line, r.was = l, it
	text, _ := win.m.ShownAt(l.Keys, it)
	title := func(s string) {
		if C.GoString(C.adw_preferences_row_get_title(rowOf(r.w))) != s {
			C.adw_preferences_row_set_title(rowOf(r.w), str(s))
		}
	}
	switch r.kind {
	case model.RowLink, model.RowLabel:
		title(text)
		classIf(r.w, it.Danger, "error")
		show(r.mark, it.Tick || it.Act == menus.ActSave)
		if there := it.Online || it.Offline || it.Asking; there && r.dot == nil {
			r.dot = dot(it)
			C.adw_action_row_add_prefix(actionOf(r.w), r.dot)
		} else if r.dot != nil {
			show(r.dot, there)
			classIf(r.dot, it.Online, "say-on")
			classIf(r.dot, it.Offline, "say-gone")
		}
		show(r.face, it.Avatar != nil)
		if it.Avatar != nil && (!model.SameFace(was, it) || r.shape != paint.ShapeNow(it.Avatar)) {
			img := paint.RowFace(it.Avatar, px(listFace), px(14))
			r.shape = paint.ShapeNow(it.Avatar)
			sized(r.face, img.Rect.Dx()/scale(), img.Rect.Dy()/scale())
			picture(r.face, multiplied(img))
		}
	case model.RowAct:
		show(r.mark, false)
		show(r.face, false)
		name := it.Text
		enable(r.open, !it.Busy)
		if it.Busy { // what it gives being made
			if !was.Busy {
				turn := C.gtk_spinner_new()
				C.gtk_spinner_start((*C.GtkSpinner)(ptr(turn)))
				C.gtk_button_set_child(button(r.open), turn)
			}
		} else if it.Field != nil {
			name = it.Field.Placeholder
		} else if done := text != it.Text; done { // its flash
			tip(r.open, text)
			C.gtk_button_set_icon_name(button(r.open), str("object-select-symbolic"))
		} else {
			C.gtk_button_set_icon_name(button(r.open), str(actIcon(it)))
		}
		title(name)
	case model.RowMenu:
		title(it.Text)
	case model.RowValue:
		title(model.FieldName(it.Field))
		C.adw_action_row_set_subtitle(actionOf(r.w), str(it.Field.Value))
	case model.RowCheck:
		title(text)
		C.adw_switch_row_set_active((*C.AdwSwitchRow)(ptr(r.w)), b2c(it.State == "on"))
	case model.RowField:
		title(model.FieldName(it.Field))
		if !focused(r.w) { // not while typed in
			setText(r.w, it.Field.Value)
		}
	case model.RowSlider:
		if l.Scale {
			at := model.Ticked(l.Choices)
			title(model.ItemName(it))
			C.gtk_range_set_value((*C.GtkRange)(ptr(r.edit)), C.double(at))
			setWords(r.value, l.Choices[at].Text)
			break
		}
		title(it.Field.Placeholder)
		v, _ := strconv.Atoi(it.Field.Value)
		if !held() {
			C.gtk_range_set_value((*C.GtkRange)(ptr(r.edit)), C.double(v))
		}
		setWords(r.value, it.Field.Value+it.Field.Suffix)
	case model.RowChoice:
		title(model.ItemName(it))
		names := make([]string, len(l.Choices))
		for k, c := range l.Choices {
			names[k], _ = win.m.ShownAt(l.Keys, c)
		}
		combo := (*C.AdwComboRow)(ptr(r.w))
		if all := strings.Join(names, "\x00"); all != r.names {
			r.names = all
			list := C.gtk_string_list_new(nil)
			for _, n := range names {
				C.gtk_string_list_append(list, str(n))
			}
			C.adw_combo_row_set_model(combo, (*C.GListModel)(unsafe.Pointer(list)))
			C.g_object_unref(C.gpointer(unsafe.Pointer(list)))
		}
		C.adw_combo_row_set_selected(combo, C.guint(model.Ticked(l.Choices)))
		for k, b := range r.more {
			name, _ := win.m.ShownAt(l.Keys, l.More[k])
			C.gtk_button_set_label(button(b), str(name))
		}
	case model.RowPicture:
		if r.card == nil || !model.SameFace(was, it) || r.shape != paint.ShapeNow(it.Avatar) {
			r.card, r.round = paint.CardFace(it.Avatar, px(paint.PictureSide))
			r.shape = paint.ShapeNow(it.Avatar)
			wear(r.face, r.card, paint.FaceOf(it.Avatar), r.round)
		}
		show(r.turn, it.Busy)
		C.gtk_spinner_set_spinning((*C.GtkSpinner)(ptr(r.turn)), b2c(it.Busy))
		if it.Busy {
			C.gtk_widget_set_opacity(r.face, 0.5)
		} else {
			C.gtk_widget_set_opacity(r.face, 1)
		}
	case model.RowTitle, model.RowWords:
		setWords(r.w, text)
	case model.RowNext:
		C.gtk_button_set_label(button(r.open), str(text))
		C.gtk_window_set_default_widget(window(), r.open)
	case model.RowRound:
		tip(r.w, text)
		classIf(r.w, it.State == "on", "say-lit")
	case model.RowBar:
		tip(r.w, model.ItemName(it))
		if name := doing[it.Act]; name != "" && text == model.Sign(it) {
			C.gtk_button_set_icon_name(button(r.w), str(name))
		} else {
			C.gtk_button_set_label(button(r.w), str(text)) // a delete pressed once: its Confirm
		}
		classIf(r.w, it.Act == menus.ActDelete, "destructive-action")
		classIf(r.w, it.Act == menus.ActSave || it.Act == menus.ActAdd || it.Act == model.ActDone, "suggested-action")
	}
	enable(r.w, !it.Off)
}

// wear shows picture img (opaque, left as it is) of one shown as f in w with the effects, its
// corners round of 100, the neon outside it.
func wear(w widget, img *image.RGBA, f look.Face, round int) {
	k := scale()
	m := 0
	if f.Shine().Neon > 0 {
		m = paint.GlowRound * k
	}
	copied := *img
	copied.Pix = slices.Clone(img.Pix)
	out := paint.Dressed(&copied, f, round, m, nil)
	sized(w, out.Rect.Dx()/k, out.Rect.Dy()/k)
	picture(w, out)
}

// shine moves the edges and the neons of the pictures shown.
func shine() bool {
	if !win.shown {
		return true
	}
	if talk.dial || talk.ring != nil {
		if paint.FaceOf(calling.who).Shine().Motion > 0 {
			wearCalling()
		}
		return true
	}
	if !talk.on && !joining.on {
		for _, r := range page.rows {
			if r.kind == model.RowPicture && r.card != nil && paint.FaceOf(r.line.Item.Avatar).Shine().Motion > 0 {
				wear(r.face, r.card, paint.FaceOf(r.line.Item.Avatar), r.round)
			}
		}
	}
	return true
}

// Our video over a column opened from an item with Camera (Appearance), as
// the Mac's OwnVideo: in the shape people are shown in; whole (a picture is
// taken from it): the camera's middle square. No frames: the snow, moving.
var own struct {
	on, whole, ticking bool
	room               widget
}

func showOwn(on, whole bool) {
	on = on && win.shown
	own.on, own.whole = on, whole
	show(own.room, on)
	if on && !own.ticking {
		own.ticking = true
		drawOwn()
		every(1000/snowRate, func() bool {
			if !own.on {
				own.ticking = false
				return false
			}
			drawOwn()
			return true
		})
	}
}

func drawOwn() {
	ratio, round := look.FaceShape(1, -1)
	if own.whole {
		ratio = 1
	}
	w, h := look.FaceIn(float64(px(paint.PictureSide)), ratio)
	img := image.NewRGBA(image.Rect(0, 0, int(w), int(h)))
	if fw, fh, rgba, _, ok := win.m.Picture(); ok && fw > 0 && fh > 0 && len(rgba) >= fw*fh*4 {
		paint.Fill(img, rgba, fw, fh)
	} else {
		paint.Snow(img)
	}
	if round < 0 || own.whole { // a card's corners, no effects
		paint.Cut(img, px(12)*200/max(1, min(int(w), int(h))))
		sized(page.own, int(w)/scale(), int(h)/scale())
		picture(page.own, multiplied(img))
		return
	}
	wear(page.own, img, look.FaceNow(), round)
}

// The first column's field (an address to call) is a page of its own, as the
// Mac's tab: the field, then round buttons: a call by voice, by video, ghost
// mode's switch. Enter calls by video.
var dial struct {
	edit, voice, video, ghost, info widget
	on, ghostOn                     bool
}

func makeDial() widget {
	dial.edit = C.adw_entry_row_new()
	C.adw_preferences_row_set_use_markup(rowOf(dial.edit), 0)
	connect(ptr(dial.edit), "entry-activated", func() { dialCall(api.WayVideo) })
	connect(ptr(dial.edit), "changed", dialTyped)
	dial.voice = class(iconButton("call-start-symbolic", "", func() { dialCall(api.WayVoice) }), "say-round")
	dial.video = class(iconButton("camera-video-symbolic", "", func() { dialCall(api.WayVideo) }), "say-round")
	dial.info = class(iconButton("dialog-information-symbolic", "", func() {
		win.m.LookupDial(textIn(dial.edit), dial.ghostOn)
	}), "say-round")
	dial.ghost = class(iconButton("security-high-symbolic", "", func() {
		dial.ghostOn = !dial.ghostOn
		classIf(dial.ghost, dial.ghostOn, "say-lit")
		dialTyped()
	}), "say-round")
	group := C.adw_preferences_group_new()
	C.adw_preferences_group_add((*C.AdwPreferencesGroup)(ptr(group)), dial.edit)
	return boxOf(down, 18, group, shares(dial.voice, dial.video, dial.ghost, dial.info))
}

func showDial(on bool, it menus.Item) {
	show(page.dial, on)
	if on {
		tip(dial.voice, lang.T(lang.CallPlain)) // in the language now chosen
		tip(dial.video, lang.T(lang.CallVideo))
		tip(dial.ghost, menus.GhostMode())
		tip(dial.info, menus.ServiceLookupName()+" · "+menus.ServiceLookupNotice())
		C.adw_preferences_row_set_title(rowOf(dial.edit), str(it.Field.Placeholder))
		if !dial.on {
			C.gtk_widget_grab_focus(dial.edit)
		}
	}
	dial.on = on
	dialTyped()
}

// dialTyped: the call buttons only with an address typed.
func dialTyped() {
	addr := strings.TrimSpace(textIn(dial.edit))
	some := addr != ""
	enable(dial.info, !dial.ghostOn && menus.CanLookupService(addr))
	enable(dial.voice, some)
	enable(dial.video, some)
}

// dialCall calls the address typed, the way way; not an address: a beep, the
// field kept to be put right.
func dialCall(way int) {
	addr := strings.TrimSpace(textIn(dial.edit))
	if addr == "" {
		return
	}
	ghost := dial.ghostOn
	go func() {
		if err := actions.Current().DialAddress(addr, way, ghost); err != nil {
			do(func() {
				C.gtk_widget_error_bell(dial.edit)
				C.gtk_widget_grab_focus(dial.edit)
			})
		}
	}()
}

// acts is row r's …: pressed, what it does (its line's More) in a popover,
// each a button doing it by the line's keys; one that deletes reads its
// Confirm after a first press, the second does it (as Say's own menus).
func acts(r *row) widget {
	mb := class(C.gtk_menu_button_new(), "flat")
	C.gtk_menu_button_set_icon_name((*C.GtkMenuButton)(ptr(mb)), str("view-more-horizontal-symbolic"))
	centred(mb)
	pop := C.gtk_popover_new()
	list := boxOf(down, 2)
	margins(list, 4, 4, 4)
	C.gtk_popover_set_child((*C.GtkPopover)(ptr(pop)), list)
	C.gtk_menu_button_set_popover((*C.GtkMenuButton)(ptr(mb)), pop)
	connect(ptr(pop), "show", func() { // made as it opens: the line as it is now
		clearBox(list)
		for _, a := range r.line.More {
			b := class(C.gtk_button_new_with_label(str(a.Text)), "flat")
			C.gtk_widget_set_halign(b, C.GTK_ALIGN_FILL)
			C.gtk_label_set_xalign((*C.GtkLabel)(ptr(C.gtk_button_get_child(button(b)))), 0)
			classIf(b, a.Danger, "error")
			C.gtk_widget_set_sensitive(b, b2c(!a.Off))
			armed := false
			connect(ptr(b), "clicked", func() {
				if a.Danger && a.Confirm != "" && !armed { // asked once more
					armed = true
					C.gtk_button_set_label(button(b), str(a.Confirm))
					return
				}
				C.gtk_popover_popdown((*C.GtkPopover)(ptr(pop)))
				win.m.Do(r.line.Keys, a)
			})
			C.gtk_box_append(box(list), b)
		}
	})
	return mb
}
