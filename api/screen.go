package api

import (
	"github.com/svanichkin/say/core/callstate"
	"github.com/svanichkin/say/core/screen"
	"github.com/svanichkin/say/network/tcp"
)

// Screen is a screen calls are shown on (Say's window, a terminal): the
// frames of both views as the call's video gives them (in a terminal's
// cells, or pixels); a call coming in rings through Listen's Events. A
// phone's app has its own (SetVideo); a Go app sets its own (SetScreen).
type Screen = screen.Screen

// FreezeAfter: a view no new frame came to for so long has lost its
// picture (the camera off, the video stopped).
const FreezeAfter = screen.FreezeAfter

// SetScreen makes s the screen calls are shown on, before calls begin.
func SetScreen(s Screen) { screen.Set(s) }

// viewChanges carries the screen's View changed (ViewChanged) to the call
// on: its peer is asked for the new size.
var viewChanges = make(chan tcp.TermSize, 4)

// ViewChanged: the screen's View changed (cols x rows now; a window
// resized). In a call the peer is told.
func ViewChanged(cols, rows int) {
	ts := tcp.TermSize{Cols: cols, Rows: rows}
	for {
		select {
		case viewChanges <- ts:
			return
		default: // full: the oldest goes, the newest counts
			select {
			case <-viewChanges:
			default:
			}
		}
	}
}

// viewSync is the size the peer's video is shown at, for the calls: the
// screen's View as it is at each call's start (Current) and whenever it
// changes (viewChanges: a signal; what is sent is Current again); the size
// the peer shows ours at comes back (OnPeer).
func viewSync() *tcp.TermSizeSync {
	current := func() (tcp.TermSize, bool) {
		cols, rows, ok := screen.Get().View()
		return tcp.TermSize{Cols: cols, Rows: rows}, ok
	}
	sync := &tcp.TermSizeSync{Local: viewChanges, Current: current, OnPeer: callstate.SetPeerView}
	if ts, ok := current(); ok {
		sync.Initial = &ts
	}
	return sync
}
