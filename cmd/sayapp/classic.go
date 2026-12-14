//go:build (darwin && !ios) || windows || (((linux && !android) || freebsd || netbsd) && cgo)

package main

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/svanichkin/say/app"
	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/desk"
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/gui"
	"github.com/svanichkin/say/internal/surface"
	"github.com/svanichkin/say/term"
	"github.com/svanichkin/say/ui"
)

// The session owns the menu and at most one attached Classic view.
// The platform build supplies its transport and teardown.
type classicHost struct {
	mu        sync.Mutex
	view      *classicView
	placePath string
	hidden    atomic.Bool
	size      atomic.Pointer[viewSize]
	geometry  struct {
		sync.Mutex
		last    model.Place
		pending *time.Timer
	}
}
type viewSize struct{ cols, rows, shown int }
type classicView struct {
	closing bool // protected by host.mu
	id      int
	done    chan struct{}
	stop    chan struct{}
	grids   chan ui.GridFrame
	raise   chan struct{}
}

func init() {
	if !desk.HasWindow() {
		return
	}
	h := new(classicHost)
	window.run = h.run
	window.embedded = true
	window.startClassic = h.open
	window.show = func() {
		if err := h.open(); err != nil {
			log.Printf("[classic] %v", err)
		}
	}
	window.away = h.close
	window.hide = h.close
	window.hidden = h.hidden.Load
	window.place = h.place
	window.setPlace = h.setPlace
}

// The system window can move many times during a drag. Persist settled geometry
// and flush pending changes before a switch or exit.
func (h *classicHost) place() (model.Place, bool) {
	g := &h.geometry
	g.Lock()
	defer g.Unlock()
	if g.pending != nil {
		return g.last, true
	}
	return gui.LoadPlace(h.placePath)
}

func (h *classicHost) setPlace(p model.Place) {
	if p.W <= 0 || p.H <= 0 {
		return
	}
	g := &h.geometry
	g.Lock()
	defer g.Unlock()
	g.last = p
	if g.pending != nil {
		g.pending.Stop()
	}
	g.pending = time.AfterFunc(time.Second, h.flushPlace)
}

func (h *classicHost) flushPlace() {
	g := &h.geometry
	g.Lock()
	defer g.Unlock()
	if g.pending == nil {
		return
	}
	g.pending.Stop()
	g.pending = nil
	if err := gui.SavePlace(h.placePath, g.last); err != nil {
		log.Printf("[window] %v", err)
	}
}

func (h *classicHost) run(run func() error, in gui.Input) error {
	h.placePath = in.Place
	h.hidden.Store(true)
	ui.SetWindowHidden(true)
	h.size.Store(&viewSize{gui.Cols, gui.Rows, gui.Rows})
	term.SetWindow(func() (int, int) { s := h.size.Load(); return s.cols, s.rows })
	return gui.NativeLoop(func() error { defer h.flushPlace(); defer h.close(); return run() })
}

func (h *classicHost) open() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if v := h.view; v != nil {
		select {
		case v.raise <- struct{}{}:
		default:
		}
		return nil
	}
	h.flushPlace()
	v := &classicView{
		done: make(chan struct{}), stop: make(chan struct{}),
		grids: make(chan ui.GridFrame, 1), raise: make(chan struct{}, 1),
	}
	run, err := mountClassic(h, v)
	if err != nil {
		return err
	}
	h.activate(v)
	go run()
	return nil
}

func (h *classicHost) activate(v *classicView) {
	h.view = v
	app.UseGridScreen()
	h.hidden.Store(false)
	ui.SetWindow(v.push)
	ui.StartHome(func() { go h.actions(v).close() })
	ui.UseHome()
	ui.SetWindowHidden(false)
	ui.EnsureRenderer(context.Background())
}

func (h *classicHost) close() { h.retire(nil) }

// Closing from the menu can be delayed by a switch. Check ownership
// before sending a session command, not only before releasing the view.
func (h *classicHost) actions(v *classicView) windowActions {
	return windowActions{
		tray: true,
		pause: func(hidden bool) {
			h.mu.Lock()
			defer h.mu.Unlock()
			if h.view == v {
				h.hidden.Store(hidden)
				ui.SetWindowHidden(hidden)
			}
		},
		detach: func() { h.retire(v) },
		endCall: func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			if h.view == v && !v.closing {
				v.closing = true
				ui.WindowClosed()
			}
		},
		quit: ui.Interrupt,
	}
}

// A late exit or close from an old window cannot retire a new one.
func (h *classicHost) retire(which *classicView) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if v := h.view; v != nil && (which == nil || which == v) {
		close(v.stop)
		h.view = nil
		app.UseSystemScreen()
		h.hidden.Store(true)
		ui.SetWindowHidden(true)
		ui.DetachGrid()
		ui.SetWindow(func(*cells.Grid) {})
		if which != nil {
			nativeSurface.Hide(v.id)
		}
		<-v.done
	}
}

// Keep only the latest grid while the consumer is busy.
func (v *classicView) push(g *cells.Grid) {
	select {
	case <-v.stop:
		return
	default:
	}
	select {
	case <-v.grids:
	default:
	}
	select {
	case <-v.stop:
	case v.grids <- ui.RetainGrid(g):
	}
}

// Each reader belongs to one instance. Check identity before handing
// input to the session, including close, quit and resize notifications.
func (h *classicHost) dispatch(v *classicView, e surface.Event) bool {
	h.mu.Lock()
	current := h.view == v
	h.mu.Unlock()
	if !current {
		return false
	}
	switch e.Kind {
	case "hidden":
		h.actions(v).pause(e.X != 0)
	case "url", "file":
		if window.opened != nil {
			window.opened(e.Text, e.Kind == "file")
		}
	case "key":
		ui.KeyInput(rune(e.X))
	case "click":
		ui.ClickAt(e.X, e.Y)
	case "hover":
		ui.HoverAt(e.X, e.Y)
	case "paste":
		ui.PasteInput(e.Text)
	case "detail":
		ui.StepVideoDetail(e.X)
	case "close":
		h.actions(v).close()
		return false
	case "quit":
		h.actions(v).quit()
		return false
	}
	return true
}
