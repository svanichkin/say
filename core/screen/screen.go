// Package screen is what the core asks of whatever shows a call (Say's
// window or terminal, a phone's app): how it draws video, the size of our
// own pane, the frames to show, and an incoming call to put to the user.
// The screen sets itself (Set) before calls begin; with none, calls go on
// unseen (frames dropped, a call not answered). No screen is imported here.
package screen

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/svanichkin/say/codec"
)

// FreezeAfter: a view no new frame came to for so long has lost its
// picture (the camera off, the video lost): a screen shows its no signal,
// not the last frame frozen.
const FreezeAfter = 1200 * time.Millisecond

// Screen shows a call.
type Screen interface {
	// Pixels: video is drawn in pixels (a window, a phone), not in a
	// terminal's cells: the smooth video's own picture, and the noise of a
	// lost picture as a TV's snow.
	Pixels() bool
	// Mono: only brightness is shown (a colour filter): no colour is sent
	// to us, nor made for our own pane.
	Mono() bool
	// SelfSlot is our own pane's size in cells (4x8 pixels each); false:
	// none shown now.
	SelfSlot() (cols, rows int, ok bool)
	// SetLocal and SetRemote show our frame and the peer's; true: the
	// screen wants to be drawn again (Redraw).
	SetLocal(f *codec.TextFrame) bool
	SetRemote(f *codec.TextFrame) bool
	// ClearFrames forgets both: the call is over.
	ClearFrames()
	// ClearLocal forgets ours: our camera turned off.
	ClearLocal()
	// Redraw asks the screen to draw again.
	Redraw()
	// Start readies the screen's drawing for a call's video (once is enough).
	Start(ctx context.Context)
	// Ringing puts an incoming call from who to the user: peerGhost, the
	// caller is in ghost mode; ghostFirst, ghost mode offered first. answer
	// gives the user's choice; RingingOver ends the ringing.
	Ringing(who string, peerGhost, ghostFirst bool, answer func(yes, ghost bool))
	RingingOver()
}

// none is no screen: nothing shown.
type none struct{}

func (none) Pixels() bool                                      { return false }
func (none) Mono() bool                                        { return false }
func (none) SelfSlot() (int, int, bool)                        { return 0, 0, false }
func (none) SetLocal(*codec.TextFrame) bool                    { return false }
func (none) SetRemote(*codec.TextFrame) bool                   { return false }
func (none) ClearFrames()                                      {}
func (none) ClearLocal()                                       {}
func (none) Redraw()                                           {}
func (none) Start(context.Context)                             {}
func (none) Ringing(string, bool, bool, func(yes, ghost bool)) {}
func (none) RingingOver()                                      {}

var current atomic.Pointer[Screen]

// Set makes s the screen calls are shown on.
func Set(s Screen) {
	if s == nil {
		s = none{}
	}
	current.Store(&s)
}

// Get is the screen calls are shown on (none set: one that shows nothing).
func Get() Screen {
	if s := current.Load(); s != nil {
		return *s
	}
	return none{}
}
