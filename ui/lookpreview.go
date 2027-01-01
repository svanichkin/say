package ui

import (
	"time"

	"github.com/svanichkin/say/internal/uiprobe"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/codec"
)

// Ghost mode's Appearance shows our camera over its column (ui/homecam.go):
// Say watches our picture (api.WatchLook: the camera, covered as a call in
// ghost mode covers it, the choice under the cursor tried at once) while
// the picture is drawn: it stops watching when the menu leaves Appearance,
// the home screen gives way to a call or the window is hidden (hidden: nil,
// never). The computer's start (app) and the phone's window (mobile/window)
// set it (SetHomePreview).

func LookPreview(hidden func() bool) PreviewWatcher {
	shown := func() (cols, rows int, ok bool) {
		cols, rows, ok = HomeCameraSlot()
		return cols, rows, ok && HomeShown() && (hidden == nil || !hidden())
	}
	return func(cancel <-chan struct{}, deliver func(*codec.TextFrame)) {
		if _, _, ok := shown(); !ok {
			return
		}
		scan, stopScan := watchPairing(cancel, func() bool { _, _, ok := shown(); return ok })
		defer stopScan()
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
				if scan != nil && !scan() {
					return
				}
				RequestRedraw()
			}
		}
	}
}
