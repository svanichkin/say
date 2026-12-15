//go:build ios

package gui

import (
	"image"
	"log"
	"sync"
	"unsafe"

	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/internal/surface"
	"github.com/svanichkin/say/term"
)

// Available reports whether Say opens a window of its own here: no, the
// phone's app shows it (Mobile).
func Available() bool { return false }

// Phone is Say's window in a phone's app: the classic look in the app's
// view (its layer, View), drawn as the computer's system window draws it
// (MountSurface: the screen laid out by SoftSurface and put together by
// the GL compositor, here OpenGL ES's into IOSurfaces). The fingers on it
// are the window's keys and clicks (touch).
type Phone struct {
	// fingers: t, on the app's main thread (the fingers, the keyboard); mu:
	// the rest, the drawing's too. Both held: fingers first.
	fingers sync.Mutex
	t       touch // the fingers on the screen, where the cells are, the scroll and the keyboard

	mu      sync.Mutex
	in      Input
	layer   surface.View
	gpu     *surface.EAGL // nil: the software's pictures
	view    *SurfaceView  // shown (nil: closed)
	input   func(surface.Event)
	id      int
	w, h    int     // the view, pixels
	scale   float64 // its pixels to a point
	safe    int     // what the system covers at its top, pixels
	covered int     // the rows that is, told (Input.Covered)
	k       int     // the cell, in glyphs (surfaceCell)
	cw, ch  int     // and in pixels
	ox, oy  int     // where the grid starts in the view
	over    int     // the screen taller than the view, pixels
	shift   int     // the picture drawn so much higher (touch.settle)
	cols    int
	rows    int            // the screen's, rows more than shown: a call's chat under the views
	shown   int            // the rows in view
	size    image.Point    // the picture's, pixels
	last    unsafe.Pointer // the IOSurface shown last (nil: none, or the software's picture)
}

// Mobile makes the window for a phone's app; keyboard: the app brings its
// keyboard up (the chat's line tapped, a menu's field) or puts it away (a
// tap elsewhere, the screen dragged). Once.
func Mobile(in Input, keyboard func(up bool)) *Phone {
	p := &Phone{in: in, cols: Cols, rows: Rows, shown: Rows}
	p.t = touch{in: in, keyboard: keyboard}
	term.SetWindow(func() (int, int) { // its size, the screens drawn come to the view (Open)
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.cols, p.rows
	})
	return p
}

// View is the app's view's layer (a CALayer's address) that the window is
// shown on, the one before let go.
func (p *Phone) View(layer uintptr) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.layer.Release()
	p.layer = surface.NewView(layer)
	if p.last != nil { // the picture there is, on it too
		p.layer.Show(p.last, p.frameLocked(), nil)
	}
}

// Layout is the view's size, w x h pixels, scale pixels to a point.
func (p *Phone) Layout(w, h int, scale float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.w, p.h, p.scale = w, h, scale
	p.layoutLocked()
}

// layoutLocked fits the cells into the view: as the Mac's window, rows of
// rowPoints (surfaceCell), one row more than fits, half of it past the top
// and half past the bottom (the margins there are blank rows); the rows the
// system's clock and camera cover told; the drawing told the size.
func (p *Phone) layoutLocked() {
	if p.w <= 0 || p.h <= 0 || p.scale <= 0 {
		return
	}
	p.k = surfaceCell(p.scale, p.w)
	p.cw, p.ch = glyphW*p.k, glyphH*p.k
	cols, shown := max(minCols, p.w/p.cw), max(minRows, p.h/p.ch+1)
	p.ox, p.oy = max(0, (p.w-cols*p.cw)/2), (p.h-shown*p.ch)/2
	n := 0
	if p.safe > 0 { // a frame's line and plates too, 1.5 cells out
		n = (p.safe - p.oy + 3*p.cw/2 + p.ch - 1) / p.ch
	}
	if n != p.covered && p.in.Covered != nil {
		p.covered = n
		go p.in.Covered(n) // it asks for a redraw: not under the lock
	}
	p.emitLocked(surface.Event{Kind: "resize", GPU: p.gpu != nil, X: cols * glyphW, Y: shown * glyphH, Scale: p.k})
}

// sized is the screen's size, as drawn: cols x rows, shown of them in view.
func (p *Phone) sized(cols, rows, shown int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cols, p.rows, p.shown = cols, rows, shown
	p.over = max(0, (rows-shown)*p.ch)
	if p.in.Resized != nil {
		go p.in.Resized()
	}
}

func (p *Phone) emitLocked(e surface.Event) {
	if p.input != nil {
		p.input(e)
	}
}

