//go:build ((linux && !android) || freebsd || netbsd) && cgo

package desk

import (
	"github.com/svanichkin/say/desk/gtk"
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/desk/skin"
)

// HasWindow: the system look has a window of its own here (desk/gtk:
// GNOME's controls).
func HasWindow() bool { return true }

// systemWindow readies it, drawing the desk's menu.
func systemWindow(d *Desk) bool {
	gtk.Open(d.menu, gtk.Options{Shown: d.shown, Place: d.o.Place, SetPlace: d.o.SetPlace, Side: d.o.Side, SetSide: d.o.SetSide, Own: d.o.Own, Logo: d.o.Logo})
	return true
}

func showSystem(on bool) { gtk.Window(on) }
func diallingSystem()    { gtk.Dialling() }
func callSystem(on bool) { gtk.Call(on) }
func ringingSystem(who, host string, peerGhost, ghostFirst bool) {
	gtk.Ringing(who, host, peerGhost, ghostFirst)
}
func ringingOverSystem()                        { gtk.RingingOver() }
func systemNavigation(d *Desk) model.Navigation { return gtk.Navigation() }
func systemGo(nav model.Navigation)             { gtk.Restore(nav) }

// OnAgain: Say started again as it runs.
func OnAgain(f func()) { gtk.OnAgain(f) }

// Available: Say's icon is in the panel, where the desktop has a place for
// it; with none Say started again brings its window back.
func Available() bool { return true }

func iconOn(on bool, png []byte) {
	if d := the; d != nil {
		gtk.Tray(on, png, d.Open, d.o.Own)
	}
}

// ChooseFile is the system's chooser of files (model.Menu's ChooseFile;
// Say's window's too).
var ChooseFile = gtk.ChooseFile

// trayOf: the icon is the same in either look (iconOn); the model changed:
// the window is drawn again.
func trayOf(string, *Desk) skin.Tray { return icon{} }

type icon struct{}

func (icon) Start()   {}
func (icon) Stop()    {}
func (icon) Changed() { gtk.Changed() }
func (icon) Close()   {}

// shareOf: no sharing of files from the menu here.
// trayMenu: the tray shows no menu of the model's here.
const trayMenu = false

func shareOf(string) func(file string) { return nil }

// OnOpen gives f the say: links another Say started with hands over (the
// first Say's own come as its argument).
func OnOpen(f func(s string, file bool)) { gtk.OnOpen(func(s string) { f(s, false) }) }

// ClaimLinks makes say: links Say's: its launcher in the user's
// applications, the scheme's handler.
func ClaimLinks() error { return gtk.ClaimLinks() }

// Show shows Say's window.
func (d *Desk) Show() { d.Open() }
