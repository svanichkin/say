// Package selfview is our picture outside calls, for whoever watches it
// (ghost mode's Appearance, in Say's window, the tray, a phone): the camera
// through ghost mode's eyes, covered as a call in ghost mode would send it,
// the choice under the cursor tried at once (ghost.Tried). The camera runs
// while someone watches and no call is on (a call's own frames are ours
// then); it stops when the last watcher goes.
package selfview

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/svanichkin/say/codec"
	"github.com/svanichkin/say/device"
	"github.com/svanichkin/say/ghost"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/network/tcp"
)

// watcher is one who watches: told nothing more once gone.
type watcher struct {
	mu   sync.Mutex
	f    func(codec.Frame)
	gone bool
}

var (
	mu       sync.Mutex
	watchers = map[*watcher]struct{}{}
	running  bool

	// A picture taken for a card (SetPlain): the camera as it is, not
	// through ghost mode's eyes; last, its latest frame; held, the one
	// taken (Take), shown instead until Release.
	plain      bool
	last, held *codec.Frame
)

// SetPlain: our picture is the camera's as it is (on: a person's picture
// being taken; its middle square, what is kept, set off by the rest
// darkened), or ghost mode's look again (off; a frame taken let go).
func SetPlain(on bool) {
	mu.Lock()
	plain, last, held = on, nil, nil
	mu.Unlock()
}

// Take holds the latest frame (the camera's, as it is: SetPlain) and shows
// it instead of the camera's until Release; false: none yet.
func Take() (codec.Frame, bool) {
	mu.Lock()
	defer mu.Unlock()
	if !plain || last == nil {
		return codec.Frame{}, false
	}
	held = last
	return *held, true
}

// Taken reports whether a frame is held (Take).
func Taken() bool {
	mu.Lock()
	defer mu.Unlock()
	return held != nil
}

// Release lets the frame held go: the camera's shown again.
func Release() {
	mu.Lock()
	held = nil
	mu.Unlock()
}

// Square is the middle square of a frame w x h: what a picture taken
// keeps (a card's picture is square).
func Square(w, h int) (x, y, side int) {
	side = min(w, h)
	return (w - side) / 2, (h - side) / 2, side
}

// shown is a frame as the camera gave it with what Square leaves out
// darkened, or the one held.
func shown(f codec.Frame) codec.Frame {
	mu.Lock()
	cp := f
	cp.Data = append([]byte(nil), f.Data...)
	last = &cp
	h := held
	mu.Unlock()
	if h != nil {
		f = *h
	}
	out := codec.Frame{Data: append([]byte(nil), f.Data...), Width: f.Width, Height: f.Height}
	x0, y0, side := Square(f.Width, f.Height)
	for y := range f.Height {
		for x := range f.Width {
			if x >= x0 && x < x0+side && y >= y0 && y < y0+side {
				continue
			}
			i := 3 * (y*f.Width + x)
			out.Data[i] /= 3 // darker, its colour kept (Cb, Cr as they are)
		}
	}
	return out
}

func isPlain() bool {
	mu.Lock()
	defer mu.Unlock()
	return plain
}

// How often the camera's need is looked at, and how long a camera that
// would not start is left before it is asked again.
const (
	checkEvery = 250 * time.Millisecond
	retryAfter = 3 * time.Second
)

// Watch gives f our picture (Y Cb Cr packed, as the camera's, not
// mirrored) until stop; the camera starts if it is not on.
func Watch(f func(codec.Frame)) (stop func()) {
	w := &watcher{f: f}
	mu.Lock()
	watchers[w] = struct{}{}
	start := !running
	running = true
	mu.Unlock()
	if start {
		go run()
	}
	return func() {
		w.mu.Lock()
		w.gone = true
		w.mu.Unlock()
		mu.Lock()
		delete(watchers, w)
		mu.Unlock()
	}
}

// watched reports whether anyone watches; none: the runner ends (marked
// under the lock, so that a new watcher starts another).
func watched() bool {
	mu.Lock()
	defer mu.Unlock()
	if len(watchers) == 0 {
		running = false
		return false
	}
	return true
}

// has reports whether anyone watches (the runner's mark left).
func has() bool {
	mu.Lock()
	defer mu.Unlock()
	return len(watchers) > 0
}

func tell(f codec.Frame) {
	mu.Lock()
	ws := make([]*watcher, 0, len(watchers))
	for w := range watchers {
		ws = append(ws, w)
	}
	mu.Unlock()
	for _, w := range ws {
		w.mu.Lock()
		if !w.gone {
			w.f(f)
		}
		w.mu.Unlock()
	}
}

// run keeps the camera on while watched and no call is on.
func run() {
	for watched() {
		if tcp.InCall() {
			time.Sleep(checkEvery)
			continue
		}
		if !camera() {
			time.Sleep(retryAfter)
		}
	}
}

// camera runs the camera until no one watches or a call begins; false: it
// would not start.
func camera() bool {
	ctx, cancel := context.WithCancel(context.Background())
	frames, err := device.StartCameraStream(ctx)
	if err != nil {
		cancel()
		log.Printf("[ghost] the settings' camera: %v", err)
		return false
	}
	log.Printf("[ghost] the settings' camera on")
	defer func() {
		cancel()
		for range frames {
		}
		log.Printf("[ghost] the settings' camera off")
	}()
	eyes := ghost.NewEyes()
	eyes.Noise = func(w, h int) []byte { return look.StaticPixels(w, h, time.Now()).Y }
	start := time.Now()
	tick := time.NewTicker(checkEvery)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			if !has() {
				return true // run ends on its own check
			}
			if tcp.InCall() {
				return true
			}
		case f, ok := <-frames:
			if !ok {
				return true
			}
			if f.Data == nil {
				continue
			}
			if isPlain() {
				tell(shown(codec.Frame{Data: f.Data, Width: f.Width, Height: f.Height}))
				continue
			}
			eyes.Accent, _ = look.Accents()
			eyes.CoverAs, eyes.FillAs = ghost.Tried()
			data, _ := eyes.Frame(f.Data, f.Width, f.Height, time.Since(start))
			if data == nil {
				continue
			}
			tell(codec.Frame{Data: data, Width: f.Width, Height: f.Height})
		}
	}
}
