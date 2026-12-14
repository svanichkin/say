package menus

import (
	"encoding/json"
	"sync"
	"sync/atomic"

	"github.com/svanichkin/say/internal/actions"
	"github.com/svanichkin/saycore/api"
)

// Sounds is what the caller hears of a call made, played by the app (its
// own sounds, or none): this package only says when, from the call's steps
// the core tells (api.Dialing).
type Sounds interface {
	// RingBack: on, the call is being dialled; off, answered or over. Once
	// on, always off in the end.
	RingBack(on bool)
	// NotTaken: the call ended untaken (busy, declined, unanswered).
	NotTaken()
}

var callSounds atomic.Pointer[Sounds]

// SetSounds gives what is heard of a call made to s (nil: silence).
func SetSounds(s Sounds) {
	if s == nil {
		callSounds.Store(nil)
		return
	}
	callSounds.Store(&s)
}

// ringer is the ring the caller hears: start begins it (once), end stops
// it for good; either may come from another goroutine, end before start.
type ringer struct {
	mu   sync.Mutex
	on   Sounds // who rings (nil: no one)
	done bool
}

func (r *ringer) start() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s := callSounds.Load(); s != nil && !r.done && r.on == nil {
		r.on = *s
		r.on.RingBack(true)
	}
}

func (r *ringer) end() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.done = true
	if r.on != nil {
		r.on.RingBack(false)
		r.on = nil
	}
}

// The ring of the call being dialled. A call from the menu rings from the
// first moment of «Вызов» to the answer, or the end; one redialled by the
// command line (Redial) rings each try's own, from the ring there to
// whatever comes next.
var ring struct {
	sync.Mutex
	redial bool    // the call being dialled is Redial's
	r      *ringer // the ring now (nil: none)
}

// ringDialing: a call begins to be dialled.
func ringDialing() {
	ring.Lock()
	defer ring.Unlock()
	if ring.r != nil {
		ring.r.end()
	}
	ring.r = &ringer{}
	if !ring.redial {
		ring.r.start()
	}
}

// ringStep follows the dialling to its step now (api.Dialing).
func ringStep() {
	js, _ := api.Dialing()
	var d api.Dial
	if js == "" || json.Unmarshal([]byte(js), &d) != nil {
		return
	}
	ring.Lock()
	defer ring.Unlock()
	switch {
	case !ring.redial:
		if d.Step == api.DialConnected && ring.r != nil {
			ring.r.end() // answered: the call's sound
		}
	case d.Step == api.DialCalling: // a try begins
		if ring.r != nil {
			ring.r.end()
		}
		ring.r = &ringer{}
	case ring.r == nil:
	case d.Step == api.DialRinging:
		ring.r.start() // it rings there
	default:
		ring.r.end()
	}
}

// ringOver: the call being dialled is over (err: how, api.NotTaken).
func ringOver(err error) {
	ring.Lock()
	if ring.r != nil {
		ring.r.end()
		ring.r = nil
	}
	ring.redial = false
	ring.Unlock()
	if api.NotTaken(err) { // busy, declined, unanswered: heard, home at once
		if s := callSounds.Load(); s != nil {
			(*s).NotTaken()
		}
	}
}

// Redial calls host by Say's command line: dialled again while the line
// drops, until hung up (api.HangUp); each try rings its own.
func Redial(host string, port int) error {
	var err error
	actions.Current().Dial(func() {
		ring.Lock()
		ring.redial = true
		ring.Unlock()
		err = api.Redial(host, port)
	})
	if err != nil {
		ring.Lock()
		ring.redial = false
		ring.Unlock()
	}
	return err
}
