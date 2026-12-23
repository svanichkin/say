//go:build windows

package desk

import (
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/desk/skin"
	"github.com/svanichkin/say/desk/win"
)

// HasWindow: the system look has a window of its own here (desk/win:
// Windows' own controls).
func HasWindow() bool { return true }

// systemWindow readies it, drawing the desk's menu.
func systemWindow(d *Desk) bool {
	win.Open(d.menu, win.Options{Shown: d.shown, Place: d.o.Place, SetPlace: d.o.SetPlace, Side: d.o.Side, SetSide: d.o.SetSide, Logo: d.o.Logo})
	return true
}

func showSystem(on bool) { win.Window(on) }
func diallingSystem()    { win.Dialling() }
func callSystem(on bool) { win.Call(on) }
func ringingSystem(who, host string, peerGhost, ghostFirst bool) {
	win.Ringing(who, host, peerGhost, ghostFirst)
}
func ringingOverSystem()                        { win.RingingOver() }
func systemNavigation(d *Desk) model.Navigation { return win.Navigation() }
func systemGo(nav model.Navigation)             { win.Restore(nav) }

// OnAgain: Say.exe started again is not told here.
func OnAgain(func()) {}

// Available reports whether Say can live in the tray here: the
// notification area.
func Available() bool { return true }

func iconOn(on bool, icon []byte) { win.Tray(on, icon) }

// ChooseFile is Windows' chooser of files (model.Menu's ChooseFile; Say's
// window's too).
var ChooseFile = win.ChooseFile

// trayOf: Say's icon in the notification area, the same in either look: a
// click shows Say's window in the look in use (Open), a right click its own
// items.
func trayOf(_ string, d *Desk) skin.Tray { return win.NewTray(d.Open, d.o.Own) }

// shareOf: no sharing of files from the menu here.
// trayMenu: the tray shows no menu of the model's here.
const trayMenu = false

func shareOf(string) func(file string) { return nil }

// OnOpen gives f the say: links another Say started with hands over (the
// first Say's own come as its argument).
func OnOpen(f func(s string, file bool)) { win.OnOpen(func(s string) { f(s, false) }) }

// ClaimLinks makes say: links Say's: the scheme in the user's registry.
func ClaimLinks() error { return win.ClaimLinks() }

// Show shows Say's window, as a click on the icon does.
func (d *Desk) Show() { d.Open() }
