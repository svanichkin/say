package callstate

import (
	"sync"

	"github.com/svanichkin/say/codec"
	"github.com/svanichkin/say/logs"
)

// The size the peer shows our video at, in cells (4x8 pixels each), as it
// told us (the handshake's and later size frames): our video is sent at it.
var peerView struct {
	sync.RWMutex
	cols, rows int
}

// SetPeerView takes the size the peer asks our video at; never beyond the
// codec's limits.
func SetPeerView(cols, rows int) {
	if cols <= 0 || rows <= 0 {
		return
	}
	cols = min(cols, codec.MaxFrameCols)
	rows = min(rows, codec.MaxFrameRows)
	peerView.Lock()
	peerView.cols, peerView.rows = cols, rows
	peerView.Unlock()
	logs.LogV("[term] peer viewport request %dx%d cells (~%dx%d px)", cols, rows, cols*4, rows*8)
}

// PeerView is the size the peer asked our video at (false: not told yet).
func PeerView() (cols, rows int, ok bool) {
	peerView.RLock()
	defer peerView.RUnlock()
	if peerView.cols <= 0 || peerView.rows <= 0 {
		return 0, 0, false
	}
	return peerView.cols, peerView.rows, true
}
