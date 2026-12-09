package app

import (
	"sync"

	"github.com/svanichkin/say/tones"
	"github.com/svanichkin/say/ui"
	"github.com/svanichkin/saycore/api"
)

// calls is Say's window or terminal as the app hearing of calls
// (api.ListenOn's events), as a phone's CallKit is a phone's: a call rings
// on the status screen (ui.Ringing) with the ring heard; a call about to
// begin shows the peer's and our portraits from the address book.
type calls struct {
	self string // our address

	mu   sync.Mutex
	ring func() // stops the ring playing (nil: none plays)
}

func (w *calls) Ringing(who, host string, _, peerGhost, ghostFirst bool) {
	if ring == nil || !ring.Ringing(who, host, peerGhost, ghostFirst) {
		ui.Ringing(who, host, peerGhost, ghostFirst)
	}
	stop := tones.PlayRing()
	w.mu.Lock()
	w.ring = stop
	w.mu.Unlock()
}

// RingingOver stops the ring before the call's sound starts.
func (w *calls) RingingOver() {
	w.mu.Lock()
	stop := w.ring
	w.ring = nil
	w.mu.Unlock()
	if stop != nil {
		stop()
	}
	if ring != nil {
		ring.RingingOver()
	}
	ui.RingingOver()
}

func (w *calls) CallStarting(host string) {
	ui.SetPortraits(api.PortraitOf(host), api.PortraitOf(w.self))
}

func (w *calls) CallStarted(string) { w.tell(true) }
func (w *calls) CallEnded(string)   { w.tell(false) }

func (w *calls) tell(on bool) {
	if onCall != nil {
		onCall(on)
	}
}

var onCall func(on bool)

// OnCall gives f a call begun, and over (another window than ui's shows it),
// before Serve.
func OnCall(f func(on bool)) { onCall = f }

// Ring is another window than ui's ringing a call coming in: Ringing shows
// it (false: not in it, ui's status screen rings), RingingOver takes it off
// (answered, declined, or its caller gone). The ring is heard either way.
type Ring interface {
	Ringing(who, host string, peerGhost, ghostFirst bool) bool
	RingingOver()
}

var ring Ring

// OnRing gives r the calls coming in, before Serve.
func OnRing(r Ring) { ring = r }
