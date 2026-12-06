package screen

import (
	"sync"

	"github.com/svanichkin/say/codec"
)

// The peer's frames are watched apart from the screen too (api.WatchPeer:
// a window of its own, a phone's view): each frame the screen gets is
// told to every watcher.

type remoteWatcher struct {
	mu   sync.Mutex
	f    func(*codec.TextFrame)
	gone bool
}

var (
	remoteMu       sync.Mutex
	remoteWatchers = map[*remoteWatcher]struct{}{}
)

// WatchRemote gives f the peer's frames until stop.
func WatchRemote(f func(*codec.TextFrame)) (stop func()) {
	w := &remoteWatcher{f: f}
	remoteMu.Lock()
	remoteWatchers[w] = struct{}{}
	remoteMu.Unlock()
	return func() {
		w.mu.Lock()
		w.gone = true
		w.mu.Unlock()
		remoteMu.Lock()
		delete(remoteWatchers, w)
		remoteMu.Unlock()
	}
}

// TellRemote tells the watchers of the peer's frames about f (the call's
// video does, as it gives f to the screen).
func TellRemote(f *codec.TextFrame) {
	remoteMu.Lock()
	if len(remoteWatchers) == 0 {
		remoteMu.Unlock()
		return
	}
	ws := make([]*remoteWatcher, 0, len(remoteWatchers))
	for w := range remoteWatchers {
		ws = append(ws, w)
	}
	remoteMu.Unlock()
	for _, w := range ws {
		w.mu.Lock()
		if !w.gone {
			w.f(f)
		}
		w.mu.Unlock()
	}
}
