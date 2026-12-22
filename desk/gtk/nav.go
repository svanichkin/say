//go:build ((linux && !android) || freebsd || netbsd) && cgo

package gtk

/*
#include "say_gtk.h"
*/
import "C"

import (
	"fmt"
	"time"
	"unsafe"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/desk/paint"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus"
)

// The window's way through the menu (model.Way) of GNOME's own controls: the
// first column's pages as a view switcher in the header bar, + of the tab at
// its left, what can be done with the page shown at its right; at the left
// the tab's parts as a sidebar's list.
var nav struct {
	way       *model.Way
	switcher  widget
	tabs      *C.AdwViewStack // the switcher's, its pages empty
	names     []string        // the tabs' keys and names shown
	plus      widget
	doing     widget // the page's buttons
	doingUp   bool   // they are in the header bar (side by side), not by the page's name (one column)
	list      *C.GtkListBox
	parts     []navPart
	of        string      // the tab the list was given
	side      widget      // the parts
	page      widget      // the page at the right (its slider's)
	pageSlide *slider     // the page sliding, side by side
	whole     *slider     // one column: the parts and the page sliding
	shown     model.Shown // the page last drawn: the next slides from it
	bottom    widget      // one column's tabs: floating at the bottom, a capsule
	split     *C.GtkPaned // the parts and the page, its handle dragged: the parts' width (model.Side)
	sideW     int         // the parts' width, points
	keep      *time.Timer // the width kept once the dragging rests
}

type navPart struct {
	key, look string // look: what the row is drawn from
}

// GNOME's icons of the tabs and the parts that are not people, by their keys.
var icons = map[string]string{
	"contacts": "system-users-symbolic", "dial": "call-start-symbolic", "settings": "preferences-system-symbolic",
	"me": "avatar-default-symbolic", "pending": "contact-new-symbolic", "device": "computer-symbolic",
	"interface": "preferences-desktop-appearance-symbolic", "look": "avatar-default-symbolic",
	"voices": "audio-input-microphone-symbolic", "diag": "network-transmit-receive-symbolic",
}

func iconFor(key string) string {
	if n := icons[key]; n != "" {
		return n
	}
	return "folder-symbolic"
}

func makeMenu() widget {
	nav.way = model.NewWay(win.m)
	nav.way.Flush = func() { // a tab's button takes no focus: the field typed in is given first
		at := C.gtk_root_get_focus((*C.GtkRoot)(ptr(win.main)))
		for _, r := range page.rows {
			if r.give != nil && at != nil && (at == r.w || C.gtk_widget_is_ancestor(at, r.w) != 0) {
				r.give(false)
			}
		}
	}
	nav.way.Ask = func(yes func()) { // a form not filled: leave it, losing what is typed?
		lastID++
		asks[lastID] = yes
		C.say_ask(win.main, str(lang.T(lang.FormLeave)), str(lang.T(lang.FormDiscard)), str(lang.T(lang.FormKeep)), C.uintptr_t(lastID))
	}
	nav.tabs = (*C.AdwViewStack)(unsafe.Pointer(keep(C.adw_view_stack_new())))
	nav.switcher = keep(C.adw_view_switcher_new())
	C.adw_view_switcher_set_stack((*C.AdwViewSwitcher)(ptr(nav.switcher)), nav.tabs)
	C.adw_view_switcher_set_policy((*C.AdwViewSwitcher)(ptr(nav.switcher)), C.ADW_VIEW_SWITCHER_POLICY_WIDE)
	connect(unsafe.Pointer(nav.tabs), "notify::visible-child-name", func() {
		if name := C.adw_view_stack_get_visible_child_name(nav.tabs); !win.giving && name != nil {
			nav.way.ChooseTab(C.GoString(name))
			Changed()
		}
	})
	nav.plus = class(iconButton("list-add-symbolic", "", func() { nav.way.Another(); Changed() }), "suggested-action")
	C.adw_header_bar_pack_start(win.header, nav.plus)
	nav.doing = boxOf(across, 6)

	nav.list = (*C.GtkListBox)(unsafe.Pointer(C.gtk_list_box_new()))
	list := widget(unsafe.Pointer(nav.list))
	class(list, "navigation-sidebar")
	C.say_connect(C.gpointer(unsafe.Pointer(nav.list)), str("row-activated"), handler(func(row, _ *C.GValue) bool {
		i := int(C.gtk_list_box_row_get_index((*C.GtkListBoxRow)(unsafe.Pointer(C.g_value_get_object(row)))))
		if !win.giving && i >= 0 && i < len(nav.parts) {
			nav.way.ChoosePart(nav.parts[i].key)
			Changed()
		}
		return false
	}))
	nav.side = class(sized(boxOf(down, 0, expand(scrolled(list), false, true)), model.SideLeast, -1), "say-side")
	nav.pageSlide, nav.page = newSlider(makePage())
	under := C.adw_view_switcher_new() // the same tabs, a second switcher
	C.adw_view_switcher_set_stack((*C.AdwViewSwitcher)(ptr(under)), nav.tabs)
	C.adw_view_switcher_set_policy((*C.AdwViewSwitcher)(ptr(under)), C.ADW_VIEW_SWITCHER_POLICY_NARROW) // the icon over its name, as the Mac's: a phone's width
	nav.bottom = class(boxOf(across, 0, under), "say-tabs")
	C.gtk_widget_set_halign(nav.bottom, C.GTK_ALIGN_CENTER)
	C.gtk_widget_set_valign(nav.bottom, C.GTK_ALIGN_END)
	C.gtk_widget_set_margin_bottom(nav.bottom, 12)
	show(nav.bottom, false)
	over := C.gtk_overlay_new() // the tabs over the columns, not under them
	var split widget
	nav.whole, split = newSlider(makeSplit())
	C.gtk_overlay_set_child((*C.GtkOverlay)(ptr(over)), split)
	C.gtk_overlay_add_overlay((*C.GtkOverlay)(ptr(over)), nav.bottom)
	return over
}

