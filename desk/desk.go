// Package desk is Say's GUI on a computer apart from its old window: each
// window its own engine, a client of the core through api alone (as a
// phone's app); its windows' state and what the user does in them in
// desk/model, drawn by a skin over it (desk/system: the system's own
// elements; the classic look is Say's window itself), the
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
// (in Say's look); Away:
// Say's window taken off the screen, the system look showing its own (Beside:
// that one is there, or no more); At: the navigation state Say's
// window shows (nil: it is not on the screen), Go: its menu restored
// (the look changed goes on where the other was left).
type Options struct {
	Icon         []byte
	Logo         []byte // Say's icon in colour (a PNG), over the welcome's name
	Own          []model.Own
	Skin         string
	Sound        func(name string)
	Dialling     func()
	Window       func()
	StartClassic func() error
	Embedded     bool
	Away         func()
	Beside       func(on bool)
	// Place and SetPlace: Say's window's place (points from its screen's
	// top left, its content's size), one for both looks' windows.
	Place    func() (p model.Place, ok bool)
	SetPlace func(p model.Place)
	// Side and SetSide: the system look's parts' column, its width kept
	// (0: none yet; model.Side).
	Side    func() int
	SetSide func(int)
	At      func() *model.Navigation
	Go      func(model.Navigation)
}

// Desk is the tray: the menu's model and the skin showing it.
type Desk struct {
	o    Options
	menu *model.Menu

	transition             sync.Mutex
	switching, pendingOpen bool
	mu                     sync.Mutex
	skin                   string
	tray                   skin.Tray
	own                    bool   // the system look's own window is on the screen
	shownCount             uint64 // how many times it was shown (shown again: its screen hears the menu again)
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
		d.menu.Chooses = func(kind string) bool { return kind != "contact" && kind != "settings" } // files and folders alone
		d.menu.Show = func(on bool) {
			if on {
				return
			}
			d.closeTray() // a call dialled: the window shows it
			if d.Skin() == skin.System && systemWindow(d) {
				d.o.Away()
				diallingSystem()
			} else if o.Dialling != nil {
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
	d.transition.Lock()
	defer d.transition.Unlock()
	d.mu.Lock()
	t := d.tray
	d.tray = nil
	d.mu.Unlock()
	if t != nil {
		t.Stop()
	}
	iconOn(false, nil)
}

// Open shows Say's window, in the look in use: the system's own (where it has
// one), else Say's.
func (d *Desk) Open() {
	d.mu.Lock()
	if d.switching {
		d.pendingOpen = true
		d.mu.Unlock()
		return
	}
	name := d.skin
	d.mu.Unlock()
	if name == skin.System && systemWindow(d) {
		d.o.Away()
		showSystem(true)
		return
	}
	if d.o.Embedded && !systemWindow(d) {
		return
	}
	d.o.Window()
}

// Call: a call began, shown in Say's window in the look in use, or is over.
func (d *Desk) Call(on bool) {
	callSystem(on)
	if on && d.Skin() == skin.System && HasWindow() {
		d.Open()
	}
}

// Ringing: a call coming in rings in the system look (app.Ring): the
// system's notification with its three answers, and the window's screen of
// them; false: the look in use is Say's, its window rings.
func (d *Desk) Ringing(who, host string, peerGhost, ghostFirst bool) bool {
	if d.Skin() != skin.System || !systemWindow(d) {
		return false
	}
	d.o.Away()
	ringingSystem(who, host, peerGhost, ghostFirst)
	return true
}

// RingingOver takes the call that rang off the notification and the window.
func (d *Desk) RingingOver() { ringingOverSystem() }

// WindowShown reports whether the system look's own window is on the screen.
func (d *Desk) WindowShown() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.own
}

// ShownCount is how many times the system look's window was shown (shown
// again counts: its screen hears the menu again).
func (d *Desk) ShownCount() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.shownCount
}

// shown: the system look's window is on the screen, or no more.
func (d *Desk) shown(on bool) {
	d.mu.Lock()
	d.own = on
	if on {
		d.shownCount++
	}
	d.mu.Unlock()
	d.o.Beside(on)
}

// SetSkin shows the menu in another skin (the model as it is), and Say's
// window in it, where one was shown, at the menu's column the other showed.
func (d *Desk) SetSkin(name string) error {
	name = skin.Of(name)
	d.transition.Lock()
	defer d.transition.Unlock()
	d.mu.Lock()
	if d.tray == nil || d.skin == name {
		d.skin = name
		d.mu.Unlock()
		return nil
	}
	old, previous := d.tray, d.skin
	d.switching = true
	d.mu.Unlock()
	defer d.finishSwitch()
	if HasWindow() {
		if err := model.Switch(d.view(previous), d.view(name)); err != nil {
			return err
		}
	}
	t := trayOf(name, d)
	d.mu.Lock()
	d.skin, d.tray = name, t
	d.mu.Unlock()
	old.Stop()
	d.listen(name)
	d.menu.SetShare(shareOf(name))
	t.Start()
	return nil
}

func (d *Desk) finishSwitch() {
	d.mu.Lock()
	open := d.pendingOpen
	d.switching, d.pendingOpen = false, false
	d.mu.Unlock()
	if open {
		d.Open()
	}
}

// listen: the model hears the menu in a skin that shows it (the system's,
// and a Mac's classic one, whose tray shows it); else in the classic one
// Say's window shows the menu, the model hears none.
func (d *Desk) listen(name string) {
	if name == skin.Classic && !trayMenu {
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
