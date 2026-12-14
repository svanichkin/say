package desk

import (
	"errors"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/desk/skin"
)

// A view holds only window operations. A nil snapshot means the main
// window was closed: changing the tray there must not open a window.
type windowView struct {
	snapshot func() *model.Navigation
	prepare  func() error
	show     func()
	restore  func(model.Navigation)
	release  func()
}

func switchView(from, to windowView) error {
	nav := from.snapshot()
	if nav != nil {
		// Prepare while the source can still accept input. If preparation
		// fails, neither its menu nor its media subscriptions have been retired.
		if err := to.prepare(); err != nil {
			return err
		}
	}
	from.release()
	if nav != nil {
		to.show()
		to.restore(*nav)
	}
	return nil
}

func (d *Desk) view(name string) windowView {
	if name == skin.Classic {
		return windowView{
			snapshot: d.o.At,
			prepare: func() error {
				if d.o.StartClassic != nil {
					return d.o.StartClassic()
				}
				d.o.Window()
				return nil
			},
			show: func() {}, restore: d.o.Go, release: d.o.Away,
		}
	}
	return windowView{
		snapshot: func() *model.Navigation {
			d.mu.Lock()
			shown := d.own
			d.mu.Unlock()
			if !shown {
				return nil
			}
			nav := systemNavigation(d)
			return &nav
		},
		prepare: func() error {
			if !systemWindow(d) {
				return errors.New("System UI unavailable")
			}
			return nil
		},
		show:    func() { showSystem(true) },
		restore: systemGo,
		release: func() {
			if !d.o.Embedded {
				showSystem(false)
			}
		},
	}
}