// makeSplit puts the parts and the page side by side, the parts' width
// dragged by the handle between them, from model.SideLeast to SideMost, kept.
func makeSplit() widget {
	nav.split = (*C.GtkPaned)(unsafe.Pointer(C.gtk_paned_new(C.GTK_ORIENTATION_HORIZONTAL)))
	C.gtk_paned_set_start_child(nav.split, nav.side)
	C.gtk_paned_set_end_child(nav.split, nav.page)
	C.gtk_paned_set_resize_start_child(nav.split, 0) // the window's width the page's
	C.gtk_paned_set_shrink_start_child(nav.split, 0)
	C.gtk_paned_set_shrink_end_child(nav.split, 0)
	kept := 0
	if win.o.Side != nil {
		kept = win.o.Side()
	}
	nav.sideW = model.Side(kept)
	C.gtk_paned_set_position(nav.split, C.int(nav.sideW))
	connect(unsafe.Pointer(nav.split), "notify::position", func() {
		if nav.way == nil || nav.way.Alone() { // one column: the parts the whole window's
			return
		}
		at := int(C.gtk_paned_get_position(nav.split))
		side := model.Side(at)
		if side != at {
			C.gtk_paned_set_position(nav.split, C.int(side))
			return
		}
		if nav.sideW = side; win.o.SetSide == nil {
			return
		}
		if nav.keep != nil {
			nav.keep.Stop()
		}
		nav.keep = time.AfterFunc(500*time.Millisecond, func() { win.o.SetSide(side) })
	})
	return widget(unsafe.Pointer(nav.split))
}

// columns shows the parts and the page side by side, or in one column (a
// narrow window: model.Way.Narrow) the parts or the page.
func columns(s model.Shown) {
	alone := nav.way.Alone()
	show(nav.side, !alone || s.List)
	show(nav.page, !alone || !s.List)
	wide := model.SideLeast
	if alone {
		wide = -1 // the whole window's
	}
	expand(sized(nav.side, wide, -1), alone, true)
	if !alone { // side by side again: the width it had
		C.gtk_paned_set_position(nav.split, C.int(nav.sideW))
	}
	// one column: the tabs at the bottom (a phone's), the page's name over it
	show(nav.bottom, alone && !s.Wall)
	show(nav.doing, !alone || !s.List)   // the page's buttons over its page alone
	if up := !alone; up != nav.doingUp { // one column: by the page's name, the header bar too narrow for them and the window's own
		C.g_object_ref(C.gpointer(unsafe.Pointer(nav.doing)))
		if nav.doingUp {
			C.adw_header_bar_remove(win.header, nav.doing)
		} else {
			C.gtk_box_remove(box(page.head), nav.doing)
		}
		if up {
			C.adw_header_bar_pack_end(win.header, nav.doing)
		} else {
			C.gtk_box_append(box(page.head), nav.doing)
		}
		C.g_object_unref(C.gpointer(unsafe.Pointer(nav.doing)))
		nav.doingUp = up
	}
	if alone {
		C.adw_header_bar_set_title_widget(win.header, win.title)
	} else {
		C.adw_header_bar_set_title_widget(win.header, nav.switcher)
	}
}

