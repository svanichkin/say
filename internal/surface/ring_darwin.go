//go:build darwin

package surface

/*
#cgo LDFLAGS: -framework IOSurface -framework CoreFoundation
#include <IOSurface/IOSurfaceRef.h>
*/
import "C"

import "time"

// ring is the IOSurfaces a GL context draws into in turn, each with its
// texture: CGL's on the Mac, EAGL's on iOS. A buffer is drawn into only
// when the system holds it no more (IOSurfaceIsInUse): never the one
// handed last, which is shown or about to be.
type ring struct {
	buffers [maxBuffers]struct {
		texture uint32
		surface C.IOSurfaceRef
		drawn   uint64 // when it was handed (count), for the oldest
	}
	last  int // the buffer handed last (-1: none)
	count uint64
}

// maxBuffers: two in turn, a third while the system holds both.
const maxBuffers = 3

func newRing() ring { return ring{last: -1} }

// free is a buffer to draw into: one the system holds no more (a new one
// rather than waiting, up to maxBuffers), else, after a frame's wait, the
// oldest.
func (r *ring) free() int {
	for wait := 0; ; wait++ {
		for i, b := range r.buffers {
			if i != r.last && b.surface != 0 && C.IOSurfaceIsInUse(b.surface) == 0 {
				return i
			}
		}
		for i, b := range r.buffers {
			if b.surface == 0 && (i < 2 || wait > 0) {
				return i
			}
		}
		if wait == 16 {
			oldest := -1
			for i, b := range r.buffers {
				if i != r.last && (oldest < 0 || b.drawn < r.buffers[oldest].drawn) {
					oldest = i
				}
			}
			return oldest
		}
		time.Sleep(time.Millisecond)
	}
}

// hand marks buffer n handed to be shown.
func (r *ring) hand(n int) {
	r.count++
	r.buffers[n].drawn, r.last = r.count, n
}

// clear lets the buffers go, their textures by deleteTexture (the
// context current).
func (r *ring) clear(deleteTexture func(uint32)) {
	for i, b := range r.buffers {
		if b.texture != 0 {
			deleteTexture(b.texture)
		}
		if b.surface != 0 {
			C.CFRelease(C.CFTypeRef(b.surface))
		}
		r.buffers[i].texture, r.buffers[i].surface, r.buffers[i].drawn = 0, 0, 0
	}
	r.last = -1
}
