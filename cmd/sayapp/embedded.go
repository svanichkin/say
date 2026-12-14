//go:build (darwin && !ios) || windows || (((linux && !android) || freebsd || netbsd) && cgo)

package main

import (
	"image"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/svanichkin/say/gui"
	"github.com/svanichkin/say/internal/surface"
	"github.com/svanichkin/say/ui"
)

// The native view delivers input on its main thread. Rendering has a separate
// worker with one frame in flight and one replaceable grid waiting.
func mountClassic(h *classicHost, v *classicView) (func(), error) {
	in := gui.SayInput()
	render, err := gui.NewSoftSurface(in, gui.Cols, gui.Rows, 16, 32)
	if err != nil {
		return nil, err
	}
	visibility := make(chan bool, 1)
	events := make(chan surface.Event, 64)
	sizes := make(chan surface.Event, 1)
	painted := make(chan struct{}, 1)
	id := nativeSurface.Mount(func(e surface.Event) {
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
			case <-v.stop:
			}
		}
	})
	v.id = id
	go func() {
		for {
			select {
			case <-v.stop:
				return
			case e := <-events:
				if !h.dispatch(v, e) {
					return
				}
			}
		}
	}()
	return func() {
		defer close(v.done)
		defer nativeSurface.Release(id)
		scale := 2
		var waiting <-chan ui.GridFrame
		var busy, ready, hidden, gpu bool
		var motion gui.SurfaceMotion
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
		beat := nativeSurface.Tick != nil
		if beat {
			nativeSurface.Tick(id, func(now time.Time) (*image.RGBA, []image.Rectangle, bool, time.Duration) {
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
					nativeSurface.Draw(id, scene)
				}
			} else {
				img, show, d := motion.Animate(render, changed, time.Now())
				delay = d
				if show {
					busy = true
					sending = beat
					nativeSurface.Paint(id, img, motion.Dirty())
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
		for {
			var tick <-chan time.Time
			if ready && !busy && !hidden {
				tick = wake
				waiting = v.grids
			} else {
				waiting = nil
			}
			select {
			case <-v.stop:
				return
			case <-v.raise:
				nativeSurface.Show(id)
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
				x, y := max(1, e.X/8), max(1, e.Y/16)
				mu.Lock()
				if e.Scale != scale || gpu != e.GPU {
					next, err := gui.NewSoftSurface(in, x, y, 8*e.Scale, 16*e.Scale)
					if err != nil {
						mu.Unlock()
						log.Printf("[surface] %v", err)
						continue
					}
					render.Close()
					render, scale, gpu = next, e.Scale, e.GPU
					motion = gui.SurfaceMotion{}
				}
				render.Resize(x, y)
				mu.Unlock()
				h.size.Store(&viewSize{x, y, y})
				ui.CallRows(x, y)
				ready = true
				ui.RequestRedraw()
			case f := <-waiting:
				mu.Lock()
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
