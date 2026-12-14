//go:build ((linux && !android) || freebsd || netbsd) && cgo

package gtk

/*
#include "say_gtk.h"
*/
import "C"

import (
	"log"
	"os"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/svanichkin/say/internal/surface"
)

var glLibrary = sync.OnceValue(func() uintptr {
	lib, _ := purego.Dlopen("libGL.so.1", purego.RTLD_NOW|purego.RTLD_LOCAL)
	return lib
})

func openGridGL(id int) {
	if os.Getenv("SAY_SOFTWARE") == "1" || glLibrary() == 0 {
		return
	}
	grid.canvas = C.say_gl_overlay(grid.stack, C.int(id))
	C.gtk_gl_area_make_current(grid.canvas)
	if C.gtk_gl_area_get_error(grid.canvas) == nil {
		var err error
		grid.gl, err = surface.NewGL(func(name string) uintptr { p, _ := purego.Dlsym(glLibrary(), name); return p }, C.gdk_gl_context_get_use_es(C.gtk_gl_area_get_context(grid.canvas)) != 0)
		if err != nil {
			log.Printf("[Classic] %v, using Cairo", err)
		}
	}
	grid.GPU = grid.gl != nil
	if !grid.GPU {
		show(C.say_gl_widget(grid.canvas), false)
	}
}

func closeGridGL() {
	if grid.gl != nil {
		C.gtk_gl_area_make_current(grid.canvas)
		if C.gtk_gl_area_get_error(grid.canvas) == nil {
			grid.gl.Close()
		}
	}
	grid.gl, grid.canvas, grid.scene = nil, nil, nil
	grid.rendered = false
}

func drawGrid(id int, s *surface.Scene) {
	do(func() {
		if !grid.Active(id) {
			return
		}
		if grid.GPU {
			grid.scene = s
			C.gtk_gl_area_queue_render(grid.canvas)
		}
		// GTK can coalesce renders while hidden. Only keep the latest
		// immutable scene, never block input on a frame clock.
		grid.Emit(surface.Event{Kind: "painted"})
	})
}

//export sayGridRender
func sayGridRender(token C.int) {
	if !grid.Active(int(token)) || !grid.GPU || grid.scene == nil {
		return
	}
	grid.rendered = true
	if err := grid.gl.Draw(grid.scene, grid.Viewport(), false); err != nil {
		log.Printf("[Classic] %v, using Cairo", err)
		grid.Fallback()
		id := grid.ID
		do(func() {
			if grid.Active(id) {
				show(C.say_gl_widget(grid.canvas), false)
			}
		})
	}
}
