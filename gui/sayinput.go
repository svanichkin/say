package gui

import (
	"github.com/svanichkin/say/look"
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
		Hidden: ui.SetWindowHidden, Resized: ui.RequestRedraw, Detail: ui.StepVideoDetail, Typed: ui.TypedAt, Menu: ui.MenuTakesKeys, Tap: ui.TapMenu, Rows: ui.CallRows, Covered: ui.SetCovered, Screens: ui.SetWindow,
		Frame: ui.PixelFrame, Photo: ui.PixelPhoto, FrameRGB: ui.FrameRGB, FrameRGBRow: ui.FrameRGBRow, FrameY: ui.FrameY,
		Self: look.Self, Peer: look.Peer, Chat: look.Chat, Brick: look.Brick, Mono: ui.AccentMono, Seeds: look.Seeds, Latency: api.PeerLatency,
	}
}
