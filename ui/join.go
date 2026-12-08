package ui

import (
	"sync"
	"time"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/saycore/api"
)

// Say's first screen: its node coming into the network (model.Joining), in
// the status's frame, until it has peers and has found the network: then
// the menu. Enter, a click or a tap goes there at once; with no network it
// comes by itself after joinWait (the contacts and the settings are of use
// without one). A call is over it, coming in or made.

// joinWait is how long the menu waits for the network: more than it takes
// to come in from a start.
const joinWait = 15 * time.Second

var joining struct {
	sync.Mutex
	done chan struct{} // closed when it is over; nil: not joining
	text string
}

// Join shows Say's node coming into the network, as Say starts.
func Join() {
	done := make(chan struct{})
	joining.Lock()
	if joining.done != nil {
		joining.Unlock()
		return
	}
	joining.done, joining.text = done, model.Joining("", &api.Net{})
	joining.Unlock()
	RequestRedraw()
	go func() { // apart from asking, which waits while the node starts
		select {
		case <-done:
		case <-time.After(joinWait):
			JoinOver()
		}
	}()
	go func() {
		for {
			n := api.Network()
			if n.Found() {
				JoinOver()
				return
			}
			setJoinText(model.Joining(api.Address(), n))
			select {
			case <-done:
				return
			case <-time.After(50 * time.Millisecond):
			}
		}
	}()
}

func setJoinText(text string) {
	joining.Lock()
	changed := joining.text != text
	joining.text = text
	joining.Unlock()
	if changed {
		RequestRedraw()
	}
}

// JoinOver ends it: the menu, or what is to be seen instead (a call made
// from the command line, why Say cannot go on).
func JoinOver() {
	joining.Lock()
	done := joining.done
	joining.done = nil
	joining.Unlock()
	if done != nil {
		close(done)
		RequestRedraw()
	}
}

// joinShown is the text while the joining is what the screen shows.
func joinShown() (text string, ok bool) {
	joining.Lock()
	text, ok = joining.text, joining.done != nil
	joining.Unlock()
	return text, ok && !api.ChatConnected() && !ringingOn() && !dialing()
}
