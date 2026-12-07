package callstate

import (
	"sync"
	"sync/atomic"

	"github.com/svanichkin/say/codec"
	"github.com/svanichkin/say/logs"
)

// The size the peer shows our video at, in cells (4x8 pixels each), as it
// told us (the handshake's and later size frames): our video is sent at it.
// 0x0 (protocol 20): the peer shows none of it (its Their video off), and
// none is sent until it asks for a size again.
var peerView struct {
	sync.RWMutex
	cols, rows int
	none       bool // it asked for 0x0
}

// SetPeerView takes the size the peer asks our video at (0x0: none); never
// beyond the codec's limits.
func SetPeerView(cols, rows int) {
	if cols < 0 || rows < 0 || (cols == 0) != (rows == 0) {
		return
	}
	if cols == 0 {
		peerView.Lock()
		peerView.none = true
		peerView.Unlock()
		logs.LogV("[term] the peer shows none of our video: none sent")
		return
	}
	cols = min(cols, codec.MaxFrameCols)
	rows = min(rows, codec.MaxFrameRows)
	peerView.Lock()
	peerView.cols, peerView.rows, peerView.none = cols, rows, false
	peerView.Unlock()
	logs.LogV("[term] peer viewport request %dx%d cells (~%dx%d px)", cols, rows, cols*4, rows*8)
}

// PeerView is the size the peer asked our video at (false: not told yet);
// none: it asked for none (nothing is to be sent).
func PeerView() (cols, rows int, ok, none bool) {
	peerView.RLock()
	defer peerView.RUnlock()
	if peerView.none {
		return 0, 0, false, true
	}
	if peerView.cols <= 0 || peerView.rows <= 0 {
		return 0, 0, false, false
	}
	return peerView.cols, peerView.rows, true, false
}

// peerMute: the peer plays none of our sound (protocol 20: its Their
// sound off), and none is sent until it plays it again.
var peerMute atomic.Bool

// SetPeerHears takes whether the peer plays our sound.
func SetPeerHears(on bool) {
	if peerMute.Swap(!on) != !on {
		logs.LogV("[voice] the peer plays our sound: %v", on)
	}
}

// PeerHears reports whether the peer plays our sound (none sent if not).
func PeerHears() bool { return !peerMute.Load() }

// NewPeer: a call begins, its peer's wishes not yet told: our video at the
// size the last one asked (until it asks), our sound played.
func NewPeer() {
	peerView.Lock()
	peerView.none = false
	peerView.Unlock()
	peerMute.Store(false)
}
