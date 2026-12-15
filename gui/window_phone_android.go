//go:build android

package gui

import (
	"image"

	"github.com/svanichkin/say/internal/surface"
)

// phoneGPU is where the picture goes on Android: the app's GLSurfaceView,
// the compositor drawing on its GL thread (Frame).
type phoneGPU struct{ gles *surface.GLES }

// Canvas is the app's view the window is drawn on: render asks it for a
// frame (GLSurfaceView.requestRender), which it draws by Frame.
func (p *Phone) Canvas(render func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.gles == nil {
		p.gles = surface.NewGLES()
	}
	p.gles.Ask(render)
}

// Frame draws the view's frame, w x h pixels, on its GL thread.
func (p *Phone) Frame(w, h int) {
	p.mu.Lock()
	g := p.gles
	p.mu.Unlock()
	if g != nil {
		g.Frame(w, h)
	}
}

// Lost is the view's GL context made anew (the app back from the
// background): what was drawn is gone, all of it is drawn again.
func (p *Phone) Lost() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.gles != nil {
		p.gles.Lost()
	}
	p.emitLocked(surface.Event{Kind: "hidden"}) // shown: the whole screen drawn
}

// The compositor draws always: Frame tells it when it cannot.
func (p *Phone) gpuLocked() bool { return true }
func (p *Phone) startLocked()    {}
func (p *Phone) stopLocked()     {}

// placeLocked moves the picture there is where the shift has it.
func (p *Phone) placeLocked() {
	if p.gles != nil {
		p.gles.Show(nil, p.atLocked(), nil)
	}
}

func (p *Phone) draw(id int, scene *surface.Scene) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.gles == nil { // no view yet
		go p.painted(id)()
		return
	}
	p.size = image.Pt(scene.Width, scene.Height)
	p.gles.Show(scene, p.atLocked(), p.painted(id))
}

// paint: never asked (gpuLocked).
func (p *Phone) paint(id int, _ *image.RGBA, _ []image.Rectangle) { go p.painted(id)() }
