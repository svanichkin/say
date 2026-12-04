package main

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"github.com/svanichkin/say/codec"
	"github.com/svanichkin/say/device"
	"github.com/svanichkin/say/ghost"
	"github.com/svanichkin/say/gui"
	"github.com/svanichkin/say/network/udp"
	"github.com/svanichkin/say/ui"
)

// Ghost mode's Appearance shows our camera over its column (ui/homecam.go),
// covered as a call in ghost mode covers it: the choice under the cursor
// (what is hidden, with what) tried at once, the settings' again when the
// cursor leaves it. The camera runs while the picture is drawn: it stops
// when the menu leaves Appearance, the home screen gives way to a call or
// the window is hidden.

var (
	ghostLookOn  atomic.Bool // the camera runs for the picture
	ghostLookTry struct {
		sync.Mutex
		cover, fill string // tried ("": the settings')
	}
)

func init() { ui.SetHomeCamera(startGhostLook) }

// ghostTry tries a cover (cover true) or a fill; "" the settings' again.
// Only the one tried is taken back: the cursor's leaving may come after it
// came onto the next.
func ghostTry(cover bool, v, was string) {
	ghostLookTry.Lock()
	defer ghostLookTry.Unlock()
	at := &ghostLookTry.fill
	if cover {
		at = &ghostLookTry.cover
	}
	if v != "" || *at == was {
		*at = v
	}
}

func ghostTried() (cover, fill string) {
	ghostLookTry.Lock()
	defer ghostLookTry.Unlock()
	return ghostLookTry.cover, ghostLookTry.fill
}

// ghostLookShown is the picture's size while it is to be fed.
func ghostLookShown() (cols, rows int, ok bool) {
	cols, rows, ok = ui.HomeCameraSlot()
	return cols, rows, ok && ui.HomeShown() && !gui.Hidden()
}

// startGhostLook starts the camera for the picture, unless it runs.
func startGhostLook() {
	if gui.Hidden() || !ghostLookOn.CompareAndSwap(false, true) {
		return
	}
	go runGhostLook()
}

func runGhostLook() {
	defer ghostLookOn.Store(false)
	ctx, cancel := context.WithCancel(context.Background())
	frames, err := device.StartCameraStream(ctx)
	if err != nil {
		cancel()
		log.Printf("[ghost] the settings' camera: %v", err)
		time.Sleep(3 * time.Second) // not asked again at once; the picture: the noise, then the test card
		return
	}
	log.Printf("[ghost] the settings' camera on")
	defer func() {
		cancel()
		for range frames {
		}
		ui.SetHomeCameraFrame(nil)
		log.Printf("[ghost] the settings' camera off")
	}()
	eyes := ghost.NewEyes()
	eyes.Noise = func(w, h int) []byte { return ui.StaticPixels(w, h, time.Now()).Y }
	enc := udp.NewSelfViewEncoder()
	start := time.Now()
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			if _, _, ok := ghostLookShown(); !ok {
				return
			}
			ui.RequestRedraw() // drawn while the camera starts: still wanted
		case f, ok := <-frames:
			if !ok {
				return
			}
			cols, rows, shown := ghostLookShown()
			if !shown {
				return
			}
			if f.Data == nil {
				continue
			}
			eyes.Accent, _ = ui.Accents()
			eyes.CoverAs, eyes.FillAs = ghostTried()
			data, _ := eyes.Frame(f.Data, f.Width, f.Height, time.Since(start))
			if data == nil {
				continue
			}
			tf, err := udp.SelfView(codec.Frame{Data: data, Width: f.Width, Height: f.Height}, cols, rows, enc)
			if err != nil {
				log.Printf("[ghost] the settings' picture: %v", err)
				continue
			}
			ui.SetHomeCameraFrame(tf)
		}
	}
}
