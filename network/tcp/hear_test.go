package tcp

import (
	"bufio"
	"context"
	"net"
	"testing"
	"time"

	"github.com/svanichkin/say/mediactrl"
)

// Their sound off tells the peer 0 at once, on again 1; nothing at the
// start while on (the peer takes it so).
func TestHearSender(t *testing.T) {
	defer mediactrl.SetPlaybackEnabled(true)
	local, remote := net.Pipe()
	defer local.Close()
	defer remote.Close()
	got := make(chan byte, 4)
	go func() {
		br := bufio.NewReader(remote)
		for {
			kind, payload, err := readFrame(br)
			if err != nil {
				return
			}
			if kind == frameHear && len(payload) == 1 {
				got <- payload[0]
			}
		}
	}()
	next := func() byte {
		t.Helper()
		select {
		case b := <-got:
			return b
		case <-time.After(2 * time.Second):
			t.Fatal("nothing told")
		}
		return 0
	}
	stop := startHearSender(context.Background(), local)
	defer stop()
	select {
	case b := <-got:
		t.Fatalf("told %d at the start while on", b)
	case <-time.After(100 * time.Millisecond):
	}
	mediactrl.TogglePlayback()
	if b := next(); b != 0 {
		t.Fatalf("off: told %d", b)
	}
	mediactrl.TogglePlayback()
	if b := next(); b != 1 {
		t.Fatalf("on: told %d", b)
	}
}
