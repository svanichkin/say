//go:build ios || android

// Package window is Say's own look on a phone: Say's window, as on a
// computer, the menu and the calls in it (say/ui drawing, say/gui showing
// it: in the app's view as the computer's system window does). Bound with ebitenmobile beside saycore/api.
package window

import (
	"context"
	"sync"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/gui"
	"github.com/svanichkin/say/tones"
	"github.com/svanichkin/say/ui"
	"github.com/svanichkin/saycore/api"
)

var mu sync.Mutex

// Events is what Say's window asks of the app: Keyboard, its
// keyboard up (a line typed in tapped: the chat's, a menu's field) or away;
// Choose, its chooser of a file of a kind ("image": a picture, a person's;
// "": any, to send in the chat), the path chosen given back (Chosen).
type Events interface {
	Keyboard(up bool)
	Choose(kind string)
}

var (
	window *gui.Phone        // made once
	open   bool              // the window is shown
	asks   Events            // what it asks of the app goes here
	safe   int               // what the system covers at the top, pixels (Safe)
	chosen func(path string) // where the file chosen goes (Chosen)
	place  *model.Navigation // where the window is to show the menu as it is shown (Restore; nil: Say starts in it)
)

// Show shows Say in Say's own look: Say's window, as on a computer
// (say/gui drawing say/ui: the menu, the call being dialled, the call),
// drawn by Ebitengine's view, which the app shows (the view controller
// ebitenmobile gives it, one for the app's life); the menu's answers come to
// it from now on (the native lists hear them again as they listen).
// Close ends it. stacked: a phone's call, the views one under the other, the chat
// under them; else a tablet's, as a computer's window. It shows the menu
// where the look before left it (Restore); none: Say starts in this one,
// first its way into the network.
func Show(ev Events, stacked bool) {
	mu.Lock()
	defer mu.Unlock()
	asks = ev
	ui.SetStacked(stacked)
	madeLocked()
	window.Safe(safe)
	if !open {
		open = true
		ui.StartHome(nil) // nothing to close: no x
		ui.ShowHome(true)
		if place == nil {
			ui.Join()
		}
		ui.EnsureRenderer(context.Background())
		window.Open()
	}
	api.SetScreen(ui.Screen()) // the calls are shown here, whichever look was before
	ui.UseHome()               // the menu's answers come here
	if place != nil {
		ui.RestoreHome(*place)
		place = nil
	}
}

// Navigation is where the window's menu is, for the other look to go on
// from (model.Switch): the window not shown, the first column.
func Navigation() *model.Navigation {
	mu.Lock()
	shown := open
	mu.Unlock()
	if !shown {
		return &model.Navigation{}
	}
	nav := ui.HomeNavigation()
	return &nav
}

// Restore shows the menu at nav (where the other look left it): at once,
// or as the window is shown (Show).
func Restore(nav model.Navigation) {
	mu.Lock()
	if !open {
		place = &nav
		mu.Unlock()
		return
	}
	mu.Unlock()
	ui.RestoreHome(nav)
}

// madeLocked makes the window, once (mu held): the app's view may give its
// own (View) before it is shown.
func madeLocked() *gui.Phone {
	if window == nil {
		ui.SetPixelMode()
		ui.SetMenuSound(tones.Menu)
		ui.SetHomePreview(ui.LookPreview(nil)) // our camera in Appearance, as the computer's
		ui.SetChooseFile(func(kind string, done func(path string)) {
			mu.Lock()
			chosen = done
			ev := asks
			mu.Unlock()
			if ev != nil {
				ev.Choose(kind)
			}
		})
		window = gui.Mobile(gui.SayInput(), func(up bool) {
			mu.Lock()
			ev := asks
			mu.Unlock()
			if ev != nil {
				ev.Keyboard(up)
			}
		})
	}
	return window
}

// Safe is what the system covers at the top of Say's window, pixels (the
// clock, the camera): a call's views begin under it.
func Safe(top int) {
	mu.Lock()
	safe = top
	w := window
	mu.Unlock()
	if w != nil {
		w.Safe(top)
	}
}

// Close ends Say's window, the app's native lists shown instead: its menu
// hears the core no more, nothing is drawn, what it kept is freed.
func Close() {
	mu.Lock()
	defer mu.Unlock()
	if !open {
		return
	}
	open = false
	ui.JoinOver()
	ui.StopRenderer()
	ui.StopHome()
	window.Close()
}

// Key is a key of the app's keyboard, as typed in Say's window ('\r'
// Enter, 0x7f Backspace); Paste, text pasted.
func Key(r int32)       { ui.KeyInput(rune(r)) }
func Paste(text string) { ui.PasteInput(text) }

// Lift is the keyboard's height over Say's window, pixels (0: down): its
// screen goes up, the line typed in over the keyboard.
func Lift(px int) {
	mu.Lock()
	w := window
	mu.Unlock()
	if w != nil {
		w.Lift(px)
	}
}

// Chosen is the file chosen (Events.Choose; "": none).
func Chosen(path string) {
	mu.Lock()
	done := chosen
	chosen = nil
	mu.Unlock()
	if done != nil && path != "" {
		done(path)
	}
}
