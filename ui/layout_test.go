package ui

import (
	"testing"
	"time"

	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/saycore/api"
)

// The frames, in lines and in kitty's image, go round the layout's places,
// the chat's as the views'; a click finds the view it is on, side by side
// and one under the other.
func TestFramesAndClicksByTheLayout(t *testing.T) {
	setTermHUD(true)
	defer setTermHUD(false)
	defer setGraphics(false)
	api.DemoCall(true)
	defer func() {
		api.DemoCall(false)
		updateIdlePatternSlot(localFrameType, false, time.Now())
		updateIdlePatternSlot(remoteFrameType, false, time.Now())
		updateNoiseAnimation(false)
	}()
	for _, size := range [][2]int{{82, 50}, {50, 70}} {
		cols, rows := size[0], size[1]
		setTermHUD(true) // the lines' margins again, after the image's
		p, ok := callPlaces(cols, rows)
		if !ok || p.Stacked != (cols == 50) {
			t.Fatalf("%dx%d: %+v", cols, rows, p)
		}
		setGraphics(false)
		cv := newCanvas(cols, rows)
		renderChatScreen(cv, cols, rows)
		for _, in := range []hud.Rect{p.Self, p.Peer, p.Chat} {
			for _, at := range [][2]int{{in.Row - 1, in.Col - 1}, {in.Row - 1, in.Col + in.Cols}, {in.Row + in.Rows, in.Col - 1}, {in.Row + in.Rows, in.Col + in.Cols}} {
				switch cv.g.Cells[(at[0]-1)*cols+at[1]-1].Text {
				case "╭", "╮", "╯", "╰", "┌", "┐", "┘", "└":
				default:
					t.Errorf("%dx%d: no corner at %v round %+v", cols, rows, at, in)
				}
			}
		}
		setGraphics(true)
		p, _ = callPlaces(cols, rows)
		renderChatScreen(newCanvas(cols, rows), cols, rows)
		for i, in := range []hud.Rect{p.Self, p.Peer, p.Chat} {
			in.Row, in.Col = in.Row-1, in.Col-1 // the scene counts from 0
			if got := gfxScene.Panes[i].Rect; got != in {
				t.Errorf("%dx%d: the image frames %+v, want %+v", cols, rows, got, in)
			}
		}
		setTermSize(cols, rows)
		mid := func(r hud.Rect) viewportID { return viewportForPoint(r.Col+r.Cols/2, r.Row+r.Rows/2) }
		if mid(p.Self) != viewportSelf || mid(p.Peer) != viewportPeer || mid(p.Chat) != viewportNone {
			t.Errorf("%dx%d: clicks on the views, the chat: %v %v %v", cols, rows, mid(p.Self), mid(p.Peer), mid(p.Chat))
		}
	}
}

// In kitty's image the chat's frame, whatever its style, keeps off the
// captions' row: its plates stick out over its line.
func TestImageFrameKeepsOffTheCaptions(t *testing.T) {
	setTermHUD(true)
	setGraphics(true)
	defer setTermHUD(false)
	defer setGraphics(false)
	for _, size := range [][2]int{{82, 50}, {50, 72}} {
		p, ok := callPlaces(size[0], size[1])
		if !ok {
			t.Fatalf("%v: no layout", size)
		}
		gr := hud.Grid{CW: 10, CH: 20}
		for seed := uint64(1); seed <= 60; seed++ {
			in := p.Chat
			in.Row, in.Col = in.Row-1, in.Col-1
			img := hud.Render(hud.Scene{Panes: []hud.Pane{{Rect: in, Chat: true, Content: true, Colour: rgba([3]int{255, 0, 0}), Seed: seed}}}, gr, size[0]*gr.CW, size[1]*gr.CH)
			bottom := p.Captions[1].Row * gr.CH // the first pixels' row under the captions
			for x := range size[0] * gr.CW {
				if a := img.RGBAAt(x, bottom-1).A; a > 128 { // the glow may reach it
					t.Fatalf("%v, seed %d: the chat's frame is over the captions at %d (%d)", size, seed, x, a)
				}
			}
		}
	}
}
