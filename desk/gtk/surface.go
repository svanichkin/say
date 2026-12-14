//go:build ((linux && !android) || freebsd || netbsd) && cgo

package gtk

/*
#include "say_gtk.h"
*/
import "C"

import (
	"image"
	"slices"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/internal/surface"
)

var Surface = surface.Driver{Draw: drawGrid, Mount: mountGrid, Hide: func(int) { Window(false) }, Release: releaseGrid, Paint: paintGrid, Show: raiseGrid, Tick: tickGrid}
var gridSeq atomic.Int64
var grid struct {
	surface.Host
	area, stack widget
	canvas      *C.GtkGLArea
	gl          *surface.GL
	scene       *surface.Scene
	rendered    bool
	// tick gives the glints' pictures on the window's thread, on the
	// area's frame clock (say_grid_beat).
	tick func(time.Time) (*image.RGBA, []image.Rectangle, bool, time.Duration)
}

func mountGrid(send func(surface.Event)) int {
	id := int(gridSeq.Add(1))
	do(func() {
		if win.main == nil {
			return
		}
		visible := C.gtk_widget_get_visible(win.main) != 0
		if !visible {
			takePlace()
		}
		grid.Host = surface.Host{ID: id, Send: send}
		grid.area = C.say_grid_new(C.int(id))
		grid.stack = C.gtk_overlay_new()
		C.gtk_overlay_set_child((*C.GtkOverlay)(ptr(grid.stack)), grid.area)
		shown(false)
		C.gtk_stack_set_transition_type(win.screens, C.GTK_STACK_TRANSITION_TYPE_NONE)
		C.gtk_stack_add_named(win.screens, grid.stack, str("classic"))
		C.gtk_stack_set_visible_child(win.screens, grid.stack)
		show(nav.plus, false)
		show(nav.doing, false)
		C.adw_header_bar_set_title_widget(win.header, win.title)
		setTitle("Say")
		openGridGL(id)
		connect(ptr(grid.area), "resize", sizeGrid)
		connect(ptr(grid.area), "notify::scale-factor", sizeGrid)
		C.gtk_window_present(window())
		if !visible {
			toPlace()
		}
		C.gtk_widget_grab_focus(grid.area)
		sizeGrid()
	})
	return id
}

func sizeGrid() {
	if grid.area == nil {
		return
	}
	scale := int(C.gtk_widget_get_scale_factor(grid.area))
	grid.Layout(int(C.gtk_widget_get_width(grid.area))*scale, int(C.gtk_widget_get_height(grid.area))*scale, 96*scale)
}
func raiseGrid(id int) {
	do(func() {
		if grid.Active(id) {
			C.gtk_window_present(window())
			C.gtk_widget_grab_focus(grid.area)
		}
	})
}
func releaseGrid(id int) {
	do(func() {
		if !grid.Active(id) {
			return
		}
		tellPlace()
		closeGridGL()
		area := grid.stack
		grid.stack = nil
		grid.Host = surface.Host{}
		grid.area, grid.tick = nil, nil
		C.gtk_stack_remove(win.screens, area)
		screen()
		C.gtk_stack_set_transition_type(win.screens, C.GTK_STACK_TRANSITION_TYPE_CROSSFADE)
	})
}
func paintGrid(id int, img *image.RGBA, dirty []image.Rectangle) {
	bits, rects := surface.Pack(img, dirty)
	w, h := img.Rect.Dx(), img.Rect.Dy()
	do(func() {
		if !grid.Active(id) {
			return
		}
		lay(bits, rects, w, h)
		if grid.tick != nil {
			C.say_grid_beat(grid.area, C.int(id))
		}
		grid.Emit(surface.Event{Kind: "painted"})
	})
}

// lay puts a picture packed (surface.Pack) in the area's: its parts over
// the one there, or all of it.
func lay(bits []byte, rects []int, w, h int) {
	if buf, dst := gridBuffer(w, h); buf != nil {
		surface.Apply(dst, w, bits, rects)
		C.cairo_surface_mark_dirty(buf)
		C.gtk_widget_queue_draw(grid.area)
	}
}

// gridBuffer is the area's picture of w×h (BGRA) and its bytes.
func gridBuffer(w, h int) (*C.cairo_surface_t, []byte) {
	buf := C.say_grid_buffer(grid.area, C.int(w), C.int(h))
	if buf == nil {
		return nil, nil
	}
	return buf, unsafe.Slice((*byte)(unsafe.Pointer(C.cairo_image_surface_get_data(buf))), 4*w*h)
}

// tickGrid gives the area's beat the glints' pictures (next): a picture
// painted starts it, next's 0 stops it.
func tickGrid(id int, next func(time.Time) (*image.RGBA, []image.Rectangle, bool, time.Duration)) {
	do(func() {
		if grid.Active(id) {
			grid.tick = next
		}
	})
}

//export sayGridTick
func sayGridTick(id C.int) C.int {
	if !grid.Active(int(id)) || grid.tick == nil {
		return 0
	}
	img, dirty, show, after := grid.tick(time.Now())
	if show && img != nil {
		bits, rects := surface.Pack(img, dirty)
		lay(bits, rects, img.Rect.Dx(), img.Rect.Dy())
	}
	if after <= 0 {
		return 0
	}
	return C.int(max(1, after.Milliseconds()))
}

//export sayGridInput
func sayGridInput(id, kind, x, y C.int) {
	if !grid.Active(int(id)) {
		return
	}
	switch kind {
	case 1:
		grid.Emit(surface.Event{Kind: "key", X: int(x)})
	case 2, 3:
		name := "click"
		if kind == 3 {
			name = "hover"
		}
		grid.Mouse(name, int(x)*grid.DPI/96, int(y)*grid.DPI/96)
	case 4:
		grid.Emit(surface.Event{Kind: "quit"})
	case 5:
		grid.Emit(surface.Event{Kind: "detail", X: int(x)})
	}
}

//export sayGridPaste
func sayGridPaste(id C.int, text *C.char) {
	if grid.Active(int(id)) {
		grid.Emit(surface.Event{Kind: "paste", Text: C.GoString(text)})
	}
}
func Navigation() model.Navigation {
	got := make(chan model.Navigation, 1)
	do(func() {
		state := nav.way.Navigation()
		for _, r := range page.rows {
			if r.kind != model.RowField || !focused(r.w) {
				continue
			}
			value := textIn(r.w)
			it := r.line.Item
			state = model.Navigation{Path: slices.Clone(r.line.Keys), Selected: it.Key, Editing: true, Text: value, Dirty: value != it.Field.Value, Cursor: int(C.gtk_editable_get_position(editable(r.w)))}
			break
		}
		got <- state
	})
	return <-got
}
func restoreEdit(state model.Navigation) {
	redraw()
	for _, r := range page.rows {
		if r.kind == model.RowField && r.line.Item.Key == state.Selected && slices.Equal(r.line.Keys, state.Path) {
			C.gtk_widget_grab_focus(r.w)
			setText(r.w, state.Text)
			C.gtk_editable_set_position(editable(r.w), C.int(state.Cursor))
			return
		}
	}
}
