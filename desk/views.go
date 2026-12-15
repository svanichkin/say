package desk

import (
	"errors"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/desk/skin"
)

// A view is a look's window (model.View): a nil snapshot means the main
// window was closed: changing the tray there must not open a window.
func (d *Desk) view(name string) model.View {
	if name == skin.Classic {
		return model.View{
			Snapshot: d.o.At,
			Prepare: func() error {
				if d.o.StartClassic != nil {
					return d.o.StartClassic()
				}
				d.o.Window()
				return nil
			},
			Show: func() {}, Restore: d.o.Go, Release: d.o.Away,
		}
	}
	return model.View{
		Snapshot: func() *model.Navigation {
			d.mu.Lock()
			shown := d.own
			d.mu.Unlock()
			if !shown {
				return nil
			}
			nav := systemNavigation(d)
			return &nav
		},
		Prepare: func() error {
			if !systemWindow(d) {
				return errors.New("System UI unavailable")
			}
			return nil
		},
		Show:    func() { showSystem(true) },
		Restore: systemGo,
		Release: func() {
			if !d.o.Embedded {
				showSystem(false)
			}
		},
	}
}
