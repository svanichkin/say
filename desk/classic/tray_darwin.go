//go:build darwin && !ios

package classic

import (
	"math"
	"sync"
	"time"

	"github.com/svanichkin/say/desk/mac"
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/desk/tray"
)

// NewTray is the classic skin's tray of m: the column drawn in Say's look
// (DrawMenu), glints running on its frame while it is open.
func NewTray(m *model.Menu) *tray.Tray { return tray.New(m, &view{}) }

type view struct {
	mu      sync.Mutex
	scale   float64
	pic     MenuPicture
	glints  Glints
	again   *time.Timer
	tick    *time.Ticker
	placed  bool
	scroll  Scroll // a column too tall for the screen: where it is scrolled (the drawing's alone)
	m       *model.Menu
	want    *showing // the menu to draw next (nil: drawn)
	drawing bool     // a drawing runs: what comes meanwhile is drawn after it, once
	hidden  bool
}

// showing is a Show asked for.
type showing struct {
	m           *model.Menu
	scale, room float64
	place       bool
}

// Show draws the menu. Opened (place), at once, in the icon's click: a
// panel shown later, while the app is hidden (its window closed), brings
// the app back, its window and its Dock icon with it. Drawn again while
// open, aside: one drawing at a time, and of the Shows that come while one
// runs (the wheel's steps, keys held) only the last is drawn, so the
// picture keeps up instead of drawing each in turn.
func (v *view) Show(m *model.Menu, scale, room float64, place bool) {
	v.mu.Lock()
	if v.want != nil {
		place = place || v.want.place
	}
	v.want, v.hidden = &showing{m, scale, room, place}, false
	busy := v.drawing
	v.drawing = true
	v.mu.Unlock()
	switch {
	case busy:
	case place:
		v.draw() // here and now
	default:
		go v.draw()
	}
}

func (v *view) draw() {
	for {
		v.mu.Lock()
		w := v.want
		v.want = nil
		if w == nil || v.hidden {
			v.want, v.drawing = nil, false
			v.mu.Unlock()
			return
		}
		v.mu.Unlock()
		pic := DrawMenu(w.m, Layout{Scale: max(1, int(math.Round(w.scale))), Tall: int(w.room * w.scale), Scroll: &v.scroll}, time.Now())
		v.mu.Lock()
		if v.hidden {
			v.mu.Unlock()
			continue
		}
		v.m, v.scale, v.pic = w.m, w.scale, pic
		if w.place {
			v.placed = false
		}
		v.showLocked()
		if v.again != nil {
			v.again.Stop()
			v.again = nil
		}
		if pic.Again > 0 { // a cursor blinking, a name running: drawn again then
			v.again = time.AfterFunc(pic.Again, func() { v.Show(w.m, w.scale, w.room, false) })
		}
		if v.tick == nil {
			tick := time.NewTicker(GlintEvery)
			v.tick = tick
			go func() {
				for range tick.C {
					v.mu.Lock()
					if v.tick != tick {
						v.mu.Unlock()
						return
					}
					v.showLocked()
					v.mu.Unlock()
				}
			}()
		}
		v.mu.Unlock()
	}
}

// showLocked shows the picture with the glints as they are now.
func (v *view) showLocked() {
	mac.ShowPanel(v.glints.Draw(v.pic, time.Now()), v.scale, !v.placed)
	v.placed = true
}

func (v *view) Hide() {
	v.mu.Lock()
	v.hidden, v.want = true, nil
	if v.again != nil {
		v.again.Stop()
		v.again = nil
	}
	if v.tick != nil {
		v.tick.Stop()
		v.tick = nil
	}
	v.mu.Unlock()
	mac.HidePanel()
}

func (v *view) ItemAt(x, y int) int {
	v.mu.Lock()
	defer v.mu.Unlock()
	for i, r := range v.pic.Items {
		if x >= r.Min.X && x < r.Max.X && y >= r.Min.Y && y < r.Max.Y {
			return i
		}
	}
	return -1
}
