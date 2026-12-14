package app

import (
	"context"
	"sync/atomic"

	"github.com/svanichkin/say/internal/mediasink"
	"github.com/svanichkin/say/ui"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/codec"
	"github.com/svanichkin/saycore/core/screen"
)

// desktopScreen is installed before ListenOn and stays until Stop. Desktop
// views always negotiate pixels. The terminal installs its own screen.
type desktopScreen struct {
	native, grid api.Screen
	classic      atomic.Bool
}

var desktop atomic.Pointer[desktopScreen]

func installDesktop() func() {
	// SetScreen(nil) creates the core's native screen. Keep its implementation
	// of View, including the dimensions updated by api.SetViewShape.
	api.SetScreen(nil)
	d := &desktopScreen{native: screen.Get(), grid: ui.Screen()}
	desktop.Store(d)
	api.SetScreen(d)
	return func() {
		if desktop.CompareAndSwap(d, nil) {
			mediasink.SetVideo(nil)
			api.SetScreen(nil)
		}
	}
}

func (d *desktopScreen) selectGrid(on bool) {
	if d.classic.Swap(on) == on {
		return
	}
	if !on {
		d.grid.ClearFrames()
	}
	if w, h, ok := d.View(); ok {
		api.ViewChanged(w, h)
	}
}
func (d *desktopScreen) target() api.Screen {
	if d.classic.Load() {
		return d.grid
	}
	return d.native
}
func (d *desktopScreen) Pixels() bool                      { return true }
func (d *desktopScreen) Mono() bool                        { return false }
func (d *desktopScreen) View() (int, int, bool)            { return d.target().View() }
func (d *desktopScreen) SelfSlot() (int, int, bool)        { return d.target().SelfSlot() }
func (d *desktopScreen) SetLocal(f *codec.TextFrame) bool  { return d.target().SetLocal(f) }
func (d *desktopScreen) SetRemote(f *codec.TextFrame) bool { return d.target().SetRemote(f) }
func (d *desktopScreen) ClearFrames()                      { d.target().ClearFrames() }
func (d *desktopScreen) ClearLocal()                       { d.target().ClearLocal() }
func (d *desktopScreen) Redraw()                           { d.target().Redraw() }

// Only the visible Classic host starts its renderer, also on a mid-call mount.
func (d *desktopScreen) Start(context.Context) {}

// UseGridScreen routes calls to the terminal or classic grid.
func UseGridScreen() {
	if d := desktop.Load(); d != nil {
		d.selectGrid(true)
		return
	}
	api.SetScreen(ui.Screen())
}

// UseSystemScreen selects the native window's screen.
func UseSystemScreen() {
	if d := desktop.Load(); d != nil {
		d.selectGrid(false)
		return
	}
	api.SetScreen(nil)
}
