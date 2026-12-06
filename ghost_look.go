package main

import (
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/svanichkin/say/codec"
	"github.com/svanichkin/say/core/selfview"
	"github.com/svanichkin/say/gui"
	"github.com/svanichkin/say/network/udp"
	"github.com/svanichkin/say/ui"
)

// Ghost mode's Appearance shows our camera over its column (ui/homecam.go):
// the window watches our picture (core/selfview: the camera, covered as a
// call in ghost mode covers it, the choice under the cursor tried at once)
// while the picture is drawn: it stops watching when the menu leaves
// Appearance, the home screen gives way to a call or the window is hidden.

var (
	ghostLookOn atomic.Bool // the window watches our picture
)

func init() { ui.SetHomeCamera(startGhostLook) }

// ghostLookShown is the picture's size while it is to be fed.
func ghostLookShown() (cols, rows int, ok bool) {
	cols, rows, ok = ui.HomeCameraSlot()
	return cols, rows, ok && ui.HomeShown() && !gui.Hidden()
}

// startGhostLook watches our picture for the window's, unless it does.
func startGhostLook() {
	if gui.Hidden() || !ghostLookOn.CompareAndSwap(false, true) {
		return
	}
	go runGhostLook()
}

func runGhostLook() {
	defer ghostLookOn.Store(false)
	var encMu sync.Mutex
	enc := udp.NewSelfViewEncoder()
	stop := selfview.Watch(func(f codec.Frame) {
		cols, rows, shown := ghostLookShown()
		if !shown {
			return
		}
		encMu.Lock()
		tf, err := udp.SelfView(f, cols, rows, enc)
		encMu.Unlock()
		if err != nil {
			log.Printf("[ghost] the settings' picture: %v", err)
			return
		}
		ui.SetHomeCameraFrame(tf)
	})
	defer func() {
		stop()
		ui.SetHomeCameraFrame(nil)
	}()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for range tick.C {
		if _, _, ok := ghostLookShown(); !ok {
			return
		}
		ui.RequestRedraw() // drawn while the camera starts: still wanted
	}
}
