//go:build darwin || windows || (((linux && !android) || freebsd || netbsd) && cgo)

package gui

import (
	"image"
	"log"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/internal/surface"
	"github.com/svanichkin/say/ui"
)

// SurfaceView is the classic look in a native view (a surface.Driver's):
// the computer's system window and the phone's app alike. The grids drawn
// come to Push, only the latest kept while the view is busy; Raise brings
// it to the front; Stop ends it, Done closes when it is gone.
type SurfaceView struct {
	ID    int
	Stop  chan struct{}
	Done  chan struct{}
	Raise chan struct{}
	Grids chan ui.GridFrame
}

func NewSurfaceView() *SurfaceView {
	return &SurfaceView{Stop: make(chan struct{}), Done: make(chan struct{}), Raise: make(chan struct{}, 1), Grids: make(chan ui.GridFrame, 1)}
}

// Push hands the view a grid: the one waiting, if any, is dropped.
func (v *SurfaceView) Push(g *cells.Grid) {
	select {
	case <-v.Stop:
		return
	default:
	}
	select {
	case <-v.Grids:
	default:
	}
	select {
	case <-v.Stop:
	case v.Grids <- ui.RetainGrid(g):
	}
}

// MountSurface mounts v on d's native view and returns the loop that draws
// it, to run on a goroutine of its own. The view delivers its input on its
// main thread; the drawing has its worker, one frame in flight and one grid
// waiting. input takes the view's events but its own (painted, resize; false:
// v is done); sized is told the screen's size, cols x rows of which shown
// rows are in view (rows more: a phone's call, its chat under the views).
func MountSurface(d surface.Driver, v *SurfaceView, input func(surface.Event) bool, sized func(cols, rows, shown int)) (func(), error) {
	in := SayInput()
	render, err := NewSoftSurface(in, Cols, Rows, 16, 32)
	if err != nil {
		return nil, err
	}
	visibility := make(chan bool, 1)
	events := make(chan surface.Event, 64)
	sizes := make(chan surface.Event, 1)
	painted := make(chan struct{}, 1)
	id := d.Mount(func(e surface.Event) {
		switch e.Kind {
		case "painted":
			select {
			case painted <- struct{}{}:
			default:
			}
		case "resize":
			select {
			case <-sizes:
			default:
			}
			sizes <- e
		case "hidden":
			select {
			case <-visibility:
			default:
			}
			visibility <- e.X != 0
			fallthrough
		default:
			select {
			case events <- e:
			case <-v.Stop:
			}
		}
	})
	v.ID = id
	go func() {
		for {
			select {
			case <-v.Stop:
				return
			case e := <-events:
				if !input(e) {
					return
				}
			}
		}
	}()
	return func() {
		defer close(v.Done)
		defer d.Release(id)
		scale := 2
		cols, shown, rows := 0, 0, 0
		var waiting <-chan ui.GridFrame
		var busy, ready, hidden, gpu bool
		var motion SurfaceMotion
		var wake <-chan time.Time
		timer := time.NewTimer(time.Hour)
		timer.Stop()
		defer timer.Stop()
		// mu: the picture (render, motion) for this loop and the view's beat
		// (Tick, on its main thread); sending: a whole picture on its way, the
		// beat waits for it painted (the glints' parts are laid over it).
		var mu sync.Mutex
		var sending bool
		var away atomic.Bool
		defer func() {
			mu.Lock()
			defer mu.Unlock()
			render.Close()
		}()
		beat := d.Tick != nil
		if beat {
			d.Tick(id, func(now time.Time) (*image.RGBA, []image.Rectangle, bool, time.Duration) {
				if !mu.TryLock() { // a picture being made: the next beat
					return nil, nil, false, time.Millisecond
				}
				defer mu.Unlock()
				if gpu || away.Load() { // hidden: the beat stops, a picture painted starts it
					return nil, nil, false, 0
				}
				if sending { // its answer (painted) on its way here: the next beat
					return nil, nil, false, time.Millisecond
				}
				img, show, delay := motion.Animate(render, false, now)
				return img, motion.Dirty(), show, delay
			})
		}
		paint := func(changed bool) { // mu held
			var delay time.Duration
			if gpu {
				var scene *surface.Scene
				scene, delay = motion.Scene(render, changed, time.Now())
				if scene != nil {
					busy = true
					d.Draw(id, scene)
				}
			} else {
				img, show, dl := motion.Animate(render, changed, time.Now())
				delay = dl
				if show {
					busy = true
					sending = beat
					d.Paint(id, img, motion.Dirty())
				}
			}
			if gpu || !beat {
				wake = nil
				if delay > 0 {
					timer.Reset(delay)
					wake = timer.C
				}
			}
		}
		// fit makes the screen as tall as it is now (a call's chat under the
		// views comes and goes; mu held): true, it changed.
		fit := func() bool {
			if all := max(shown, ui.CallRows(cols, shown)); all != rows {
				rows = all
				render.Resize(cols, rows)
				sized(cols, rows, shown)
				return true
			}
			return false
		}
		for {
			var tick <-chan time.Time
			if ready && !busy && !hidden {
				tick = wake
				waiting = v.Grids
			} else {
				waiting = nil
			}
			select {
			case <-v.Stop:
				return
			case <-v.Raise:
				d.Show(id)
			case hidden = <-visibility:
				away.Store(hidden)
				if !hidden {
					ui.RequestRedraw()
				}
			case <-tick:
				mu.Lock()
				paint(false)
				mu.Unlock()
			case e := <-sizes:
				wake = nil
				cols, shown = max(1, e.X/8), max(1, e.Y/16)
				mu.Lock()
				if e.Scale != scale || gpu != e.GPU {
					next, err := NewSoftSurface(in, cols, shown, 8*e.Scale, 16*e.Scale)
					if err != nil {
						mu.Unlock()
						log.Printf("[surface] %v", err)
						continue
					}
					render.Close()
					render, scale, gpu = next, e.Scale, e.GPU
					motion = SurfaceMotion{}
				}
				rows = 0
				fit()
				mu.Unlock()
				ready = true
				ui.RequestRedraw()
			case f := <-waiting:
				mu.Lock()
				if fit() { // the grid is for the old size: the next one
					mu.Unlock()
					ui.RequestRedraw()
					continue
				}
				// With a beat the glints come from it: only a new picture here.
				if gpu {
					if changed := render.PresentScene(f); changed || wake == nil {
						paint(changed)
					}
				} else if img, changed := render.Present(f); img != nil && (changed || !beat && wake == nil) {
					paint(changed)
				}
				mu.Unlock()
			case <-painted:
				busy = false
				mu.Lock()
				sending = false
				mu.Unlock()
			}
		}
	}, nil
}

// A cell of the software's picture is a whole number of Unifont's glyphs,
// glyphW x glyphH pixels (SoftSurface; MountSurface's resize).
const glyphW, glyphH = 8, 16

// surfaceCell is the cell of a view scale pixels to a point and width
// pixels wide, in glyphs: as the Mac's, its rows nearest to rowPoints, as
// long as minCols columns fit the width.
func surfaceCell(scale float64, width int) int {
	n := max(1, int(math.Ceil(rowPoints*scale/glyphH-0.5)))
	for n > 1 && width/(glyphW*n) < minCols {
		n--
	}
	return n
}