// Touch is a finger on the view: "down", "move" or "up" at pixel x, y.
func (p *Phone) Touch(kind string, x, y int) {
	p.fingers.Lock()
	defer p.fingers.Unlock()
	p.fitFingers()
	switch kind {
	case "down":
		p.t.down(x, y)
	case "move":
		p.t.move(x, y)
	case "up":
		p.t.up()
	}
	p.shiftTo()
}

// Hold is the finger kept down, as the clock goes (a swipe held repeats):
// the app asks while one is down.
func (p *Phone) Hold() {
	p.fingers.Lock()
	defer p.fingers.Unlock()
	if p.t.finger.on && p.t.finger.menu {
		p.t.swipe(p.t.finger.x, p.t.finger.y)
	}
}

// fitFingers gives the fingers the screen as it is now (fingers held).
func (p *Phone) fitFingers() {
	p.mu.Lock()
	defer p.mu.Unlock()
	t := &p.t
	t.cw, t.ch, t.ox, t.oy, t.over = p.cw, p.ch, p.ox, p.oy, p.over
	cols, rows := p.cols, p.rows
	t.size = func() (int, int) { return cols, rows }
	t.scroll = min(t.scroll, t.over)
	t.settle()
}

// shiftTo moves the picture where the fingers and the keyboard have it
// (fingers held).
func (p *Phone) shiftTo() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.shift != p.t.shift {
		p.shift = p.t.shift
		p.placeLocked()
	}
}

// frameLocked is where the picture lies in the view, in points: the
// screen's corner, up by the shift (scrolled, the keyboard up).
func (p *Phone) frameLocked() [4]float64 {
	s := p.scale
	return [4]float64{float64(p.ox) / s, float64(p.oy-p.shift) / s, float64(p.size.X) / s, float64(p.size.Y) / s}
}

// placeLocked moves the picture there is where the shift has it.
func (p *Phone) placeLocked() {
	if p.size != (image.Point{}) {
		p.layer.Show(nil, p.frameLocked(), nil)
	}
}

// Lift is the keyboard's height over the view, in pixels (0: down): the
// screen goes up, its end just over the keyboard.
func (p *Phone) Lift(px int) {
	p.fingers.Lock()
	defer p.fingers.Unlock()
	p.t.lift.Store(int32(max(0, px)))
	p.fitFingers()
	p.shiftTo()
}

// Safe is what the system covers at the top of the view, pixels: its clock,
// the camera.
func (p *Phone) Safe(px int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.safe = max(0, px)
	p.layoutLocked()
}

// Open shows the window: the screens drawn come to the view.
func (p *Phone) Open() {
	p.mu.Lock()
	if p.view != nil {
		p.mu.Unlock()
		return
	}
	v := NewSurfaceView()
	p.view = v
	p.mu.Unlock()
	run, err := MountSurface(surface.Driver{Mount: p.mount, Release: p.release, Draw: p.draw, Paint: p.paint, Show: func(int) {}, Hide: func(int) {}},
		v, func(surface.Event) bool { return true }, p.sized)
	if err != nil {
		log.Printf("[window] %v", err)
		p.mu.Lock()
		p.view = nil
		p.mu.Unlock()
		return
	}
	if p.in.Screens != nil {
		p.in.Screens(v.Push)
	}
	go run()
}

// Close: the window is shown no more: nothing is drawn, what it kept is
// freed, until Open.
func (p *Phone) Close() {
	p.mu.Lock()
	v := p.view
	p.view = nil
	p.mu.Unlock()
	if v == nil {
		return
	}
	if p.in.Screens != nil {
		p.in.Screens(func(*cells.Grid) {})
	}
	close(v.Stop)
	<-v.Done
	p.mu.Lock()
	defer p.mu.Unlock()
	p.gpu.Close()
	p.gpu = nil
	p.size, p.last = image.Point{}, nil
}

// The view's driver (surface.Driver) for MountSurface.

func (p *Phone) mount(input func(surface.Event)) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.id++
	p.input = input
	if p.gpu == nil {
		gpu, err := surface.NewEAGL()
		if err != nil {
			log.Printf("[window] %v, using software", err)
		}
		p.gpu = gpu
	}
	p.layoutLocked()
	return p.id
}

func (p *Phone) release(id int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.id == id {
		p.input = nil
	}
}

// painted tells the drawing the picture is on the view.
func (p *Phone) painted(id int) func() {
	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.id == id {
			p.emitLocked(surface.Event{Kind: "painted"})
		}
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
	p.layer.Show(surf, p.frameLocked(), p.painted(id))
}

func (p *Phone) paint(id int, img *image.RGBA, _ []image.Rectangle) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.size, p.last = img.Rect.Size(), nil
	p.layer.Paint(img, p.frameLocked(), p.painted(id))
}
