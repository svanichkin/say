package main

import (
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/gui"
)

// Systems without a native window use the in-process pixel window.
type windowDriver struct {
	run              func(func() error, gui.Input) error
	startClassic     func() error
	embedded         bool
	opened           func(string, bool)
	show, hide, away func()
	hidden           func() bool
	place            func() (model.Place, bool)
	setPlace         func(model.Place)
}

var window = windowDriver{run: gui.Run, show: gui.ShowWindow, hide: gui.HideWindow, away: gui.TakeAway, hidden: gui.Hidden, place: gui.Place, setPlace: gui.SetPlace}

// Closing a window with a tray ends only the call. A switch releases the
// view without any call command. On rio closing the host exits the session,
// whose shutdown already hangs up.
type windowActions struct {
	tray                  bool
	pause                 func(bool)
	detach, endCall, quit func()
}

func (w windowActions) close() {
	if !w.tray {
		w.quit()
		return
	}
	w.endCall()
	w.detach()
}
