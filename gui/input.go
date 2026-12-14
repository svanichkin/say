package gui

import (
	"github.com/svanichkin/say/cells"
	"image"
	"time"

	"github.com/svanichkin/saycore/codec"
)

// Input connects the window to the interface: what the user does goes out,
// the frames of the video panes, the colours and the ping come in.
type Input struct {
	Pump      func()                  // apply a pending screen on the game thread
	Key       func(r rune)            // a typed character; '\r' Enter, 0x7f Backspace
	Paste     func(s string)          // pasted text
	Click     func(col, row int)      // a click on a cell (1-based)
	Hover     func(col, row int)      // the pointer moved to a cell (1-based; 0, 0: out of the window)
	Interrupt func()                  // Ctrl+C or the window closed
	Closed    func()                  // the window's close button (the window hides): a call ends
	Hidden    func(bool)              // pause the desktop renderer while off screen
	Resized   func()                  // the screen changed size or font: redraw
	Detail    func(delta int)         // Cmd+ / Cmd-: add or remove one detail step
	Typed     func(col, row int) bool // the cell is on a line typed in (the chat's): a phone's keyboard comes up there
	// Menu: a menu takes the keys. A finger's swipes are the arrows then, and
	// its tap, anywhere, is on the chosen item: Tap (typing: the keyboard is
	// up; it reports whether it is to come up).
	Menu func() bool
	Tap  func(typing bool) (keyboard bool)
	// Rows is how many rows the screen has when shown rows of it fit the
	// view, cols wide (more: a phone's call, its chat under the views,
	// scrolled to); nil: shown.
	Rows func(cols, shown int) int
	// Covered is told how many rows at the top the system covers (a phone's
	// clock and camera): nothing is to be there.
	Covered func(rows int)
	// Screens is where the window is given each screen drawn (its Set).
	Screens func(show func(*cells.Grid))

	Frame    func(id uint64) *codec.TextFrame       // the frame a pane mark names
	Photo    func(key string, w, h int) image.Image // an avatar's picture, w x h (nil: its initials)
	FrameRGB func(y, cb, cr byte) (r, g, b byte)    // a frame colour as shown
	// FrameRGBRow is FrameRGB over a row of pixels into RGBA (nil: by
	// FrameRGB, a pixel a call).
	FrameRGBRow func(dst, y, cb, cr []byte)
	FrameY      func(y byte) byte // display gamma for monochrome video

	Self    func() [3]int                    // our accent colour
	Peer    func() [3]int                    // the peer's accent colour
	Chat    func() [3]int                    // the chat frame's colour
	Brick   func(frame [3]int) [3]int        // the bricks' colour on a frame of that colour
	Mono    func() bool                      // -bw: each pane in its owner's colour
	Seeds   func() (self, peer, chat uint64) // the frames' seeds
	Latency func() time.Duration             // the round trip to the peer (0: unknown)

	Away  bool   // it starts off the screen (macOS: the system look shows its own window)
	Place string // the file keeping the window's place and size ("": none)
}
