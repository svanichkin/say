package gui

import (
	"github.com/svanichkin/say/ui"
	"github.com/svanichkin/saycore/api"
)

// SayInput is the window connected to Say: what the user does to say/ui,
// the video, the colours and the ping from say/ui and the core (api). One
// for every window of Say's (a computer's, a phone's, a tablet's); the
// place it keeps (Place) is the caller's.
func SayInput() Input {
	return Input{
		Key: ui.KeyInput, Paste: ui.PasteInput, Click: ui.ClickAt, Hover: ui.HoverAt, Interrupt: ui.Interrupt, Closed: ui.WindowClosed,
		Resized: ui.RequestRedraw, Detail: ui.StepVideoDetail, Typed: ui.TypedAt, Rows: ui.CallRows, Screens: ui.SetWindow,
		Frame: ui.PixelFrame, Photo: ui.PixelPhoto, FrameRGB: ui.FrameRGB, FrameRGBRow: ui.FrameRGBRow, FrameY: ui.FrameY,
		Self: api.SelfColour, Peer: api.PeerColour, Chat: api.ChatColour, Brick: api.BrickColour, Mono: ui.AccentMono, Seeds: api.FrameSeeds, Latency: api.PeerLatency,
	}
}
