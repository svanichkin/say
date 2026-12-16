//go:build darwin && !ios

package desk

import (
	"github.com/svanichkin/say/desk/apple"
	"github.com/svanichkin/say/desk/mac"
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/desk/skin"
	"github.com/svanichkin/say/desk/system"
)

// HasWindow reports whether the system look has a window of its own here
// (desk/apple's screens beside the program).
func HasWindow() bool { return apple.Available() }

// systemWindow readies it (false: there is none).
func systemWindow(d *Desk) bool {
	return apple.Open(apple.Options{Sound: d.o.Sound, Shown: d.shown, Place: d.o.Place, SetPlace: d.o.SetPlace})
}

func showSystem(on bool) { apple.Window(on) }
func diallingSystem()    { apple.Dialling() }
func callSystem(on bool) { apple.Call(on) }
func ringingSystem(who, host string, peerGhost, ghostFirst bool) {
	apple.Ringing(who, host, peerGhost, ghostFirst)
}
func ringingOverSystem()                      { apple.RingingOver() }
func systemNavigation(*Desk) model.Navigation { return apple.Navigation() }

func systemGo(nav model.Navigation) { apple.Restore(nav) }

// OnAgain gives f Say opened again as it runs: its window is to be shown.
func OnAgain(f func()) { mac.OnAgain(f) }

// Available reports whether Say can live in the tray here.
func Available() bool { return true }

func iconOn(on bool, icon []byte) {
	if on {
		mac.SetIcon(icon)
	}
	mac.Tray(on)
}

// ChooseFile is the system's chooser of files (model.Menu's ChooseFile;
// Say's window's too).
var ChooseFile = mac.ChooseFile

// trayOf: the menu under the icon, the system's panel, in either look
// (Open Say in it shows the window in the look chosen).
func trayOf(_ string, d *Desk) skin.Tray { return system.NewTray(d.menu) }

// trayMenu: the tray shows the menu in either look: the model hears it in
// the classic one too.
const trayMenu = true

// shareOf is the tray's sharing of a file (model.Menu's SetShare): the
// system's, its panel being the system's in either look.
func shareOf(string) func(file string) { return mac.Share }

// OnOpen gives f the say: links and the cards' files (file: a path) the
// system opens in Say.
func OnOpen(f func(s string, file bool)) { mac.OnOpen(f) }

// ClaimLinks: the app bundle claims say: links (its Info.plist).
func ClaimLinks() error { return nil }

// Show opens the tray's panel, as a click on the icon does (what it shows:
// as the menu is now; the classic skin's: Say's window).
func (d *Desk) Show() { mac.OpenPanel() }
