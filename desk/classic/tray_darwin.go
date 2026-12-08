//go:build darwin && !ios

// Package classic is the desk's skin in Say's own look. Say's look is Say's
// window (say/gui drawing say/ui), on a computer as on a phone: the skin
// draws nothing of its own, its tray shows the window.
package classic

import (
	"github.com/svanichkin/say/desk/mac"
	"github.com/svanichkin/say/desk/skin"
)

// NewTray is the classic skin's tray: the icon clicked shows Say's window
// (open), its menu the menu in Say's look.
func NewTray(open func()) skin.Tray { return tray{open} }

type tray struct{ open func() }

func (t tray) Start() {
	mac.Handle(mac.Handlers{Icon: func(scale, room float64) {
		if t.open != nil {
			t.open()
		}
	}})
}

func (tray) Stop()    {}
func (tray) Changed() {}
func (tray) Close()   {}
