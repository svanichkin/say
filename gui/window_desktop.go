//go:build (darwin && !ios) || windows

package gui

import (
	"errors"
	"io"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/svanichkin/saycore/device"
)

// Available reports whether this system has the window.
func Available() bool { return true }

// Room left on the monitor for the menu bar, the title bar and the dock.
const (
	marginW = 80
	marginH = 160
)

// Run shows the window and runs app meanwhile; the window closes when app
// returns. It must be called on the main goroutine (macOS wants windows on
// the main thread).
func Run(app func() error, in Input) error {
	screen := NewScreen(Cols, Rows)
	device.SetScreen(io.Discard, screen.Size) // its size: the screens drawn come to Set
	if in.Screens != nil {
		in.Screens(screen.Set)
	}
	keepAwake()

	g := &game{screen: screen, in: in}
	s := ebiten.Monitor().DeviceScaleFactor()
	g.setMetrics(s)

	var appErr error
	go func() {
		appErr = app()
		g.done.Store(true)
	}()

	mw, mh := ebiten.Monitor().Size()
	w := min(int(float64(Cols*g.cw)/g.scale), mw-marginW)
	h := min(int(float64(Rows*g.ch)/g.scale), mh-marginH)
	minW, minH := int(float64(minCols*g.cw)/g.scale), int(float64(minRows*g.ch)/g.scale)
	ebiten.SetWindowTitle("Say")
	setWindowIcon()
	ebiten.SetWindowSize(w, h)
	g.place.path = in.Place
	if p, ok := loadPlace(in.Place); ok {
		// Where it was closed, as large (no smaller than the window can be).
		ebiten.SetWindowSize(max(p.W, minW), max(p.H, minH))
		ebiten.SetWindowPosition(p.X, p.Y)
		g.place.saved, g.place.seen = p, p
	}
	ebiten.SetWindowSizeLimits(minW, minH, -1, -1)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowClosingHandled(true)
	ebiten.SetRunnableOnUnfocused(true)
	ebiten.SetScreenClearedEveryFrame(false)
	catchQuit() // runs once the window's run loop does: its menu is there by then
	if err := ebiten.RunGame(g); err != nil && !errors.Is(err, ebiten.Termination) {
		return err
	}
	return appErr
}