// scrolled is w scrolled up and down where it does not fit.
func scrolled(w widget) widget {
	s := C.gtk_scrolled_window_new()
	C.gtk_scrolled_window_set_policy((*C.GtkScrolledWindow)(ptr(s)), C.GTK_POLICY_NEVER, C.GTK_POLICY_AUTOMATIC)
	C.gtk_scrolled_window_set_child((*C.GtkScrolledWindow)(ptr(s)), w)
	return s
}

// drawTabs shows the first column's pages as tabs, their short names.
func drawTabs(c model.Column) {
	var names []string
	tabs := model.Tabs(c)
	for _, it := range tabs {
		names = append(names, it.Key+"\x00"+tabName(it))
	}
	if fmt.Sprint(names) != fmt.Sprint(nav.names) {
		for w := C.say_child(widget(unsafe.Pointer(nav.tabs))); w != nil; w = C.say_child(widget(unsafe.Pointer(nav.tabs))) {
			C.adw_view_stack_remove(nav.tabs, w)
		}
		for _, it := range tabs {
			C.adw_view_stack_add_titled_with_icon(nav.tabs, C.adw_bin_new(), str(it.Key), str(tabName(it)), str(iconFor(it.Key)))
		}
		nav.names = names
	}
	C.adw_view_stack_set_visible_child_name(nav.tabs, str(nav.way.Tab))
}

func tabName(it menus.Item) string {
	if it.Short != "" {
		return it.Short
	}
	return model.ItemName(it)
}

// drawParts gives the list the tab's parts: all again when they are others,
// else only those changed.
func drawParts(cs []model.Column) {
	items := model.Parts(cs)
	now := make([]navPart, len(items))
	for i, it := range items {
		now[i] = navPart{it.Key, fmt.Sprint(model.ItemName(it), it.Online, it.Offline, it.Asking, it.Here)}
		if it.Avatar != nil {
			now[i].look += fmt.Sprint(*it.Avatar)
		}
	}
	same := nav.of == nav.way.Tab && len(now) == len(nav.parts)
	for i := range now {
		same = same && now[i].key == nav.parts[i].key
	}
	if !same {
		C.gtk_list_box_remove_all(nav.list)
	}
	for i, it := range items {
		if same && now[i].look == nav.parts[i].look {
			continue
		}
		in := boxOf(across, 10, partPicture(it), expand(words(model.ItemName(it), 1, 0), true, false))
		if there(it) { // whether they are there, at the right edge
			C.gtk_box_append(box(in), dot(it))
		}
		if it.About { // a call in the history: the row calls back, its i is the contact
			key := it.Key
			C.gtk_box_append(box(in), class(iconButton("dialog-information-symbolic", "", func() { nav.way.AboutPart(key); Changed() }), "flat"))
		}
		if same {
			C.gtk_list_box_row_set_child(C.gtk_list_box_get_row_at_index(nav.list, C.int(i)), in)
		} else {
			C.gtk_list_box_append(nav.list, in)
		}
	}
	nav.parts, nav.of = now, nav.way.Tab
	for i, p := range now {
		if p.key == nav.way.Part {
			C.gtk_list_box_select_row(nav.list, C.gtk_list_box_get_row_at_index(nav.list, C.int(i)))
		}
	}
	classIf(nav.side, nav.way.Alone(), "say-alone") // one column: the list alone, none chosen in it
}

const listSide = 32 // a person's picture in the list

// there reports whether it is known of a part, a person, that they are there
// or not (or asked).
func there(it menus.Item) bool { return it.Online || it.Offline || it.Asking || it.Here }

// partPicture is a part's picture: a person's; else GNOME's icon of it.
func partPicture(it menus.Item) widget {
	if it.Avatar == nil && !there(it) {
		return margins(icon(iconFor(it.Key), 16), 8, 8, 8)
	}
	face := sized(portrait(), listSide, listSide)
	picture(face, multiplied(paint.ListFace(it.Avatar, px(listSide), px(13))))
	return centred(face)
}

// dot tells whether a person is there: green, red; grey: still asked, or
// this device.
func dot(it menus.Item) widget {
	d := class(centred(boxOf(across, 0)), "say-dot")
	classIf(d, it.Online, "say-on")
	classIf(d, it.Offline, "say-gone")
	return d
}
