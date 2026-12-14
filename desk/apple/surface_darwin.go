//go:build darwin && !ios

package apple

// #include "apple_darwin.h"
import "C"

import (
	"image"
	"log"
	"os"
	"sync"
	"time"

	native "github.com/svanichkin/say/internal/surface"
)

// SurfaceEvent carries window coordinates in points. The receiver lives
// only as long as its matching AppKit content view.
type SurfaceEvent = native.Event

var Surface = native.Driver{Draw: drawSurface, Mount: MountSurface, Hide: func(int) { Window(false) }, Show: ShowSurface, Release: ReleaseSurface, Paint: PaintSurface, Tick: TickSurface}

var surface surfaceHost

type surfaceHost struct {
	sync.Mutex
	id    int
	input func(SurfaceEvent)
	gpu   *native.CGL
	tick  func(time.Time) (*image.RGBA, []image.Rectangle, bool, time.Duration)
}

func surfaceInput(a arguments) answer {
	surface.deliver(a.int(0), SurfaceEvent{Kind: a.text(1), X: a.int(2), Y: a.int(3), Scale: a.int(4), Text: a.text(5)})
	return answer{}
}

func (s *surfaceHost) deliver(id int, e SurfaceEvent) {
	s.Lock()
	if e.Kind == "resize" {
		e.GPU = s.gpu != nil
	}
	current, input := s.id, s.input
	s.Unlock()
	if id == current && input != nil {
		input(e)
	}
}

func (s *surfaceHost) attach(input func(SurfaceEvent)) int {
	s.Lock()
	defer s.Unlock()
	s.id++
	s.input, s.tick = input, nil
	return s.id
}

func (s *surfaceHost) detach(id int) {
	s.Lock()
	defer s.Unlock()
	if s.id == id {
		s.input, s.tick = nil, nil
	}
}

func MountSurface(input func(SurfaceEvent)) int {
	id := surface.attach(input)
	if os.Getenv("SAY_SOFTWARE") != "1" && C.appleGPU(C.int(id), nil) != 0 {
		gpu, err := native.NewCGL()
		if err != nil {
			log.Printf("[Classic] %v, using software", err)
		}
		surface.Lock()
		surface.gpu = gpu
		surface.Unlock()
	}
	tell("surface.mount", nil, id)
	return id
}

func ReleaseSurface(id int) {
	surface.Lock()
	if surface.id == id {
		surface.gpu.Close()
		surface.gpu = nil
	}
	surface.Unlock()
	surface.detach(id)
	tell("surface.release", nil, id)
}

func ShowSurface(id int) { tell("surface.show", nil, id) }

// TickSurface gives the view's display beat the glints' pictures (next).
func TickSurface(id int, next func(time.Time) (*image.RGBA, []image.Rectangle, bool, time.Duration)) {
	surface.Lock()
	defer surface.Unlock()
	if surface.id == id {
		surface.tick = next
	}
}

// surfaceTick answers the view's beat on its main thread: [width,
// height, the parts' rects, milliseconds to the next ask] and their bytes,
// as PaintSurface sends them; nothing new: no bytes.
func surfaceTick(a arguments) answer {
	surface.Lock()
	next := surface.tick
	if surface.id != a.int(0) {
		next = nil
	}
	surface.Unlock()
	if next == nil {
		return value([]int{0, 0, 0, 0})
	}
	img, dirty, show, after := next(time.Now())
	ms := int(after.Milliseconds())
	if after > 0 && ms == 0 {
		ms = 1
	}
	if !show || img == nil {
		return value([]int{0, 0, 0, ms})
	}
	out, rects := native.Pack(img, dirty)
	return answer{value: append([]int{img.Rect.Dx(), img.Rect.Dy(), len(rects) / 4, ms}, rects...), bytes: out}
}

// PaintSurface sends the window's picture (opaque BGRA, as its IOSurface
// holds it): only the parts dirty, row by row each, or all of it.
func PaintSurface(id int, img *image.RGBA, dirty []image.Rectangle) {
	out, rects := native.Pack(img, dirty)
	tell("surface.paint", out, id, img.Rect.Dx(), img.Rect.Dy(), rects)
}

func drawSurface(id int, scene *native.Scene) {
	surface.Lock()
	gpu := surface.gpu
	surface.Unlock()
	if gpu != nil {
		p, err := gpu.Draw(scene)
		if err == nil {
			C.appleGPU(C.int(id), p)
			return
		}
		log.Printf("[Classic] %v, using software", err)
		surface.Lock()
		surface.gpu = nil
		surface.Unlock()
		gpu.Close()
	}
	tell("surface.fallback", nil, id)
}
