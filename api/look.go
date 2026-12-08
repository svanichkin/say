package api

import (
	"hash/fnv"
	"math/rand/v2"
	"sync/atomic"

	"github.com/svanichkin/say/core/menu"
	"github.com/svanichkin/say/core/screen"
	"github.com/svanichkin/say/look"
)

// MenuColours are the colours Say's menus are drawn in: frame, the frames
// of the windows without video (the chat's accent); text, the items on it
// (the colour furthest from it); green and red, the marks' (✓ and ● online,
// x and ● offline, − deleting); close, the x item's (it closes, hangs up).
func MenuColours() (frame, text, green, red, close [3]int) {
	frame = ChatColour()
	return frame, look.BrickColour(frame), Green, Red, Orange
}

// The marks' colours (CLAUDE.md, Интерфейс 7): green on, added, online;
// red off, deleting, offline, x with words; orange x alone (it closes,
// hangs up, cancels).
var (
	Green  = menu.Green
	Red    = menu.Red
	Orange = menu.Orange
)

// Trash is the delete's text under the line (the font's trash can), Copy
// the sign of what copies (Item.Icon "copy": two squares).
const (
	Trash = menu.Trash
	Copy  = menu.Clipboard
)

// ChatColour is the chat's accent: the frame of every window without video,
// neither ours nor the peer's.
func ChatColour() [3]int { return look.ChatAccent() }

// SelfColour is our accent: the frame of our own video.
func SelfColour() [3]int {
	self, _ := look.Accents()
	return self
}

// PeerColour is the peer's accent: the frame of their video.
func PeerColour() [3]int {
	_, peer := look.Accents()
	return peer
}

// BrickColour is the colour a menu's items are drawn in, in a frame of c
// (the colour furthest from it).
func BrickColour(c [3]int) [3]int { return look.BrickColour(c) }

// SetAddresses sets the call's two addresses, ours and the peer's ("" while
// it is unknown): the accents come from them (when the two come out the
// same, the larger address takes the next colour: both sides apply the
// same rule, so both see the same pair), and the frames' seeds
// (FrameSeeds). Every screen draws from them: the screen is asked to
// redraw (Screen.Redraw).
func SetAddresses(self, peer string) {
	look.SetAddresses(self, peer)
	// Colours tied to the addresses, but this launch's own geometry: the
	// salt is drawn once, so redraws and reconnects cannot reshuffle it.
	ha, hb := uint64(look.AddressHash(self)), uint64(look.AddressHash(peer))
	if peer == "" {
		hb = ha ^ 0x9e3779b9
	}
	seeds.Store(&[3]uint64{frameSeed(ha | 1<<32), frameSeed(hb | 1<<32), frameSeed((ha ^ hb) | 2<<32)})
	screen.Get().Redraw()
}

// FrameSeeds are the seeds the call's frames are made from (hud.StyleOf):
// our view's, the peer's and the chat's, as SetAddresses made them.
func FrameSeeds() (self, peer, chat uint64) {
	s := seeds.Load()
	if s == nil {
		return 1, 2, 3
	}
	return s[0], s[1], s[2]
}

var (
	seeds           atomic.Pointer[[3]uint64]
	frameLaunchSalt = rand.Uint64()
)

// MenuSeed is the seed of a menu column's frame: where it is in the menu
// (the keys chosen on the way to it), salted for the launch as the call's
// frames are. Every look draws a column's frame from it.
func MenuSeed(path []string) uint64 {
	h := fnv.New64a()
	for _, k := range path {
		h.Write([]byte(k))
		h.Write([]byte{0})
	}
	return frameSeed(h.Sum64() ^ 3<<32)
}

// SteadyFrames makes the frames the same from run to run (the
// documentation's screenshots): they come from the addresses and a salt
// drawn at each start.
func SteadyFrames() { frameLaunchSalt = 1 }

func frameSeed(identity uint64) uint64 {
	x := identity + frameLaunchSalt
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}
