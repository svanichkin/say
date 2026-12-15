//go:build ios

package surface

/*
#cgo CFLAGS: -x objective-c -DGLES_SILENCE_DEPRECATION
#cgo LDFLAGS: -framework OpenGLES -framework IOSurface -framework QuartzCore -framework CoreGraphics -framework CoreFoundation -framework Foundation
#include <stdlib.h>
#import <OpenGLES/EAGL.h>
#import <OpenGLES/EAGLIOSurface.h>
#import <OpenGLES/ES3/gl.h>
#import <OpenGLES/ES2/glext.h>
#import <IOSurface/IOSurfaceRef.h>
#import <QuartzCore/QuartzCore.h>
#import <dispatch/dispatch.h>
#import <CoreGraphics/CoreGraphics.h>

static void *eaglCreate(void) {
	return [[EAGLContext alloc] initWithAPI:kEAGLRenderingAPIOpenGLES3];
}
static void eaglCurrent(void *c) { [EAGLContext setCurrentContext:(EAGLContext *)c]; }
static void *eaglCurrentContext(void) { return [EAGLContext currentContext]; }
static void eaglRelease(void *c) { [(EAGLContext *)c release]; }
static IOSurfaceRef eaglTarget(void *c, int w, int h) {
	int values[] = {w, h, 4, 'BGRA'};
	const void *keys[] = {kIOSurfaceWidth, kIOSurfaceHeight, kIOSurfaceBytesPerElement, kIOSurfacePixelFormat};
	CFNumberRef nums[4];
	for (int i = 0; i < 4; i++) nums[i] = CFNumberCreate(NULL, kCFNumberIntType, &values[i]);
	CFDictionaryRef props = CFDictionaryCreate(NULL, keys, (const void **)nums, 4, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	IOSurfaceRef s = IOSurfaceCreate(props);
	CFRelease(props);
	for (int i = 0; i < 4; i++) CFRelease(nums[i]);
	if (!s) return NULL;
	// Display P3, as the Mac's (Classic.swift): Say's colours as they are there.
	CGColorSpaceRef cs = CGColorSpaceCreateWithName(kCGColorSpaceDisplayP3);
	CFPropertyListRef p3 = CGColorSpaceCopyPropertyList(cs);
	IOSurfaceSetValue(s, CFSTR("IOSurfaceColorSpace"), p3);
	CFRelease(p3);
	CGColorSpaceRelease(cs);
	if (![(EAGLContext *)c texImageIOSurface:s target:GL_TEXTURE_2D internalFormat:GL_RGBA width:w height:h format:GL_BGRA_EXT type:GL_UNSIGNED_BYTE plane:0]) {
		CFRelease(s);
		return NULL;
	}
	return s;
}
static void *eaglSurfacePointer(IOSurfaceRef s) { return (void *)s; }
*/
import "C"

import (
	"fmt"
	"image"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
)

// EAGL is CGL on iOS: it renders on the frame worker directly into the
// IOSurfaces the view's layer shows, with the same GL compositor in OpenGL
// ES 3. A buffer is drawn into only when the system holds it no more
// (IOSurfaceIsInUse): never the one handed last.
type EAGL struct {
	ctx unsafe.Pointer
	gl  *GL
	ring
	frame C.GLuint
	size  image.Point
}

func NewEAGL() (*EAGL, error) {
	c := &EAGL{ctx: C.eaglCreate(), ring: newRing()}
	if c.ctx == nil {
		return nil, fmt.Errorf("OpenGL ES 3 context unavailable")
	}
	defer c.current()()
	var err error
	c.gl, err = NewGL(func(name string) uintptr { p, _ := purego.Dlsym(purego.RTLD_DEFAULT, name); return p }, true)
	if err != nil {
		C.eaglRelease(c.ctx)
		return nil, err
	}
	var frame C.GLuint
	C.glGenFramebuffers(1, &frame)
	c.frame = frame
	return c, nil
}

func (c *EAGL) current() func() {
	runtime.LockOSThread()
	old := C.eaglCurrentContext()
	C.eaglCurrent(c.ctx)
	return func() { C.eaglCurrent(old); runtime.UnlockOSThread() }
}

func (c *EAGL) Close() {
	if c == nil {
		return
	}
	done := c.current()
	c.gl.Close()
	f := c.frame
	C.glDeleteFramebuffers(1, &f)
	c.clear(func(t uint32) { tex := C.GLuint(t); C.glDeleteTextures(1, &tex) })
	done()
	C.eaglRelease(c.ctx)
}

// Draw draws s into a free IOSurface and returns it, to be shown.
func (c *EAGL) Draw(s *Scene) (unsafe.Pointer, error) {
	defer c.current()()
	size := image.Pt(s.Width, s.Height)
	if c.size != size {
		c.clear(func(t uint32) { tex := C.GLuint(t); C.glDeleteTextures(1, &tex) })
		c.size = size
	}
	n := c.free()
	b := &c.buffers[n]
	if b.surface == 0 {
		var tex C.GLuint
		C.glGenTextures(1, &tex)
		b.texture = uint32(tex)
		C.glBindTexture(C.GL_TEXTURE_2D, tex)
		b.surface = C.eaglTarget(c.ctx, C.int(s.Width), C.int(s.Height))
		if b.surface == 0 {
			return nil, fmt.Errorf("cannot attach IOSurface")
		}
	}
	C.glBindFramebuffer(C.GL_FRAMEBUFFER, c.frame)
	C.glFramebufferTexture2D(C.GL_FRAMEBUFFER, C.GL_COLOR_ATTACHMENT0, C.GL_TEXTURE_2D, C.GLuint(b.texture), 0)
	if C.glCheckFramebufferStatus(C.GL_FRAMEBUFFER) != C.GL_FRAMEBUFFER_COMPLETE {
		return nil, fmt.Errorf("incomplete IOSurface framebuffer")
	}
	if err := c.gl.Draw(s, image.Rectangle{Max: size}, true); err != nil {
		return nil, err
	}
	C.glFinish()
	c.hand(n)
	return C.eaglSurfacePointer(b.surface), nil
}
