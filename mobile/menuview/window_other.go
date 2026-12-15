//go:build !ios && !android

package menuview

import "github.com/svanichkin/say/desk/model"

// sayWindow off a phone (the tests): a window that keeps the place it is
// shown at, as Say's window on a phone does.
func sayWindow() (func() *model.Navigation, func(model.Navigation)) {
	return func() *model.Navigation { nav := windowAt; return &nav },
		func(nav model.Navigation) { windowAt = nav }
}

var windowAt model.Navigation // where the stand-in window shows the menu
