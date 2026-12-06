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
	mu     sync.Mutex
	scale  float64
	pic    MenuPicture
	glints Glints
	again  *time.Timer
	tick   *time.Ticker
	placed bool
	scroll Scroll // a column too tall for the screen: where it is scrolled
	m      *model.Menu
}

func (v *view) Show(m *model.Menu, scale, room float64, place bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.m, v.scale = m, scale
	if place {
		v.placed = false
	}
	v.pic = DrawMenu(m, Layout{Scale: max(1, int(math.Round(scale))), Tall: int(room * scale), Scroll: &v.scroll}, time.Now())
	v.showLocked()
	if v.again != nil {
		v.again.Stop()
		v.again = nil
	}
	if v.pic.Again > 0 {
		v.again = time.AfterFunc(v.pic.Again, func() { v.Show(m, scale, room, false) })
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
}

// showLocked shows the picture with the glints as they are now.
func (v *view) showLocked() {
	mac.ShowPanel(v.glints.Draw(v.pic, time.Now()), v.scale, !v.placed)
	v.placed = true
}

func (v *view) Hide() {
	v.mu.Lock()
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
