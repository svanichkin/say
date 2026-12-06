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

func trayOf(name string, d *Desk) skin.Tray {
	if name == skin.System {
		return system.NewTray(d.menu)
	}
	return classic.NewTray(d.menu)
}
