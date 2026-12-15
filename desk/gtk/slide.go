//go:build ((linux && !android) || freebsd || netbsd) && cgo

package gtk

/*
#include "say_gtk.h"
*/
import "C"

import (
	"unsafe"

	"github.com/svanichkin/say/desk/model"
)

// slideMs is how long a page slides, as the iPhone's and Android's.
const slideMs = 300

// slider holds a page and a still picture of it: a page pushed (deeper)
// slides in from the right over the picture of the one before, one popped
// (back) from the left (model.Slide), GTK's own stack sliding them.
type slider struct {
	stack *C.GtkStack
	live  widget // the page
	still widget // the page as it was, while the new one slides in
}

// newSlider is live in a slider; its widget is the slider's.
func newSlider(live widget) (*slider, widget) {
	s := &slider{stack: (*C.GtkStack)(unsafe.Pointer(C.gtk_stack_new())), live: live, still: C.gtk_picture_new()}
	C.gtk_picture_set_can_shrink((*C.GtkPicture)(ptr(s.still)), 1)
	C.gtk_stack_set_transition_duration(s.stack, slideMs)
	C.gtk_stack_add_named(s.stack, live, str("live"))
	C.gtk_stack_add_named(s.stack, s.still, str("still"))
	C.gtk_stack_set_visible_child_name(s.stack, str("live"))
	connect(unsafe.Pointer(s.stack), "notify::transition-running", func() { // slid: the picture let go
		if C.gtk_stack_get_transition_running(s.stack) == 0 {
			C.gtk_picture_set_paintable((*C.GtkPicture)(ptr(s.still)), nil)
		}
	})
	return s, (widget)(unsafe.Pointer(s.stack))
}

// slide draws the page anew (draw), sliding it in the way of way
// (model.Slide: 1 deeper, -1 back, 0 in place) over the picture of it as it
// was; on a page not on the screen, in place.
func (s *slider) slide(way int, draw func()) {
	if way == 0 || C.gtk_widget_get_mapped(s.live) == 0 {
		draw()
		return
	}
	shown := C.gtk_widget_paintable_new(s.live)
	still := C.gdk_paintable_get_current_image(shown)
	C.g_object_unref(C.gpointer(unsafe.Pointer(shown)))
	C.gtk_picture_set_paintable((*C.GtkPicture)(ptr(s.still)), still)
	C.g_object_unref(C.gpointer(unsafe.Pointer(still)))
	C.gtk_stack_set_transition_type(s.stack, C.GTK_STACK_TRANSITION_TYPE_NONE)
	C.gtk_stack_set_visible_child_name(s.stack, str("still"))
	draw()
	kind := C.GtkStackTransitionType(C.GTK_STACK_TRANSITION_TYPE_SLIDE_LEFT) // deeper: in from the right
	if way < 0 {
		kind = C.GTK_STACK_TRANSITION_TYPE_SLIDE_RIGHT
	}
	C.gtk_stack_set_transition_type(s.stack, kind)
	C.gtk_stack_set_visible_child_name(s.stack, str("live"))
}

// slid is the slider a page goes from was to now in: the page's alone side
// by side, the whole of one column (the parts and the page in turn).
func slid(was, now model.Shown) (*slider, int) {
	if nav.way.Alone() {
		return nav.whole, model.Slide(was, now)
	}
	return nav.pageSlide, model.Slide(was, now)
}
