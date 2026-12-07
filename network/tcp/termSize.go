package tcp

import (
	"context"
	"encoding/binary"
	"log"
	"net"
	"sync"

	"github.com/svanichkin/say/codec"
	"github.com/svanichkin/say/logs"
	"github.com/svanichkin/say/mediactrl"
)

// TermSize describes a viewport request in character cells.
type TermSize struct {
	Cols int
	Rows int
}

// TermSizeSync wires terminal size exchange between the transport layer and
// whichever component owns the UI. Local carries outbound sizes, Initial seeds
// the first frame, and OnPeer receives sizes learned from the remote side
// (0x0: it shows none of our video, protocol 20).
// Current, if set, reports the size as it is now: each connection starts with
// it, and every Local update sends it instead of the queued value. Initial is
// only the size at start-up, and a change made since then may already have
// been taken from Local by an earlier connection, so the peer would encode
// for the old size until the next resize.
type TermSizeSync struct {
	Local   <-chan TermSize
	Initial *TermSize
	Current func() (TermSize, bool)
	OnPeer  func(cols, rows int)
}

func (tss *TermSizeSync) notifyPeer(cols, rows int) {
	if tss == nil || tss.OnPeer == nil {
		return
	}
	if cols < 0 || rows < 0 || (cols == 0) != (rows == 0) {
		return // 0x0: the peer shows none of our video (protocol 20)
	}
	tss.OnPeer(cols, rows)
}

// sendTermSizeFrame encodes the local viewport request (cols, rows) into a frameTermSize
// control frame and sends it to the peer. Dimensions are clamped to 16-bit.
func sendTermSizeFrame(conn net.Conn, cols, rows int) error {
	if conn == nil {
		return nil
	}
	payload, ok := encodeTermSizeFrame(cols, rows)
	if !ok {
		return nil
	}
	return writeFrameSafe(conn, frameTermSize, payload)
}

// pixelVideo: this side shows the peer's video in pixels (the window, with
// Babe's smooth coder): its size requests say so (termSizePixels), and the
// peer sends the camera's picture in the pane's shape, not shrunk to the
// cells. Older builds and Say's cells never see the flag.
var pixelVideo bool

// SetPixelVideo says whether this side shows video in pixels.
func SetPixelVideo(on bool) { pixelVideo = on }

// onPeerPixels receives whether the peer shows our video in pixels.
var onPeerPixels func(bool)

// SetOnPeerPixels sets what is told whether the peer shows our video in
// pixels (with each of its size requests).
func SetOnPeerPixels(f func(bool)) { onPeerPixels = f }

// termSizePixelsFlag follows cols and rows when the requester shows video
// in pixels.
const termSizePixelsFlag = 'P'

// termSizePixels reports whether a size request asks for pixels.
func termSizePixels(payload []byte) bool {
	n := len(codec.PayloadMagic) + 4
	return len(payload) == n+1 && payload[n] == termSizePixelsFlag
}

// encodeTermSizeFrame encodes (cols, rows) as a frameTermSize payload
// after the "TEXT" magic; 0x0 asks for no video (protocol 20).
func encodeTermSizeFrame(cols, rows int) ([]byte, bool) {
	if cols < 0 || rows < 0 || (cols == 0) != (rows == 0) {
		return nil, false
	}
	if cols > 0xFFFF {
		cols = 0xFFFF
	}
	if rows > 0xFFFF {
		rows = 0xFFFF
	}
	buf := make([]byte, len(codec.PayloadMagic)+4)
	copy(buf, codec.PayloadMagic)
	offset := len(codec.PayloadMagic)
	binary.BigEndian.PutUint16(buf[offset:offset+2], uint16(cols))
	binary.BigEndian.PutUint16(buf[offset+2:offset+4], uint16(rows))
	if pixelVideo {
		buf = append(buf, termSizePixelsFlag)
	}
	return buf, true
}

// decodeTermSizeFrame decodes a frameTermSize payload into terminal dimensions (cols, rows).
// It expects the payloadMagic prefix followed by two big-endian uint16 values.
func decodeTermSizeFrame(payload []byte) (cols, rows int, ok bool) {
	if len(payload) != len(codec.PayloadMagic)+4 && !termSizePixels(payload) {
		return 0, 0, false
	}
	if string(payload[:len(codec.PayloadMagic)]) != codec.PayloadMagic {
		return 0, 0, false
	}
	offset := len(codec.PayloadMagic)
	cols = int(binary.BigEndian.Uint16(payload[offset : offset+2]))
	rows = int(binary.BigEndian.Uint16(payload[offset+2 : offset+4]))
	return cols, rows, true
}

// startTermSizeSender reads terminal sizes from the provided channel and
// forwards them to the peer over the given connection.
// The network layer no longer knows how sizes are produced.
func startTermSizeSender(
	ctx context.Context,
	conn net.Conn,
	sizes <-chan TermSize,
	initial *TermSize,
	current func() (TermSize, bool),
) func() {
	if conn == nil || sizes == nil {
		return func() {}
	}

	// want is the size we show the peer's video at; what is asked is it,
	// or 0x0 while the peer's video is not shown (its menu's Their video
	// off): the peer sends none then (protocol 20).
	var (
		mu         sync.Mutex
		want, last TermSize
	)
	ask := func() {
		if want.Cols <= 0 || want.Rows <= 0 {
			return // not known yet: nothing asked
		}
		asked := want
		if !mediactrl.PeerVideoShown() {
			asked = TermSize{}
		}
		if asked == last {
			return
		}
		last = asked
		logs.LogV("[term] asking the peer for %dx%d cells", asked.Cols, asked.Rows)
		payload, ok := encodeTermSizeFrame(asked.Cols, asked.Rows)
		if !ok {
			return
		}
		if err := writeFrameSafe(conn, frameTermSize, payload); err != nil {
			log.Printf("[term] failed to send size %dx%d: %v", asked.Cols, asked.Rows, err)
		}
	}
	send := func(cols, rows int) {
		if current != nil {
			if ts, ok := current(); ok {
				cols, rows = ts.Cols, ts.Rows
			}
		}
		mu.Lock()
		defer mu.Unlock()
		want = TermSize{Cols: cols, Rows: rows}
		ask()
	}

	done := make(chan struct{})
	// The peer's video shown or not: asked again at once.
	unsubscribe := mediactrl.Subscribe(func(mediactrl.State) {
		mu.Lock()
		defer mu.Unlock()
		ask()
	})

	// optional initial size
	if initial != nil {
		send(initial.Cols, initial.Rows)
	} else if current != nil {
		send(0, 0)
	}

	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-done:
				return
			case ts, ok := <-sizes:
				if !ok {
					return
				}
				send(ts.Cols, ts.Rows)
			}
		}
	}()

	return func() {
		unsubscribe()
		close(done)
	}
}
