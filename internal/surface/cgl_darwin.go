//go:build darwin && !ios

package surface

/*
#cgo LDFLAGS: -framework OpenGL -framework IOSurface -framework CoreFoundation
#define GL_SILENCE_DEPRECATION
#include <OpenGL/OpenGL.h>
#include <OpenGL/gl3.h>
#include <OpenGL/CGLIOSurface.h>
#include <IOSurface/IOSurface.h>
static void *surfacePointer(IOSurfaceRef s) {return (void *)s;}
static CGLContextObj createContext(void) {
	CGLPixelFormatAttribute attrs[] = {kCGLPFAOpenGLProfile, (CGLPixelFormatAttribute)kCGLOGLPVersion_3_2_Core, kCGLPFAAccelerated, 0};
	CGLPixelFormatObj format;
	GLint n;
	if (CGLChoosePixelFormat(attrs,&format,&n) || !format) return NULL;
	CGLContextObj ctx=NULL;
	CGLCreateContext(format,NULL,&ctx);
	CGLReleasePixelFormat(format);
	return ctx;
}
static IOSurfaceRef target(CGLContextObj ctx, int w, int h) {
	int values[]={w,h,4,0x42475241};
	const void *keys[]={kIOSurfaceWidth,kIOSurfaceHeight,kIOSurfaceBytesPerElement,kIOSurfacePixelFormat};
	CFNumberRef nums[4];
	for (int i=0;i<4;i++) nums[i]=CFNumberCreate(NULL,kCFNumberIntType,&values[i]);
	CFDictionaryRef props=CFDictionaryCreate(NULL, keys,(const void**)nums,4,&kCFTypeDictionaryKeyCallBacks,&kCFTypeDictionaryValueCallBacks);
	IOSurfaceRef s=IOSurfaceCreate(props);
	CFRelease(props);
	for (int i=0;i<4;i++) CFRelease(nums[i]);
	if(!s) return NULL;
	if(CGLTexImageIOSurface2D(ctx,GL_TEXTURE_RECTANGLE,GL_RGBA,w,h,GL_BGRA,GL_UNSIGNED_INT_8_8_8_8_REV,s,0)){
		CFRelease(s);
		return NULL;
	}
	return s;
}
*/
import "C"

import (
	"fmt"
	"github.com/ebitengine/purego"
	"image"
	"runtime"
	"time"
	"unsafe"
)

// CGL renders on the frame worker directly into the compositor's IOSurfaces.
// A buffer is drawn into only when the window server holds it no more
// (IOSurfaceIsInUse): never the one handed last, which is shown or about to be.
type CGL struct {
	ctx     C.CGLContextObj
	gl      *GL
	buffers [maxBuffers]struct {
		texture C.GLuint
		surface C.IOSurfaceRef
		drawn   uint64 // when it was handed (c.count), for the oldest
	}
	frame C.GLuint
	size  image.Point
	last  int // the buffer handed last (-1: none)
	count uint64
}

// maxBuffers: two in turn, a third while the compositor holds both.
const maxBuffers = 3

func NewCGL() (*CGL, error) {
	c := &CGL{ctx: C.createContext(), last: -1}
	if c.ctx == nil {
		return nil, fmt.Errorf("accelerated CGL context unavailable")
	}
	defer c.current()()
	var err error
	c.gl, err = NewGL(func(name string) uintptr { p, _ := purego.Dlsym(purego.RTLD_DEFAULT, name); return p }, false)
	if err != nil {
		C.CGLReleaseContext(c.ctx)
		return nil, err
	}
	var frame C.GLuint
	C.glGenFramebuffers(1, &frame)
	c.frame = frame
	return c, nil
}

func (c *CGL) current() func() {
	runtime.LockOSThread()
	old := C.CGLGetCurrentContext()
	C.CGLSetCurrentContext(c.ctx)
	return func() { C.CGLSetCurrentContext(old); runtime.UnlockOSThread() }
}

func (c *CGL) freeBuffers() {
	for i, b := range c.buffers {
		if b.texture != 0 {
			t := b.texture
			C.glDeleteTextures(1, &t)
		}
		if b.surface != 0 {
			C.CFRelease(C.CFTypeRef(b.surface))
		}
		c.buffers[i].texture = 0
		c.buffers[i].surface = 0
		c.buffers[i].drawn = 0
	}
	c.last = -1
}

// free is a buffer to draw into: one the compositor holds no more (a new
// one rather than waiting, up to maxBuffers), else, after a frame's wait,
// the oldest.
func (c *CGL) free() int {
	for wait := 0; ; wait++ {
		for i, b := range c.buffers {
			if i != c.last && b.surface != 0 && C.IOSurfaceIsInUse(b.surface) == 0 {
				return i
			}
		}
		for i, b := range c.buffers {
			if b.surface == 0 && (i < 2 || wait > 0) {
				return i
			}
		}
		if wait == 16 {
			oldest := -1
			for i, b := range c.buffers {
				if i != c.last && (oldest < 0 || b.drawn < c.buffers[oldest].drawn) {
					oldest = i
				}
			}
			return oldest
		}
		time.Sleep(time.Millisecond)
	}
}

func (c *CGL) Close() {
	if c == nil {
		return
	}
	done := c.current()
	c.gl.Close()
	f := c.frame
	C.glDeleteFramebuffers(1, &f)
	c.freeBuffers()
	done()
	C.CGLReleaseContext(c.ctx)
}

func (c *CGL) Draw(s *Scene) (unsafe.Pointer, error) {
	defer c.current()()
	size := image.Pt(s.Width, s.Height)
	if c.size != size {
		c.freeBuffers()
		c.size = size
	}
	n := c.free()
	b := &c.buffers[n]
	if b.surface == 0 {
		var tex C.GLuint
		C.glGenTextures(1, &tex)
		b.texture = tex
		C.glBindTexture(C.GL_TEXTURE_RECTANGLE, tex)
		b.surface = C.target(c.ctx, C.int(s.Width), C.int(s.Height))
		if b.surface == 0 {
			return nil, fmt.Errorf("cannot attach IOSurface")
		}
	}
	C.glBindFramebuffer(C.GL_FRAMEBUFFER, c.frame)
	C.glFramebufferTexture2D(C.GL_FRAMEBUFFER, C.GL_COLOR_ATTACHMENT0, C.GL_TEXTURE_RECTANGLE, b.texture, 0)
	if C.glCheckFramebufferStatus(C.GL_FRAMEBUFFER) != C.GL_FRAMEBUFFER_COMPLETE {
		return nil, fmt.Errorf("incomplete IOSurface framebuffer")
	}
	if err := c.gl.Draw(s, image.Rectangle{Max: size}, true); err != nil {
		return nil, err
	}
	C.glFinish()
	c.count++
	b.drawn, c.last = c.count, n
	return C.surfacePointer(b.surface), nil
}
