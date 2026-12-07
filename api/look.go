package api

import (
	"github.com/svanichkin/say/core/menu"
	"github.com/svanichkin/say/look"
)

// MenuColours are the colours Say's menus are drawn in: frame, the frames
// of the windows without video (the chat's accent); text, the items on it
// (the colour furthest from it); green and red, the marks' (✓ and ● online,
// x and ● offline, − deleting); close, the x item's (it closes, hangs up).
func MenuColours() (frame, text, green, red, close [3]int) {
	frame = look.ChatAccent()
	return frame, look.BrickColour(frame), menu.Green, menu.Red, menu.Orange
}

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
