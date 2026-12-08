//go:build ios

package gui

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/mobile"
	"github.com/svanichkin/say/term"
)

// Available reports whether Say opens a window of its own here: no, the
// phone's app shows it (Mobile).
func Available() bool { return false }

// Phone is Say's window in a phone's app: Ebitengine's view (ebitenmobile
// bind gives the app its view controller), as the window elsewhere.
type Phone struct{ g *game }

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
	g := &game{screen: screen, in: in, keyboard: keyboard, phone: true}
	// As Run: Draw draws only what changed, the rest of the picture kept.
	ebiten.SetScreenClearedEveryFrame(false)
	mobile.SetGame(g)
	return &Phone{g}
}

// Lift is the keyboard's height over the view, in pixels (0: down): the
// screen goes up, its end just over the keyboard.
func (p *Phone) Lift(px int) { p.g.lift.Store(int32(max(0, px))) }
