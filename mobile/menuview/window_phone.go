//go:build ios || android

package menuview

import (
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/mobile/window"
)

// sayWindow is Say's own look's window as the looks' switch sees it:
// where its menu is, and the menu shown at a place.
func sayWindow() (func() *model.Navigation, func(model.Navigation)) {
	return window.Navigation, window.Restore
}
