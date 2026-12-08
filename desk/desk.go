// Package desk is Say's GUI on a computer apart from its old window: each
// window its own engine, a client of the core through api alone (as a
// phone's app); its windows' state and what the user does in them in
// desk/model, drawn by a skin over it (desk/system: the system's own
// elements; desk/classic: Say's look, which is Say's window itself), the
// skin changed as it runs, the models kept. For now its one window is the
// tray: Say's menu under its icon in the menu bar.
package desk

import (
	"sync"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/desk/skin"
)

// Options is what the program gives the desk: the icon's picture (a PNG,
// 36 pixels); the window's own items at the first column's end (Open Say,
// Quit); the skin; the menu's sounds (by name); Dialling: a call dialled
// from the tray is to be shown (the window opened with its status, before
// the call goes on); Window: Say's window shown, its menu the one in use
// (the classic skin's tray: the menu in Say's look is the window's).
type Options struct {
	Icon     []byte
	Own      []model.Own
	Skin     string
	Sound    func(name string)
	Dialling func()
	Window   func()
}

// Desk is the tray: the menu's model and the skin showing it.
type Desk struct {
	o    Options
	menu *model.Menu

	mu   sync.Mutex
	skin string
	tray skin.Tray
}

var (
	once sync.Once
	the  *Desk
)

// Start puts Say's icon in the menu bar, its menu in the skin chosen (the
// model made once: one a program; started again, it is the same).
func Start(o Options) *Desk {
	once.Do(func() {
		d := &Desk{o: o}
		d.menu = model.NewMenu(o.Own)
		d.menu.Sound = o.Sound
		d.menu.Changed = func() {
			if t := d.current(); t != nil {
				t.Changed()
			}
		}
		d.menu.Close = d.closeTray
		d.menu.ChooseFile = ChooseFile
		d.menu.Show = func(on bool) {
			if on {
				return
			}
			d.closeTray() // a call dialled: the window shows it
			if o.Dialling != nil {
				o.Dialling()
			}
		}
		the = d
	})
	d := the
	d.mu.Lock()
	started := d.tray == nil
	if started {
		d.skin = skin.Of(o.Skin)
		d.tray = trayOf(d.skin, d)
		d.tray.Start()
	}
	name := d.skin
	d.mu.Unlock()
	if started {
		d.listen(name)
		d.menu.SetShare(shareOf(name)) // not under the lock: the model tells the tray
	}
	iconOn(true, o.Icon)
	return d
}

// Stop takes the icon away (what it shows closed).
func (d *Desk) Stop() {
	d.mu.Lock()
	t := d.tray
	d.tray = nil
	d.mu.Unlock()
	if t != nil {
		t.Stop()
	}
	iconOn(false, nil)
}

// SetSkin shows the menu in another skin (the model as it is).
func (d *Desk) SetSkin(name string) {
	name = skin.Of(name)
	d.mu.Lock()
	if d.tray == nil || d.skin == name {
		d.skin = name
		d.mu.Unlock()
		return
	}
	old := d.tray
	d.skin, d.tray = name, trayOf(name, d)
	t := d.tray
	d.mu.Unlock()
	old.Stop()
	d.listen(name)
	d.menu.SetShare(shareOf(name))
	t.Start()
}

// listen: the model hears the menu in a skin that shows it (the system's);
// in the classic one Say's window shows the menu, the model hears none.
func (d *Desk) listen(name string) {
	if name == skin.Classic {
		d.menu.Stop()
	} else {
		d.menu.Listen()
	}
}

// Skin is the skin in use.
func (d *Desk) Skin() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.skin
}

func (d *Desk) current() skin.Tray {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.tray
}

func (d *Desk) closeTray() {
	if t := d.current(); t != nil {
		t.Close()
	}
}
