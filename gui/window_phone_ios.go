//go:build ios

package gui

import (
	"image"
	"log"
	"unsafe"

	"github.com/svanichkin/say/internal/surface"
)

// phoneGPU is where the picture goes on iOS: EAGL draws it into an
// IOSurface, which the app's view's layer shows (View).
type phoneGPU struct {
	layer surface.View
	gpu   *surface.EAGL  // nil: the software's pictures
	last  unsafe.Pointer // the IOSurface shown last (nil: none, or the software's picture)
}

// View is the app's view's layer (a CALayer's address) that the window is
// shown on, the one before let go.
func (p *Phone) View(layer uintptr) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.layer.Release()
	p.layer = surface.NewView(layer)
	if p.last != nil { // the picture there is, on it too
		p.layer.Show(p.last, p.pointsLocked(), nil)
	}
}

func (p *Phone) gpuLocked() bool { return p.gpu != nil }

func (p *Phone) startLocked() {
	if p.gpu == nil {
		gpu, err := surface.NewEAGL()
		if err != nil {
			log.Printf("[window] %v, using software", err)
		}
		p.gpu = gpu
	}
}

func (p *Phone) stopLocked() {
	p.gpu.Close()
	p.gpu, p.last = nil, nil
}

// pointsLocked is where the picture lies in the view (atLocked), in points.
func (p *Phone) pointsLocked() [4]float64 {
	r, s := p.atLocked(), p.scale
	return [4]float64{float64(r.Min.X) / s, float64(r.Min.Y) / s, float64(r.Dx()) / s, float64(r.Dy()) / s}
}

// placeLocked moves the picture there is where the shift has it.
func (p *Phone) placeLocked() {
	if p.size != (image.Point{}) {
		p.layer.Show(nil, p.pointsLocked(), nil)
	}
}

func (p *Phone) draw(id int, scene *surface.Scene) {
	p.mu.Lock()
	gpu := p.gpu
	p.mu.Unlock()
	if gpu == nil {
		p.painted(id)()
		return
	}
	surf, err := gpu.Draw(scene) // not under the lock: the fingers go on meanwhile
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil {
		log.Printf("[window] %v, using software", err)
		if p.gpu == gpu {
			p.gpu.Close()
			p.gpu = nil
		}
		p.layoutLocked() // the drawing is told: no GPU
		p.emitLocked(surface.Event{Kind: "painted"})
		return
	}
	p.size, p.last = image.Pt(scene.Width, scene.Height), surf
	p.layer.Show(surf, p.pointsLocked(), p.painted(id))
}

func (p *Phone) paint(id int, img *image.RGBA, _ []image.Rectangle) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.size, p.last = img.Rect.Size(), nil
	p.layer.Paint(img, p.pointsLocked(), p.painted(id))
}
