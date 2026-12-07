package api

import (
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/svanichkin/say/contacts"
	"github.com/svanichkin/say/core"
	"github.com/svanichkin/say/core/callmenu"
	"github.com/svanichkin/say/core/callstate"
	"github.com/svanichkin/say/network/tcp"
	"github.com/svanichkin/say/network/udp"
)

// Events is what the app hears of calls (its CallKit or call screen):
// methods of an object the app gives to Listen.
type Events interface {
	// Ringing: a call from who (a name, or the caller's address) at host
	// rings, video or voice only; Answer answers it.
	Ringing(who, host string, video bool)
	// RingingOver: the ringing ended (answered, declined, or the caller
	// hung up).
	RingingOver()
	// CallStarted: the call's sound runs.
	CallStarted(host string)
	// CallEnded: the call is over, whoever ended it.
	CallEnded(host string)
}

// Version is the core's build (say's commit, set by mobile's Makefile),
// told to the peer in the handshake.
var Version = "mobile"

// earlyFor: an answer given before the call came (a woken phone's user
// answers CallKit's call at once, while the caller's call is still on its
// way) waits for it so long.
const earlyFor = time.Minute

var (
	callMu  sync.Mutex
	events  Events
	answer  func(yes, ghost bool) // the ringing call's, nil when none rings
	early   *bool                 // an answer given before the call came
	earlyAt time.Time
	calls   *core.Calls // taking calls (Listen), nil before
)

// Listen takes calls on Say's port (7777), telling ev of them: the node must
// be started (Start). Once; later calls only change ev.
func Listen(ev Events) error {
	t, err := transport()
	if err != nil {
		return err
	}
	callMu.Lock()
	defer callMu.Unlock()
	events = ev
	callmenu.SetHangup(HangUp) // the call views' menu: x hangs up
	if calls != nil {
		return nil
	}
	tcp.SetRingHook(ring)
	setupMedia()
	tcp.SetLocalInfo(Version, "amrnb")
	tcp.SetPixelVideo(true)
	tcp.SetOnPeerPixels(udp.SetPeerPixels)
	// The size we show the peer's video at, told at each call's start; the
	// one it shows ours at comes back (OnPeer).
	size := tcp.TermSize{Cols: videoCols, Rows: videoRows}
	sizes := &tcp.TermSizeSync{
		Local:   make(chan tcp.TermSize), // never changes; without it nothing is told
		Initial: &size,
		Current: func() (tcp.TermSize, bool) { return size, true },
		OnPeer:  callstate.SetPeerView,
	}
	// Say's calls (package core): the media, the call's links and ghost
	// state; the app hears when the sound runs and when it ends.
	c, err := core.NewCalls(t, contacts.DefaultPort, sizes, core.MediaHooks{
		Started: func(peerHost string, done <-chan struct{}) {
			notePeer(peerHost)
			noteDial(nil)
			if ev := currentEvents(); ev != nil {
				ev.CallStarted(peerHost)
			}
			go func() {
				<-done
				if ev := currentEvents(); ev != nil {
					ev.CallEnded(peerHost)
				}
			}()
		},
	})
	if err != nil {
		return fmt.Errorf("say: %w", err)
	}
	if err := c.Serve(contacts.DefaultPort, nameOf); err != nil {
		c.Close()
		return fmt.Errorf("say: %w", err)
	}
	calls = c
	return nil
}

// Answer answers the ringing call (yes: take it; no: decline). Given before
// the call came (the phone woken, CallKit answered at once), it waits for
// the call a minute.
func Answer(yes bool) {
	callMu.Lock()
	a := answer
	if a == nil {
		early, earlyAt = &yes, time.Now()
	}
	callMu.Unlock()
	if a != nil {
		a(yes, false)
	}
}

// HangUp ends the call (or its ringing, or a call being dialled from the
// menu); an early answer is forgotten.
func HangUp() {
	cancelDial()
	callMu.Lock()
	a := answer
	early = nil
	callMu.Unlock()
	if a != nil {
		a(false, false)
	}
	tcp.HangUp()
}

// nameOf names a caller by its address from the address book (the menu's,
// StartMenu; "": not there, or no menu yet: the name it gives).
func nameOf(host string) string {
	menuMu.Lock()
	a := menuApp
	menuMu.Unlock()
	if a == nil {
		return ""
	}
	return a.NameOf(host)
}

// ring is tcp's RingHook: an early answer answers at once, else the app is
// told and Answer answers.
func ring(who, host string, peerGhost, peerVoice bool, reply func(yes, ghost bool)) func() {
	notePeer(host)
	callMu.Lock()
	ev := events
	var pre *bool
	if early != nil && time.Since(earlyAt) < earlyFor {
		pre = early
	}
	early = nil
	if pre == nil {
		answer = reply
	}
	callMu.Unlock()
	if pre != nil {
		log.Printf("[api] call from %s answered before it came: %v", host, *pre)
		reply(*pre, false)
		return func() {}
	}
	if ev != nil {
		ev.Ringing(who, host, !peerVoice)
	}
	return func() {
		callMu.Lock()
		answer = nil
		callMu.Unlock()
		if ev != nil {
			ev.RingingOver()
		}
	}
}

func currentEvents() Events {
	callMu.Lock()
	defer callMu.Unlock()
	return events
}

// stopCalls stops taking calls (Stop).
func stopCalls() {
	callMu.Lock()
	defer callMu.Unlock()
	tcp.SetRingHook(nil)
	if calls != nil {
		calls.Close()
		calls = nil
	}
}
