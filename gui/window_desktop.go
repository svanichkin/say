//go:build (darwin && !ios) || windows || (((linux && !android) || freebsd || netbsd) && cgo)

package gui

import (
	"errors"
	"time"

	"github.com/svanichkin/say/term"

	"github.com/hajimehoshi/ebiten/v2"
)

// Available reports whether this system has the window.
func Available() bool { return true }

// Room left on the monitor for the menu bar, the title bar and the dock.
const (
	marginW = 80
	marginH = 160
)

// hiddenEvery is how often the window, hidden, looks whether it is shown.
const hiddenEvery = time.Second

// tick asks for the window's frames: as often as what moves in it is drawn;
// hidden, now and then.
func (g *game) tick() {
	for !g.done.Load() {
		if windowHidden.Load() && g.freed.Load() {
			select {
			case <-windowWake:
			case <-time.After(hiddenEvery):
			}
		} else {
			time.Sleep(animateEvery)
		}
		ebiten.ScheduleFrame()
	}
}

// Run shows the window and runs app meanwhile; the window closes when app
// returns. It must be called on the main goroutine (macOS wants windows on
// the main thread).
func Run(app func() error, in Input) error {
	screen := NewScreen(Cols, Rows)
	term.SetWindow(screen.Size) // its size; the screens drawn come to Set
	if in.Screens != nil {
		in.Screens(screen.Set)
	}
	keepAwake()

	g := &game{touch: touch{in: in, size: screen.Size}, screen: screen}
	s := ebiten.Monitor().DeviceScaleFactor()
	g.setMetrics(s, 0)

	titleHeight = desktopTitleHeight()
	saved, restored := g.place.restore(in.Place)
	saved = contentPlace(saved, titleHeight)
	var appErr error
	go func() {
		appErr = app()
		g.done.Store(true)
		ebiten.ScheduleFrame()
	}()

	mw, mh := ebiten.Monitor().Size()
	w := min(int(float64(Cols*g.cw)/g.scale), mw-marginW)
	h := min(int(float64(Rows*g.ch)/g.scale), mh-marginH)
	minW, minH := int(float64(minCols*g.cw)/g.scale), int(float64(minRows*g.ch)/g.scale)
	if titleHeight > 0 {
		minW, minH = max(minW, 480), max(minH, 480-titleHeight)
	}
	ebiten.SetWindowTitle("Say")
	setWindowIcon()
	ebiten.SetWindowSize(w, h)
	if restored {
		// Where it was closed, as large (no smaller than the window can be).
		ebiten.SetWindowSize(max(saved.W, minW), max(saved.H, minH))
		ebiten.SetWindowPosition(saved.X, saved.Y)
	}
	ebiten.SetWindowSizeLimits(minW, minH, -1, -1)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	if restored && saved.Max {
		ebiten.MaximizeWindow()
	}
	ebiten.SetWindowClosingHandled(true)
	if in.Away {
		ebiten.SetWindowVisible(false)
	}
	ebiten.SetRunnableOnUnfocused(true)
	ebiten.SetScreenClearedEveryFrame(false)
	// A frame when asked for (tick) or on input, not with every refresh of
	// the display: Ebitengine shows the window anew each time while anything
	// in it moves, drawn or not.
	ebiten.SetFPSMode(ebiten.FPSModeVsyncOffMinimum)
	go g.tick()
	catchQuit() // runs once the window's run loop does: its menu is there by then
	if err := ebiten.RunGame(g); err != nil && !errors.Is(err, ebiten.Termination) {
		return err
	}
	return appErr
}
