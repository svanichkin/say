package win

import (
	"log"
	"os"
	"unsafe"

	native "github.com/svanichkin/say/internal/surface"
	"golang.org/x/sys/windows"
)

var (
	openGL            = windows.NewLazySystemDLL("opengl32.dll")
	wglMakeCurrent    = openGL.NewProc("wglMakeCurrent")
	wglDeleteContext  = openGL.NewProc("wglDeleteContext")
	wglGetProcAddress = openGL.NewProc("wglGetProcAddress")
	swapBuffers       = gdi32.NewProc("SwapBuffers")
)

type gridGL struct {
	ctx   uintptr
	gl    *native.GL
	scene *native.Scene
}

// WGL owns the child window's pixel format for its lifetime. A virtual
// display may provide only Microsoft's OpenGL 1.1. Keep GDI in that case.
func (g *gridGL) open() {
	if os.Getenv("SAY_SOFTWARE") == "1" || openGL.Load() != nil {
		return
	}
	dc := call(pGetDC, grid.child)
	defer call(pReleaseDC, grid.child, dc)
	var pf struct {
		size, version uint16
		flags         uint32
		kind, bits    byte
		rest          [30]byte
	}
	pf.size, pf.version, pf.flags, pf.bits = uint16(unsafe.Sizeof(pf)), 1, 0x25, 32
	index := call(gdi32.NewProc("ChoosePixelFormat"), dc, ptr(&pf))
	if index == 0 || call(gdi32.NewProc("DescribePixelFormat"), dc, index, uintptr(pf.size), ptr(&pf)) == 0 || pf.flags&0x40 != 0 {
		return
	}
	if call(gdi32.NewProc("SetPixelFormat"), dc, index, ptr(&pf)) == 0 {
		return
	}
	g.ctx = call(openGL.NewProc("wglCreateContext"), dc)
	if g.ctx == 0 {
		return
	}
	if call(wglMakeCurrent, dc, g.ctx) != 0 {
		var err error
		g.gl, err = native.NewGL(func(name string) uintptr {
			if p := openGL.NewProc(name); p.Find() == nil {
				return p.Addr()
			}
			n, _ := windows.BytePtrFromString(name)
			p := call(wglGetProcAddress, ptr(n))
			if p <= 3 || p == ^uintptr(0) {
				return 0
			}
			return p
		}, false)
		if err != nil {
			log.Printf("[Classic] %v, using GDI", err)
		}
		call(wglMakeCurrent, 0, 0)
	}
	if g.gl == nil {
		g.close()
	}
}

func (g *gridGL) close() {
	if g.ctx != 0 {
		// WGL destroys the private context's objects with it.
		call(wglDeleteContext, g.ctx)
	}
	*g = gridGL{}
}

func (g *gridGL) draw(dc uintptr) bool {
	if g.gl == nil || g.scene == nil {
		return false
	}
	if call(wglMakeCurrent, dc, g.ctx) != 0 {
		err := g.gl.Draw(g.scene, grid.Viewport(), false)
		ok := err == nil && call(swapBuffers, dc) != 0
		call(wglMakeCurrent, 0, 0)
		if ok {
			return true
		}
	}
	g.close()
	grid.Fallback()
	return false
}

func drawGrid(id int, s *native.Scene) {
	do(func() {
		if !grid.Active(id) {
			return
		}
		if grid.gpu.gl != nil {
			grid.gpu.scene = s
			dc := call(pGetDC, grid.child)
			grid.gpu.draw(dc)
			call(pReleaseDC, grid.child, dc)
		}
		grid.Emit(native.Event{Kind: "painted"})
	})
}
