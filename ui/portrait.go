package ui

import (
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/photo"
	"image"
	"sync"

	"github.com/svanichkin/saycore/api"
)

// The people in the call, for a pane with no video: the snow with their
// picture on it (drawPortrait), the peer's on its pane, ours on ours.
var portraits struct {
	sync.Mutex
	peer, self *api.Avatar // nil: none known (a figure's outline)
	kept       [2]portrait // loaded, the peer's and ours
}

type portrait struct {
	a    *api.Avatar
	w, h int
	img  image.Image
}

// SetPortraits are the people in the call about to begin: the peer's card's
// picture and ours (nil: none, a figure's outline is drawn).
func SetPortraits(peer, self *api.Avatar) {
	portraits.Lock()
	portraits.peer, portraits.self = peer, self
	portraits.kept = [2]portrait{}
	portraits.Unlock()
}

// faceAt is how the person on a pane is shown: the peer (their own look, on
// their card), or us.
func faceAt(peer bool) look.Face {
	portraits.Lock()
	a := portraits.peer
	portraits.Unlock()
	if !peer || a == nil {
		return look.FaceNow()
	}
	return look.FaceOf(a.UID)
}

// portraitOf is the peer's picture (peer) or ours for a pane's picture
// w x h, loaded once a size (nil: none).
func portraitOf(peer bool, w, h int) image.Image {
	pw, ph := portraitSize(faceAt(peer), w, h)
	portraits.Lock()
	defer portraits.Unlock()
	i, a := 1, portraits.self
	if peer {
		i, a = 0, portraits.peer
	}
	if k := portraits.kept[i]; k.a == a && k.w == pw && k.h == ph && a != nil {
		return k.img
	}
	img := photo.Of(a, pw, ph)
	portraits.kept[i] = portrait{a: a, w: pw, h: ph, img: img}
	return img
}
