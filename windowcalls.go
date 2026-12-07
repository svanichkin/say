package main

import (
	"sync"

	"github.com/svanichkin/say/api"
	"github.com/svanichkin/say/device"
	"github.com/svanichkin/say/tones"
	"github.com/svanichkin/say/ui"
)

// windowCalls is Say's window or terminal as the app hearing of calls
// (api.ListenOn's events), as a phone's CallKit is a phone's: a call rings
// on the status screen (ui.Ringing) with the ring heard; a call about to
// begin shows the peer's and our portraits from the address book.
type windowCalls struct {
	home *trayApp
	self string // our address

	mu   sync.Mutex
	ring func() // stops the ring playing (nil: none plays)
}

func (w *windowCalls) Ringing(who, host string, _, peerGhost, ghostFirst bool) {
	ui.Ringing(who, host, peerGhost, ghostFirst)
	stop := device.PlayTone(tones.Ring(), tones.Rate, true)
	w.mu.Lock()
	w.ring = stop
	w.mu.Unlock()
}

// RingingOver stops the ring before the call's sound starts.
func (w *windowCalls) RingingOver() {
	w.mu.Lock()
	stop := w.ring
	w.ring = nil
	w.mu.Unlock()
	if stop != nil {
		stop()
	}
	ui.RingingOver()
}

func (w *windowCalls) CallStarting(host string) {
	api.SetAddresses(w.self, host)
	_, _, peerAv := w.home.PersonAt(host)
	_, _, ourAv := w.home.PersonAt(w.self)
	ui.SetPortraits(peerAv, ourAv)
	w.home.Noted(host)
}

func (w *windowCalls) CallStarted(string) {}
func (w *windowCalls) CallEnded(string)   {}
