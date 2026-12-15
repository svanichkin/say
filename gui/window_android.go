//go:build android

package gui

import (
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/mobile"
	"github.com/svanichkin/say/term"
)

// Available reports whether Say opens a window of its own here: no, the
// phone's app shows it (Mobile).
func Available() bool { return false }

// Phone is Say's window in a phone's app: Ebitengine's view (ebitenmobile
// bind gives the app its view controller), as the window elsewhere.
//
// Ebitengine itself cannot be stopped and begun again in a process, nor have
// two views: the app keeps its one view, and Close leaves nothing running in
// it.
type Phone struct {
	g    *game
	open chan struct{} // opened again (Open)
}

// Mobile makes the window for a phone's app: the screen Say draws into
// (term.SetWindow: its size; Set: the screens drawn), drawn by Ebitengine's view once the app shows
// it; keyboard: the app brings its keyboard up (the chat's line
// tapped) or puts it away (a tap elsewhere, the screen dragged).
// Once.
func Mobile(in Input, keyboard func(up bool)) *Phone {
	screen := NewScreen(Cols, Rows)
	term.SetWindow(screen.Size) // its size; the screens drawn come to Set
	if in.Screens != nil {
		in.Screens(screen.Set)
	}
	g := &game{touch: touch{in: in, size: screen.Size, keyboard: keyboard}, screen: screen, phone: true}
	// As Run: Draw draws only what changed, the rest of the picture kept.
	ebiten.SetScreenClearedEveryFrame(false)
	// A frame when asked for (tick) or with a finger, as Run.
	ebiten.SetFPSMode(ebiten.FPSModeVsyncOffMinimum)
	mobile.SetGame(g)
	p := &Phone{g: g, open: make(chan struct{}, 1)}
	go p.tick()
	return p
}

// tick asks for the window's frames, as often as what moves in it is drawn;
// closed, until what it kept is freed, then none: Ebitengine's thread sleeps.
func (p *Phone) tick() {
	for {
		if appHidden() && p.g.freed.Load() {
			<-p.open
			continue
		}
		time.Sleep(animateEvery)
		ebiten.ScheduleFrame()
	}
}

// Close: the window is shown no more: its images and fonts are freed, and
// nothing is drawn until Open.
func (p *Phone) Close() { hideApp() }

// Open shows the window again, all of it made anew.
func (p *Phone) Open() {
	showApp()
	select {
	case p.open <- struct{}{}:
	default:
	}
}

// Lift is the keyboard's height over the view, in pixels (0: down): the
// screen goes up, its end just over the keyboard.
func (p *Phone) Lift(px int) {
	p.g.lift.Store(int32(max(0, px)))
	ebiten.ScheduleFrame()
}

// Safe is what the system covers at the top of the view, pixels: its clock,
// the camera.
func (p *Phone) Safe(px int) {
	p.g.safe.Store(int32(max(0, px)))
	ebiten.ScheduleFrame()
}
