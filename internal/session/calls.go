// Package session keeps desktop and terminal state independent of the renderer.
package session

import (
	"sync"
	"sync/atomic"
)

type Phase uint8

const (
	Idle Phase = iota
	Dialing
	Ringing
	Answering
	Connecting
	Connected
	Rejected
	Ended
)

type Call struct {
	Phase     Phase
	Who, Host string
	Number    uint64 // local generation, including repeated calls to the same host
}

type Calls struct {
	mu                    sync.Mutex
	call                  Call
	draft                 Draft
	requesting, hangingUp bool
	dialing               bool
	ringing               bool
	stopRing              func()
}

// Existing menu and screen callbacks are process-wide, like api.ListenOn.
// Bind only for the lifetime of the owning app.Session.
var current atomic.Pointer[Calls]

func Bind(c *Calls) func() {
	current.Store(c)
	return func() { current.CompareAndSwap(c, nil) }
}
func Current() *Calls { return current.Load() }

func (c *Calls) Snapshot() Call {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.call
}

func (c *Calls) begin(phase Phase, who, host string) {
	c.hangingUp = false
	c.call = Call{Phase: phase, Who: who, Host: host, Number: c.call.Number + 1}
	c.draft = Draft{}
}

func (c *Calls) Dial() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dialing = true
	c.begin(Dialing, "", "")
}

func (c *Calls) DialDone() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dialing = false
	if c.call.Phase == Dialing {
		c.call.Phase = Ended
	}
}

func (c *Calls) Incoming(who, host string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ringing {
		return false
	}
	c.begin(Ringing, who, host)
	c.ringing = true
	return true
}

func (c *Calls) Answer(yes bool) bool {
	c.mu.Lock()
	if !c.ringing || c.call.Phase != Ringing || c.hangingUp {
		c.mu.Unlock()
		return false
	}
	c.call.Phase = Rejected
	if yes {
		c.call.Phase = Answering
	}
	stop := c.stopRing
	c.stopRing = nil
	c.mu.Unlock()
	if stop != nil {
		stop()
	}
	return true
}

func (c *Calls) RingingOver() bool {
	c.mu.Lock()
	if !c.ringing {
		c.mu.Unlock()
		return false
	}
	c.ringing = false
	if c.call.Phase == Ringing {
		c.call.Phase = Ended
	}
	stop := c.stopRing
	c.stopRing = nil
	c.mu.Unlock()
	if stop != nil {
		stop()
	}
	return true
}

// Starting is also delivered for calls initiated outside the menu.
func (c *Calls) Starting(host string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch c.call.Phase {
	case Dialing:
	case Answering, Ringing, Connecting, Connected:
		if c.call.Host != host {
			c.begin(Connecting, "", host)
		} else if c.call.Phase == Connected {
			return
		}
	default:
		c.begin(Connecting, "", host)
	}
	c.call.Host, c.call.Phase = host, Connecting
}

func (c *Calls) Started(host string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.call.Phase != Connecting || c.call.Host != host {
		return false
	}
	c.call.Phase = Connected
	return true
}

func (c *Calls) End(host string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.call.Host != host || (c.call.Phase != Connected && c.call.Phase != Connecting) {
		return false
	}
	c.call.Phase = Ended
	if c.dialing && !c.hangingUp {
		c.call.Phase = Dialing
	}
	c.draft = Draft{}
	return true
}

// Draft is copied by value. A completed send must not erase later typing.
type Draft struct {
	Text     string
	revision uint64
	number   uint64
}

func (c *Calls) Draft() Draft {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.draft
}
func (c *Calls) Edit(change func(string) string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.draft = Draft{Text: change(c.draft.Text), revision: c.draft.revision + 1, number: c.call.Number}
}
func (c *Calls) Sent(d Draft) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.draft == d {
		c.draft.Text = ""
		c.draft.revision++
	}
}

// RequestDial reserves the interval before api reports Dialing synchronously.
// An unavailable destination may produce no event at all.
func (c *Calls) RequestDial(start func()) {
	c.mu.Lock()
	if c.requesting || c.call.Phase != Idle && c.call.Phase != Ended && c.call.Phase != Rejected {
		c.mu.Unlock()
		return
	}
	c.requesting = true
	c.mu.Unlock()
	defer func() { c.mu.Lock(); c.requesting = false; c.mu.Unlock() }()
	start()
}

// RequestHangUp leaves the phase intact until the core confirms the end.
func (c *Calls) RequestHangUp() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch c.call.Phase {
	case Dialing, Answering, Connecting, Connected, Ringing:
		if !c.hangingUp {
			c.hangingUp = true
			return true
		}
	}
	return false
}

// PlayRing installs the stop callback only if this is still the same
// incoming call. The sound device may finish opening after the user answers.
func (c *Calls) PlayRing(play func() func()) {
	c.mu.Lock()
	if !c.ringing || c.call.Phase != Ringing {
		c.mu.Unlock()
		return
	}
	number := c.call.Number
	c.mu.Unlock()
	stop := play()
	c.mu.Lock()
	if c.call.Number == number && c.ringing && c.call.Phase == Ringing && c.stopRing == nil {
		c.stopRing = stop
		stop = nil
	}
	c.mu.Unlock()
	if stop != nil {
		stop()
	}
}
