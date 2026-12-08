package app

import (
	"sync/atomic"
	"time"

	"github.com/svanichkin/say/ui"
	"github.com/svanichkin/saycore/api"
)

// Ghost mode's Appearance shows our camera over its column (ui/homecam.go):
// Say watches our picture (api.WatchLook: the camera, covered as a call in
// ghost mode covers it, the choice under the cursor tried at once) while
// the picture is drawn: it stops watching when the menu leaves Appearance,
// the home screen gives way to a call or the window is hidden.

var ghostLookOn atomic.Bool // our picture is watched

// ghostLook is what starts watching our picture for the home screen, unless
// it is watched; hidden reports whether the window is off the screen (nil:
// a terminal, always shown).
func ghostLook(hidden func() bool) func() {
	off := func() bool { return hidden != nil && hidden() }
	shown := func() (cols, rows int, ok bool) {
		cols, rows, ok = ui.HomeCameraSlot()
		return cols, rows, ok && ui.HomeShown() && !off()
	}
	return func() {
		if off() || !ghostLookOn.CompareAndSwap(false, true) {
			return
		}
		go watchGhostLook(shown)
	}
}

func watchGhostLook(shown func() (cols, rows int, ok bool)) {
	defer ghostLookOn.Store(false)
	stop := api.WatchLook(shown, ui.SetHomeCameraFrame)
	defer func() {
		stop()
		ui.SetHomeCameraFrame(nil)
	}()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for range tick.C {
		if _, _, ok := shown(); !ok {
			return
		}
		ui.RequestRedraw() // drawn while the camera starts: still wanted
	}
}
