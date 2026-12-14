package app

import (
	"time"

	"github.com/svanichkin/say/internal/uiprobe"
	"github.com/svanichkin/saycore/codec"

	"github.com/svanichkin/say/ui"
	"github.com/svanichkin/saycore/api"
)

// Ghost mode's Appearance shows our camera over its column (ui/homecam.go):
// Say watches our picture (api.WatchLook: the camera, covered as a call in
// ghost mode covers it, the choice under the cursor tried at once) while
// the picture is drawn: it stops watching when the menu leaves Appearance,
// the home screen gives way to a call or the window is hidden.

func ghostLook(hidden func() bool) ui.PreviewWatcher {
	shown := func() (cols, rows int, ok bool) {
		cols, rows, ok = ui.HomeCameraSlot()
		return cols, rows, ok && ui.HomeShown() && (hidden == nil || !hidden())
	}
	return func(cancel <-chan struct{}, deliver func(*codec.TextFrame)) {
		if _, _, ok := shown(); !ok {
			return
		}
		stop := api.WatchLook(shown, deliver)
		uiprobe.PreviewStart.Inc()
		defer func() {
			stop()
			uiprobe.PreviewStop.Inc()
		}()
		tick := time.NewTicker(250 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-cancel:
				return
			case <-tick.C:
				if _, _, ok := shown(); !ok {
					return
				}
				ui.RequestRedraw()
			}
		}
	}
}
