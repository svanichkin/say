//go:build darwin && !ios

package desk

import (
	"github.com/svanichkin/say/desk/classic"
	"github.com/svanichkin/say/desk/mac"
	"github.com/svanichkin/say/desk/skin"
	"github.com/svanichkin/say/desk/system"
)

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

func trayOf(name string, d *Desk) skin.Tray {
	if name == skin.System {
		return system.NewTray(d.menu)
	}
	return classic.NewTray(d.o.Window)
}

// shareOf is a skin's sharing of a file (model.Menu's SetShare): the
// system's in its look, none in Say's.
func shareOf(name string) func(file string) {
	if name == skin.System {
		return mac.Share
	}
	return nil
}

// OnOpen gives f the say: links and the cards' files (file: a path) the
// system opens in Say.
func OnOpen(f func(s string, file bool)) { mac.OnOpen(f) }

// Show opens the tray's panel, as a click on the icon does (what it shows:
// as the menu is now; the classic skin's: Say's window).
func (d *Desk) Show() { mac.OpenPanel() }
