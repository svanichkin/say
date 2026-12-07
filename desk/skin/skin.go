// Package skin is what a skin of the desk is: a look over a window's model
// (desk/model), the model's state kept as the skin changes. Classic is
// Say's own look (desk/classic), System the system's own elements
// (desk/system).
package skin

const (
	Classic = "classic"
	System  = "system"
)

// Of is the skin name, System for one not known (none chosen yet): Say's
// own look only when it is chosen.
func Of(name string) string {
	if name == Classic {
		return Classic
	}
	return System
}

// Tray is a skin's tray: the menu's model shown from Say's icon.
type Tray interface {
	Start()   // the icon's clicks are its own
	Stop()    // what it shows closed, the icon's clicks given up
	Changed() // the model changed: what is shown drawn again
	Close()   // what it shows closed
}
