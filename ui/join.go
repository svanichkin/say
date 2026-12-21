package ui

import (
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/saycore/api"
)

// Say's first screen: its node coming into the network (model.StartJoin,
// the same in every look), in the status's frame, until it has peers and
// has found the network: then the menu. Enter, a click or a tap goes there
// at once; with no network it comes by itself after model.JoinWait (the
// contacts and the settings are of use without one). A call is over it,
// coming in or made.

// Join shows Say's node coming into the network, as Say starts.
func Join() { model.StartJoin(RequestRedraw) }

// JoinOver ends it: the menu, or what is to be seen instead (a call made
// from the command line, why Say cannot go on).
func JoinOver() { model.JoinOver() }

// joinShown is the text while the joining is what the screen shows (the
// first start's steps over it: model.JoinShown).
func joinShown() (text string, ok bool) {
	j, on := model.JoinShown()
	if !on || api.ChatConnected() || ringingOn() || dialing() {
		return "", false
	}
	return model.JoinText(j), true
}
