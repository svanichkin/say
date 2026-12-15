//go:build android

package surface

/*
#cgo LDFLAGS: -lGLESv3 -ldl
#include <dlfcn.h>
#include <stdlib.h>
#include <GLES3/gl3.h>

static void *glesLibrary(void) { return dlopen("libGLESv3.so", RTLD_NOW | RTLD_LOCAL); }
*/
import "C"

import (
	"image"
	"log"
	"sync"
	"unsafe"
)

// GLES is the GL compositor in an Android view's OpenGL ES 3 (a
// GLSurfaceView's), as EAGL is on iOS: the scene drawn on the view's GL
// thread (Frame) into a picture of its own, which is laid on the view where
// it goes, as iOS's layer lays its IOSurface; moved, it is laid again, not
// drawn.
type GLES struct {
	mu     sync.Mutex
	render func()          // asks the view for a frame
	scene  *Scene          // to be drawn (nil: drawn)
	at     image.Rectangle // where the picture lies, pixels from the view's top left
	done   []func()        // told once drawn

	// The GL thread's.
	gl      *GL
	frame   C.GLuint
	picture C.GLuint
	size    image.Point
}

func NewGLES() *GLES { return &GLES{render: func() {}} }

// Ask: render asks the view for a frame.
func (c *GLES) Ask(render func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.render = render
}

// Show draws s (nil: the picture there is) at at, pixels, then done (nil:
// nothing). s is the compositor's until done.
func (c *GLES) Show(s *Scene, at image.Rectangle, done func()) {
	c.mu.Lock()
	if s != nil {
		c.scene = s
	}
	c.at = at
	if done != nil {
		c.done = append(c.done, done)
	}
	render := c.render
	c.mu.Unlock()
	render()
}

// Lost: the view's GL context is a new one (the old one gone with what was
// in it); on the GL thread.
func (c *GLES) Lost() {
	c.gl, c.frame, c.picture, c.size = nil, 0, 0, image.Point{}
}

// Frame draws the view's frame, w x h pixels, on its GL thread: the scene
// shown last into the picture, the picture where it lies, black around it.
func (c *GLES) Frame(w, h int) {
	c.mu.Lock()
	s, at, done := c.scene, c.at, c.done
	c.scene, c.done = nil, nil
	c.mu.Unlock()
	defer func() {
		for _, f := range done {
			f()
		}
	}()
	if c.gl == nil && !c.start() {
		return
	}
	if s != nil {
		c.draw(s)
	}
	C.glBindFramebuffer(C.GL_FRAMEBUFFER, 0)
	C.glViewport(0, 0, C.GLsizei(w), C.GLsizei(h))
	C.glDisable(C.GL_SCISSOR_TEST)
	C.glClearColor(0, 0, 0, 1)
	C.glClear(C.GL_COLOR_BUFFER_BIT)
	if c.size == (image.Point{}) {
		return
	}
	// Both bottom-up: the picture's top at the view's at.Min.Y from its top.
	sw, sh := C.GLint(c.size.X), C.GLint(c.size.Y)
	x, y := C.GLint(at.Min.X), C.GLint(h-at.Min.Y)-sh
	C.glBindFramebuffer(C.GL_READ_FRAMEBUFFER, c.frame)
	C.glBlitFramebuffer(0, 0, sw, sh, x, y, x+sw, y+sh, C.GL_COLOR_BUFFER_BIT, C.GL_NEAREST)
	C.glBindFramebuffer(C.GL_READ_FRAMEBUFFER, 0)
}

// start makes the compositor in the view's context.
func (c *GLES) start() bool {
	lib := C.glesLibrary()
	if lib == nil {
		log.Printf("[surface] no libGLESv3")
		return false
	}
	gl, err := NewGL(func(name string) uintptr {
		n := C.CString(name)
		defer C.free(unsafe.Pointer(n))
		return uintptr(C.dlsym(lib, n))
	}, true)
	if err != nil {
		log.Printf("[surface] %v", err)
		return false
	}
	c.gl = gl
	C.glGenFramebuffers(1, &c.frame)
	return true
}

// draw draws s into the picture, made anew when its size changed.
func (c *GLES) draw(s *Scene) {
	size := image.Pt(s.Width, s.Height)
	if c.size != size {
		if c.picture != 0 {
			C.glDeleteTextures(1, &c.picture)
		}
		C.glGenTextures(1, &c.picture)
		C.glBindTexture(C.GL_TEXTURE_2D, c.picture)
		C.glTexStorage2D(C.GL_TEXTURE_2D, 1, C.GL_RGBA8, C.GLsizei(size.X), C.GLsizei(size.Y))
		C.glBindFramebuffer(C.GL_FRAMEBUFFER, c.frame)
		C.glFramebufferTexture2D(C.GL_FRAMEBUFFER, C.GL_COLOR_ATTACHMENT0, C.GL_TEXTURE_2D, c.picture, 0)
		c.size = size
	}
	C.glBindFramebuffer(C.GL_FRAMEBUFFER, c.frame)
	if C.glCheckFramebufferStatus(C.GL_FRAMEBUFFER) != C.GL_FRAMEBUFFER_COMPLETE {
		log.Printf("[surface] incomplete framebuffer")
		return
	}
	if err := c.gl.Draw(s, image.Rectangle{Max: size}, false); err != nil {
		log.Printf("[surface] %v", err)
	}
}
