//go:build darwin && !ios && sayintegration

package surface

/*
#cgo LDFLAGS: -framework OpenGL
#define GL_SILENCE_DEPRECATION
#include <OpenGL/gl3.h>
*/
import "C"
import "unsafe"

// Readback is restricted to the integration harness.
func (c *CGL) Readback() []byte {
	defer c.current()()
	p := make([]byte, 4*c.size.X*c.size.Y)
	C.glReadPixels(0, 0, C.int(c.size.X), C.int(c.size.Y), C.GL_RGBA, C.GL_UNSIGNED_BYTE, unsafe.Pointer(&p[0]))
	return p
}
