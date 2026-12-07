package tcp

import (
	"context"
	"log"
	"net"
	"sync"

	"github.com/svanichkin/say/logs"
	"github.com/svanichkin/say/mediactrl"
)

// Whether we play the peer's sound (its menu's Their sound) goes to the
// peer (frameHear, protocol 20): while we do not, it sends none, as with
// its microphone off. Told as it changes, and at a call's start when off
// (on is what a peer takes until told); a peer of 19 ignores the frame and
// goes on sending.
func startHearSender(ctx context.Context, conn net.Conn) (stop func()) {
	var (
		mu   sync.Mutex
		told = true // the peer's own assumption
	)
	tell := func() {
		mu.Lock()
		defer mu.Unlock()
		on := mediactrl.PlaybackEnabled()
		if on == told || ctx.Err() != nil {
			return
		}
		told = on
		b := byte(0)
		if on {
			b = 1
		}
		logs.LogV("[voice] telling the peer we play its sound: %v", on)
		if err := writeFrameSafe(conn, frameHear, []byte{b}); err != nil {
			log.Printf("[voice] failed to tell the peer whether we play its sound: %v", err)
		}
	}
	tell()
	return mediactrl.Subscribe(func(mediactrl.State) { tell() })
}
