package core

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/svanichkin/say/contacts"
	"github.com/svanichkin/say/network/tcp"
)

// fakeLine is a device as the dial sees it: it rings, then after a while
// answers or gives its reason; given up (ctx), it stops ringing.
type fakeLine struct {
	after  time.Duration
	err    error // nil: answers
	mu     sync.Mutex
	given  bool // its dial was given up while it rang
	hungUp bool // answered, then hung up by us
}

func fakeLines(t *testing.T, lines map[string]*fakeLine) {
	old := signal
	t.Cleanup(func() { signal = old })
	signal = func(_ *Calls, ctx context.Context, host string, _ int, ringing func()) (func() error, <-chan struct{}, func() bool, error) {
		l := lines[host]
		ringing()
		select {
		case <-ctx.Done():
			l.mu.Lock()
			l.given = true
			l.mu.Unlock()
			return nil, nil, nil, ctx.Err()
		case <-time.After(l.after):
		}
		if l.err != nil {
			return nil, nil, nil, l.err
		}
		done := make(chan struct{})
		var once sync.Once
		return func() error {
			l.mu.Lock()
			l.hungUp = true
			l.mu.Unlock()
			once.Do(func() { close(done) })
			return nil
		}, done, func() bool { return false }, nil
	}
}

// The call goes to every device; the second answers first: the call is
// with it, the others stop ringing; one ringing event, one answered.
func TestDialAllFirstAnswers(t *testing.T) {
	lines := map[string]*fakeLine{
		"201::1": {after: time.Second},
		"201::2": {after: 50 * time.Millisecond},
		"201::3": {after: time.Second, err: tcp.ErrNoAnswer},
	}
	fakeLines(t, lines)
	var c Calls
	ctx, cancel := context.WithCancel(context.Background())
	var mu sync.Mutex
	var steps []DialStep
	var answered string
	go func() {
		time.Sleep(300 * time.Millisecond)
		cancel() // the call talked a while, then hung up by us
	}()
	err := c.DialAll(ctx, []contacts.Device{{Host: "201::1", Port: 7777}, {Host: "201::2", Port: 7777}, {Host: "201::3", Port: 7777}}, []bool{false, false, false}, func(e DialEvent) {
		mu.Lock()
		defer mu.Unlock()
		steps = append(steps, e.Step)
		if e.Step == DialConnected {
			answered = e.Target
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if answered != PeerAddr("201::2", 7777) {
		t.Fatalf("answered on %q", answered)
	}
	time.Sleep(50 * time.Millisecond)
	for _, h := range []string{"201::1", "201::3"} {
		l := lines[h]
		l.mu.Lock()
		if !l.given {
			t.Errorf("%s still rings", h)
		}
		l.mu.Unlock()
	}
	if !lines["201::2"].hungUp {
		t.Error("the call not hung up at its end")
	}
	n := map[DialStep]int{}
	for _, s := range steps {
		n[s]++
	}
	if n[DialCalling] != 1 || n[DialRingingThere] != 1 || n[DialConnected] != 1 {
		t.Fatalf("the screen heard %v", steps)
	}
}

// No device takes the call: why, by what matters most (declined over
// unanswered), and nothing else said.
func TestDialAllNoneAnswers(t *testing.T) {
	fakeLines(t, map[string]*fakeLine{
		"201::1": {after: 10 * time.Millisecond, err: tcp.ErrNoAnswer},
		"201::2": {after: 30 * time.Millisecond, err: tcp.ErrDeclined},
	})
	var c Calls
	err := c.DialAll(context.Background(), []contacts.Device{{Host: "201::1", Port: 7777}, {Host: "201::2", Port: 7777}}, []bool{false, false}, func(e DialEvent) {
		if e.Step == DialConnected || e.Step == DialFailed {
			t.Errorf("heard %v", e.Step)
		}
	})
	if !errors.Is(err, tcp.ErrDeclined) {
		t.Fatalf("got %v, want declined", err)
	}
}
