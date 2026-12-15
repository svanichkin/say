//go:build android

package window

// Canvas is the app's view Say's window is drawn on (a GLSurfaceView,
// OpenGL ES 3, drawn when asked): Render asks it for a frame, which it
// draws by Frame on its GL thread.
type Canvas interface {
	Render()
}

// View is the view the window is drawn on, the one before let go.
func View(c Canvas) {
	mu.Lock()
	w := madeLocked()
	mu.Unlock()
	w.Canvas(c.Render)
}

// Frame draws the view's frame, w x h pixels (GLSurfaceView.Renderer's
// onDrawFrame).
func Frame(w, h int) {
	mu.Lock()
	p := window
	mu.Unlock()
	if p != nil {
		p.Frame(w, h)
	}
}

// Lost: the view's GL context is a new one (onSurfaceCreated): all of the
// window is drawn again.
func Lost() {
	mu.Lock()
	p := window
	mu.Unlock()
	if p != nil {
		p.Lost()
	}
}
