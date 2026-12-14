//go:build darwin || windows || ((linux || freebsd || netbsd) && cgo)

package gui

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/svanichkin/say/desk/model"
)

// The window opens where it was closed, as large: its place is kept in a
// file (Input.Place) beside the configuration, so each configuration's window
// keeps its own. It is written once the window has stayed put for
// placeSettle after a move or a resize, and when it closes; not while it is
// minimized or full screen, whose place is not the window's.

const placeSettle = time.Second

// LoadPlace reads the place kept in path (ok false: none, or unusable).
func LoadPlace(path string) (p model.Place, ok bool) {
	if path == "" {
		return p, false
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &p) != nil || p.W <= 0 || p.H <= 0 {
		return p, false
	}
	return p, true
}

// SavePlace writes p to path, through a temporary file so that a crash
// mid-write leaves the place before.
func SavePlace(path string, p model.Place) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// titleHeight is measured on AppKit's main thread before the game starts.
var titleHeight int

func contentPlace(p model.Place, title int) model.Place {
	p.Y += title
	p.H -= title
	return p
}

// currentPlace is the window's place now (ok false: minimized or full
// screen).
func currentPlace() (p model.Place, ok bool) {
	if ebiten.IsWindowMinimized() || ebiten.IsFullscreen() {
		return p, false
	}
	if fills && ebiten.IsWindowMaximized() { // the rectangle it goes back to
		shared.Lock()
		p = shared.free
		shared.Unlock()
		p.Max = true
		return p, p.W > 0 && p.H > 0
	}
	p.X, p.Y = ebiten.WindowPosition()
	p.W, p.H = ebiten.WindowSize()
	p = contentPlace(p, -titleHeight)
	return p, p.W > 0 && p.H > 0
}

// fills: a window filling the screen is kept as such; a Mac's is only large.
const fills = runtime.GOOS != "darwin"

// The system window can open before the first game tick. Publish the
// saved geometry before starting the app, and keep native changes available
// immediately, even when the classic window is hidden.
var shared struct {
	sync.Mutex
	seen    model.Place
	free    model.Place // the last it stood still at, not filling the screen
	pending bool
}

// stood notes p as where the window stands when it does not fill the screen
// (shared held).
func stood(p model.Place) {
	p.Max = false
	shared.free = p
}

// Place returns the latest content rectangle in screen points.
func Place() (p model.Place, ok bool) {
	shared.Lock()
	defer shared.Unlock()
	return shared.seen, shared.seen.W > 0 && shared.seen.H > 0
}

// SetPlace runs on AppKit's thread. Only the game loop can resize the
// classic window, since Ebitengine may wait for the main thread.
func SetPlace(p model.Place) {
	if p.W <= 0 || p.H <= 0 {
		return
	}
	shared.Lock()
	shared.seen, shared.pending = p, true
	stood(p)
	shared.Unlock()
}

func (k *placeKeeper) restore(path string) (model.Place, bool) {
	p, ok := LoadPlace(path)
	k.path, k.saved, k.seen = path, p, p
	shared.Lock()
	shared.seen, shared.pending = p, false
	stood(p)
	shared.Unlock()
	return p, ok
}

// A hidden classic window may report a different size due to its own
// constraints. Never use that size in place of the system window's.
func latestPlace() model.Place {
	shared.Lock()
	if shared.pending {
		p := shared.seen
		shared.Unlock()
		return p
	}
	shared.Unlock()
	var classic model.Place
	var visible bool
	if ebiten.IsWindowVisible() {
		classic, visible = currentPlace()
	}
	shared.Lock()
	defer shared.Unlock()
	if visible && !shared.pending {
		shared.seen = classic
	}
	return shared.seen
}

// placeKeeper notes the window's moves and writes the place once it settles.
type placeKeeper struct {
	path    string
	saved   model.Place
	seen    model.Place
	changed time.Time // when seen last changed; zero: nothing to write
}

// update is called every tick: it writes the place once it has stayed put.
func (k *placeKeeper) update(now time.Time) {
	if k.path == "" {
		return
	}
	shared.Lock()
	want, pending := shared.seen, shared.pending
	shared.pending = false
	shared.Unlock()
	if pending {
		if fills && !want.Max && ebiten.IsWindowMaximized() {
			ebiten.RestoreWindow()
		}
		content := contentPlace(want, titleHeight)
		ebiten.SetWindowPosition(content.X, content.Y)
		ebiten.SetWindowSize(content.W, content.H)
		if fills && want.Max {
			ebiten.MaximizeWindow()
		}
		// AppKit reports the final size at the end of a live resize.
		// Save it now, even if the window closes before the settle delay.
		if want.W != k.seen.W || want.H != k.seen.H || want.Max != k.seen.Max {
			k.seen = want
			k.write(want)
		}
	}
	p := latestPlace()
	if p != k.seen {
		k.seen, k.changed = p, now
		return
	}
	if !k.changed.IsZero() && now.Sub(k.changed) >= placeSettle {
		k.write(p)
	}
}

// flush writes the place now (the window is closing).
func (k *placeKeeper) flush() {
	if k.path == "" {
		return
	}
	if p := latestPlace(); p.W > 0 && p.H > 0 {
		k.write(p)
	}
}

func (k *placeKeeper) write(p model.Place) {
	k.changed = time.Time{}
	shared.Lock()
	stood(p)
	shared.Unlock()
	if p == k.saved {
		return
	}
	if err := SavePlace(k.path, p); err != nil {
		log.Printf("[gui] the window's place not kept: %v", err)
		return
	}
	k.saved = p
}
