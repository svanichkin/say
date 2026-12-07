package ui

import (
	"image"
	"sync"

	"github.com/svanichkin/say/core/menu"
	"github.com/svanichkin/say/look"
)

// The people in the call, for a pane with no video: the snow with their
// picture on it (look.Portrait), the peer's on its pane, ours on ours.
var portraits struct {
	sync.Mutex
	peer, self *menu.Avatar // nil: none known (a figure's outline)
	kept       [2]portrait  // loaded, the peer's and ours
}

type portrait struct {
	a    *menu.Avatar
	side int
	img  image.Image
}

// SetPortraits are the people in the call about to begin: the peer's card's
// picture and ours (nil: none, a figure's outline is drawn).
func SetPortraits(peer, self *menu.Avatar) {
	portraits.Lock()
	portraits.peer, portraits.self = peer, self
	portraits.kept = [2]portrait{}
	portraits.Unlock()
}

// portraitOf is the peer's picture (peer) or ours for a pane's picture
// w x h, loaded once a size (nil: none).
func portraitOf(peer bool, w, h int) image.Image {
	side := look.PortraitSide(w, h)
	portraits.Lock()
	defer portraits.Unlock()
	i, a := 1, portraits.self
	if peer {
		i, a = 0, portraits.peer
	}
	if k := portraits.kept[i]; k.a == a && k.side == side && a != nil {
		return k.img
	}
	img := menu.Photo(a, side, side)
	portraits.kept[i] = portrait{a: a, side: side, img: img}
	return img
}
