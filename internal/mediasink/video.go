// Package mediasink routes video independently of the menu and call commands.
package mediasink

import (
	"sync"

	"github.com/svanichkin/saycore/api"
)

type sample struct {
	w, h   int
	pixels []byte // api.Video transfers ownership of the slice
	gone   bool
}

// Each direction retains at most the current delivery and one newer sample.
// A lost signal replaces any frame still waiting to be shown.
type lane struct {
	mu            sync.Mutex
	pending       sample
	ready, closed bool
	wake          chan struct{}
	done          chan struct{}
}

func newLane(show func(sample)) *lane {
	q := &lane{wake: make(chan struct{}, 1), done: make(chan struct{})}
	go func() {
		defer close(q.done)
		for range q.wake {
			q.mu.Lock()
			f, ready := q.pending, q.ready
			q.pending, q.ready = sample{}, false
			q.mu.Unlock()
			if ready {
				show(f)
			}
		}
	}()
	return q
}

func (q *lane) put(f sample) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return
	}
	q.pending, q.ready = f, true
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (q *lane) close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.closed {
		q.closed = true
		q.pending, q.ready = sample{}, false
		close(q.wake)
	}
}

type video struct{ peer, self *lane }

func route(v api.Video) *video {
	makeLane := func(peer bool, deliver func(int, int, []byte)) *lane {
		return newLane(func(f sample) {
			if f.gone {
				v.Gone(peer)
				return
			}
			deliver(f.w, f.h, f.pixels)
		})
	}
	return &video{peer: makeLane(true, v.Frame), self: makeLane(false, v.Self)}
}
func (v *video) Frame(w, h int, p []byte) { v.peer.put(sample{w: w, h: h, pixels: p}) }
func (v *video) Self(w, h int, p []byte)  { v.self.put(sample{w: w, h: h, pixels: p}) }
func (v *video) Gone(peer bool) {
	if peer {
		v.peer.put(sample{gone: true})
	} else {
		v.self.put(sample{gone: true})
	}
}
func (v *video) close() { v.peer.close(); v.self.close() }

var active struct {
	sync.Mutex
	v *video
}

// SetVideo is the only owner of the call subscription. Preview subscriptions
// have their own lifetime. A detached receiver cannot enqueue new work.
func SetVideo(sink api.Video) {
	active.Lock()
	defer active.Unlock()
	if active.v != nil {
		active.v.close()
		active.v = nil
	}
	if sink == nil {
		api.SetVideo(nil)
		return
	}
	active.v = route(sink)
	api.SetVideo(active.v)
}
