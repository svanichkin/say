//go:build ((linux && !android) || freebsd || netbsd) && cgo

package gtk

/*
#include "say_gtk.h"
*/
import "C"

import "unsafe"

// GTK's calls as this window makes them, its types put right once here.

func ptr(w widget) unsafe.Pointer         { return unsafe.Pointer(w) }
func box(w widget) *C.GtkBox              { return (*C.GtkBox)(ptr(w)) }
func button(w widget) *C.GtkButton        { return (*C.GtkButton)(ptr(w)) }
func labelOf(w widget) *C.GtkLabel        { return (*C.GtkLabel)(ptr(w)) }
func editable(w widget) *C.GtkEditable    { return (*C.GtkEditable)(ptr(w)) }
func rowOf(w widget) *C.AdwPreferencesRow { return (*C.AdwPreferencesRow)(ptr(w)) }
func actionOf(w widget) *C.AdwActionRow   { return (*C.AdwActionRow)(ptr(w)) }

const (
	across = C.GTK_ORIENTATION_HORIZONTAL
	down   = C.GTK_ORIENTATION_VERTICAL
)

// boxOf is a box of those, gap between them.
func boxOf(way C.GtkOrientation, gap int, of ...widget) widget {
	b := C.gtk_box_new(way, C.int(gap))
	for _, w := range of {
		C.gtk_box_append(box(b), w)
	}
	return b
}

// shares is a row whose children have equal shares of its width, as the
// Mac's round buttons stand: each in the middle of its own.
func shares(of ...widget) widget {
	b := boxOf(across, 12, of...)
	C.gtk_box_set_homogeneous(box(b), 1)
	return b
}

func class(w widget, names ...string) widget {
	for _, n := range names {
		C.gtk_widget_add_css_class(w, str(n))
	}
	return w
}

func classIf(w widget, on bool, name string) {
	if on {
		C.gtk_widget_add_css_class(w, str(name))
	} else {
		C.gtk_widget_remove_css_class(w, str(name))
	}
}

// centred has w take no more room than it needs, in the middle of it.
func centred(w widget) widget {
	C.gtk_widget_set_halign(w, C.GTK_ALIGN_CENTER)
	C.gtk_widget_set_valign(w, C.GTK_ALIGN_CENTER)
	return w
}

func expand(w widget, wide, high bool) widget {
	C.gtk_widget_set_hexpand(w, b2c(wide))
	C.gtk_widget_set_vexpand(w, b2c(high))
	return w
}

func margins(w widget, top, side, bottom int) widget {
	C.gtk_widget_set_margin_top(w, C.int(top))
	C.gtk_widget_set_margin_bottom(w, C.int(bottom))
	C.gtk_widget_set_margin_start(w, C.int(side))
	C.gtk_widget_set_margin_end(w, C.int(side))
	return w
}

func sized(w widget, wide, high int) widget {
	C.gtk_widget_set_size_request(w, C.int(wide), C.int(high))
	return w
}

func show(w widget, on bool)   { C.gtk_widget_set_visible(w, b2c(on)) }
func enable(w widget, on bool) { C.gtk_widget_set_sensitive(w, b2c(on)) }
func tip(w widget, s string)   { C.gtk_widget_set_tooltip_text(w, str(s)) }

// words is a label: one line cut at its end, or broken into several (lines
// 0), or one never cut (-1).
func words(s string, lines int, align float32) widget {
	w := C.gtk_label_new(str(s))
	C.say_label_look(w, C.int(lines), C.float(align))
	return w
}

func setWords(w widget, s string) {
	if C.GoString(C.gtk_label_get_text(labelOf(w))) != s {
		C.gtk_label_set_text(labelOf(w), str(s))
	}
}

// icon is the system's icon of that name, side points wide.
func icon(name string, side int) widget {
	w := C.gtk_image_new_from_icon_name(str(name))
	C.gtk_image_set_pixel_size((*C.GtkImage)(ptr(w)), C.int(side))
	return w
}

func setIcon(w widget, name string) {
	C.gtk_image_set_from_icon_name((*C.GtkImage)(ptr(w)), str(name))
}

// iconButton is a flat button of an icon.
func iconButton(name, title string, f func()) widget {
	b := C.gtk_button_new_from_icon_name(str(name))
	centred(b)
	tip(b, title)
	connect(ptr(b), "clicked", f)
	return b
}

// textIn is what is typed in w.
func textIn(w widget) string { return C.GoString(C.gtk_editable_get_text(editable(w))) }

func setText(w widget, s string) {
	if textIn(w) != s {
		C.gtk_editable_set_text(editable(w), str(s))
	}
}

// focused: w, or what is in it, has the keyboard.
func focused(w widget) bool {
	return C.gtk_widget_get_state_flags(w)&C.GTK_STATE_FLAG_FOCUS_WITHIN != 0
}

// shown is a picture of Go's in a widget: its size in points.
func portrait() widget {
	w := C.gtk_picture_new()
	C.gtk_picture_set_can_shrink((*C.GtkPicture)(ptr(w)), 1)
	fit(w, C.GTK_CONTENT_FIT_FILL)
	return w
}

// aside is picture w in the middle of its row, as high as it is: alone in a
// column it would ask to be as high as the column is wide.
func aside(w widget) widget { return centred(boxOf(across, 0, w)) }

func fit(w widget, how C.GtkContentFit) {
	C.gtk_picture_set_content_fit((*C.GtkPicture)(ptr(w)), how)
}

// clear takes all out of box w.
func clearBox(w widget) {
	for c := C.say_child(w); c != nil; c = C.say_child(w) {
		C.gtk_box_remove(box(w), c)
	}
}

// keep holds w while it is in no window.
func keep(w widget) widget {
	C.g_object_ref_sink(C.gpointer(ptr(w)))
	return w
}

// px is n points in the window's pixels.
func px(n int) int { return n * scale() }

func scale() int {
	if win.main == nil {
		return 1
	}
	return max(1, int(C.gtk_widget_get_scale_factor(win.main)))
}
