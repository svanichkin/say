package tcp

import (
	"bufio"
	"context"
	"net"
	"testing"
	"time"

	"github.com/svanichkin/say/mediactrl"
)

// 0x0 is a size request of its own (protocol 20: none of the video), one
// side zero is none; it reaches OnPeer.
func TestTermSizeNone(t *testing.T) {
	payload, ok := encodeTermSizeFrame(0, 0)
	if !ok {
		t.Fatal("0x0 not encoded")
	}
	if c, r, ok := decodeTermSizeFrame(payload); !ok || c != 0 || r != 0 {
		t.Fatalf("0x0 decoded as %dx%d %v", c, r, ok)
	}
	if _, ok := encodeTermSizeFrame(0, 5); ok {
		t.Fatal("0x5 encoded")
	}
	var got [][2]int
	sync := &TermSizeSync{OnPeer: func(c, r int) { got = append(got, [2]int{c, r}) }}
	sync.notifyPeer(0, 0)
	sync.notifyPeer(0, 5)
	sync.notifyPeer(40, 20)
	if len(got) != 2 || got[0] != [2]int{0, 0} || got[1] != [2]int{40, 20} {
		t.Fatalf("OnPeer heard %v", got)
	}
}

// Their video turned off asks for 0x0 at once, on again for the size.
func TestTermSizeAsksNoneWhileHidden(t *testing.T) {
	defer func() {
		if !mediactrl.PeerVideoShown() {
			mediactrl.TogglePeerVideo()
		}
	}()
	local, remote := net.Pipe()
	defer local.Close()
	defer remote.Close()
	sizes := make(chan TermSize)
	current := func() (TermSize, bool) { return TermSize{Cols: 40, Rows: 20}, true }
	frames := make(chan [2]int, 8)
	go func() {
		br := bufio.NewReader(remote)
		for {
			kind, payload, err := readFrame(br)
			if err != nil {
				return
			}
			if kind == frameTermSize {
				c, r, _ := decodeTermSizeFrame(payload)
				frames <- [2]int{c, r}
			}
		}
	}()
	next := func() [2]int {
		t.Helper()
		select {
		case f := <-frames:
			return f
		case <-time.After(2 * time.Second):
			t.Fatal("no size asked")
		}
		return [2]int{}
	}
	stop := startTermSizeSender(context.Background(), local, sizes, nil, current)
	defer stop()
	if f := next(); f != [2]int{40, 20} {
		t.Fatalf("first asked %v", f)
	}
	mediactrl.TogglePeerVideo() // off
	if f := next(); f != [2]int{0, 0} {
		t.Fatalf("hidden: asked %v", f)
	}
	mediactrl.TogglePeerVideo() // on
	if f := next(); f != [2]int{40, 20} {
		t.Fatalf("shown again: asked %v", f)
	}
}
