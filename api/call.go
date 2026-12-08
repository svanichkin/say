package api

import (
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/svanichkin/say/contacts"
	"github.com/svanichkin/say/core"
	"github.com/svanichkin/say/core/callmenu"
	"github.com/svanichkin/say/core/screen"
	"github.com/svanichkin/say/logs"
	"github.com/svanichkin/say/network"
	"github.com/svanichkin/say/network/tcp"
	"github.com/svanichkin/say/network/udp"
)

// Events is what the app hears of calls (a phone's CallKit or call screen,
// Say's window or terminal): methods of an object the app gives to Listen
// (or ListenOn).
type Events interface {
	// Ringing: a call from who (its name in the address book, else the one
	// it gives) at host rings, video or voice only; peerGhost, the caller is
	// in ghost mode; ghostFirst, answering in it is offered first (the
	// caller's, or the choice made last with host). Answer answers it.
	Ringing(who, host string, video, peerGhost, ghostFirst bool)
	// RingingOver: the ringing ended (answered, declined, or the caller
	// hung up).
	RingingOver()
	// CallStarting: a call with host is about to begin (its media not yet
	// running): the screen readies what it shows of host.
	CallStarting(host string)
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
	early   *choice               // an answer given before the call came
	earlyAt time.Time
	calls   *core.Calls // taking calls (Listen, ListenOn), nil before
)

// choice is an answer to a call: take it (yes), in ghost mode (ghost).
type choice struct{ yes, ghost bool }

// Listen takes calls on Say's port (7777) of a phone, telling ev of them:
// the node must be started (Start). Once; later calls only change ev.
func Listen(ev Events) error {
	callMu.Lock()
	taking := calls != nil
	if taking {
		events = ev
	}
	callMu.Unlock()
	if taking {
		return nil
	}
	screen.Set(phone{}) // the phone's app shows the calls (SetVideo)
	if err := ListenOn(ev, contacts.DefaultPort); err != nil {
		stopCalls()
		return err
	}
	return nil
}

// ErrCallsOutOnly: the port is taken (another Say on the machine): calls
// are made, none taken.
var ErrCallsOutOnly = errors.New("say: not taking calls")

// ListenOn takes calls on port, telling ev of them, as Listen does for a
// phone: Say's window or terminal, the node started (Start), the screen set
// (SetScreen; the peer's video asked for at its View, in pixels if it draws
// them). Calls are made through it too; a port taken gives
// ErrCallsOutOnly, for calls out only.
func ListenOn(ev Events, port int) error {
	t, err := transport()
	if err != nil {
		return err
	}
	s := configured()
	sc := screen.Get()
	tcp.SetPixelVideo(s.VideoCodec != "say" && sc.Pixels())
	tcp.SetLocalMonoView(sc.Mono())
	tcp.SetOnPeerPixels(udp.SetPeerPixels)
	callMu.Lock()
	events = ev
	callMu.Unlock()
	callmenu.SetHangup(HangUp) // the call views' menu: x hangs up
	// Say's calls (package core): the media, the call's links and ghost
	// state; the app hears when the sound runs and when it ends.
	c, err := core.NewCalls(t, port, viewSync(), core.MediaHooks{
		Before: func(peerHost string) {
			if a, err := app(); err == nil {
				a.Noted(peerHost) // the person's device reached last
			}
			if ev := currentEvents(); ev != nil {
				ev.CallStarting(peerHost)
			}
		},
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
	callMu.Lock()
	calls = c
	callMu.Unlock()
	if addr := t.LocalAddr(); addr != "" {
		logs.LogV("[p2p] UDP bound on %s", network.PrettyAddr(addr, port))
	} else if a := c.LocalAddr(); a != nil {
		logs.LogV("[p2p] UDP bound on %s", a.String())
	}
	if err := c.Serve(port, nameOf, ring); err != nil {
		return fmt.Errorf("%w: %w", ErrCallsOutOnly, err)
	}
	return nil
}

// Answer answers the ringing call (yes: take it, in ghost mode or not; no:
// decline). Given before the call came (the phone woken, CallKit answered
// at once), it waits for the call a minute.
func Answer(yes, ghost bool) {
	callMu.Lock()
	a := answer
	if a == nil {
		early, earlyAt = &choice{yes, ghost}, time.Now()
	}
	callMu.Unlock()
	if a != nil {
		a(yes, ghost)
	}
}

// takingCalls are the calls ListenOn made (nil: none yet).
func takingCalls() *core.Calls {
	callMu.Lock()
	defer callMu.Unlock()
	return calls
}

// HangUp ends the call (or its ringing, or a call being dialled from the
// menu); an early answer is forgotten.
func HangUp() {
	menuMu.Lock()
	m := menuApp
	menuMu.Unlock()
	if m != nil {
		m.CancelDial()
	}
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
func ring(who, host string, peerGhost, ghostFirst, peerVoice bool, reply func(yes, ghost bool)) func() {
	notePeer(host)
	callMu.Lock()
	ev := events
	var pre *choice
	if early != nil && time.Since(earlyAt) < earlyFor {
		pre = early
	}
	early = nil
	if pre == nil {
		answer = reply
	}
	callMu.Unlock()
	if pre != nil {
		log.Printf("[api] call from %s answered before it came: %v", host, pre.yes)
		reply(pre.yes, pre.ghost)
		return func() {}
	}
	if ev != nil {
		ev.Ringing(who, host, !peerVoice, peerGhost, ghostFirst)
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
	if calls != nil {
		calls.Close()
		calls = nil
	}
}

// PeerAddr is an address as shown and as typed: bracketed with the port
// when the port is not Say's.
func PeerAddr(host string, port int) string { return core.PeerAddr(host, port) }
