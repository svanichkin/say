package mediasink

import (
	"sync"
	"testing"
	"time"

	"github.com/svanichkin/say/internal/actions"
	"github.com/svanichkin/say/internal/session"
)

type slowVideo struct {
	started, release chan struct{}
	frames           chan byte
	self             chan byte
	once             sync.Once
}

func (v *slowVideo) Frame(_, _ int, p []byte) {
	v.once.Do(func() { close(v.started); <-v.release })
	v.frames <- p[0]
}
func (v *slowVideo) Self(_, _ int, p []byte) { v.self <- p[0] }
func (v *slowVideo) Gone(bool)               {}

func TestSlowViewLatestFrame(t *testing.T) {
	sink := &slowVideo{started: make(chan struct{}), release: make(chan struct{}), frames: make(chan byte, 3), self: make(chan byte, 1)}
	v := route(sink)
	defer v.close()
	unblock := sync.OnceFunc(func() { close(sink.release) })
	defer unblock()
	v.Frame(1, 1, []byte{0})
	select {
	case <-sink.started:
	case <-time.After(3 * time.Second):
		t.Fatal("no first frame")
	}
	var state session.Calls
	t.Cleanup(session.Bind(&state))
	state.Incoming("peer", "B")
	state.RingingOver()
	// A late answer must be ignored while the other direction continues.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 1; i <= 200; i++ {
			v.Frame(1, 1, []byte{byte(i)})
		}
		actions.Current().Answer(false, false)
		v.Self(1, 1, []byte{7})
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("blocked producer or call command")
	}
	select {
	case f := <-sink.self:
		if f != 7 {
			t.Fatal(f)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("self stalled")
	}
	unblock()
	for _, want := range []byte{0, 200} {
		select {
		case got := <-sink.frames:
			if got != want {
				t.Fatalf("got %d, want %d", got, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("lost latest frame")
		}
	}
	v.close()
	v.close()
	v.Frame(1, 1, []byte{201})
	<-v.peer.done
	<-v.self.done
	if len(sink.frames) != 0 {
		t.Fatal("delivery after detach")
	}
}

// Both the peer and local video must reach exactly one subscriber. Keep
// the old callbacks alive here to simulate a decoder completing late.
func TestNoOrphanCallbacks(t *testing.T) {
	defer SetVideo(nil)
	for i := range 100 {
		sink := &slowVideo{started: make(chan struct{}), release: make(chan struct{}), frames: make(chan byte, 2), self: make(chan byte, 2)}
		close(sink.release)
		SetVideo(sink)
		active.Lock()
		v := active.v
		active.Unlock()
		v.Frame(1, 1, []byte{byte(i)})
		v.Self(1, 1, []byte{byte(i + 1)})
		for j, ch := range []chan byte{sink.frames, sink.self} {
			select {
			case got := <-ch:
				if got != byte(i+j) {
					t.Fatal("frame delivered out of order")
				}
			case <-time.After(2 * time.Second):
				t.Fatal("missing video")
			}
		}
		SetVideo(nil)
		v.Frame(1, 1, []byte{0})
		v.Self(1, 1, []byte{0})
		<-v.peer.done
		<-v.self.done
		if len(sink.frames)+len(sink.self) != 0 {
			t.Fatal("detached receiver still called")
		}
	}
}
