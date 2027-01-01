package main

import (
	"encoding/json"
	"github.com/svanichkin/say/menus"
	"log"
	"os"
	"sync"
	"time"

	"github.com/svanichkin/say/app"
	"github.com/svanichkin/say/desk"
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/desk/skin"
	"github.com/svanichkin/say/gui"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/ui"
)

// Say's icon: in the Dock (as any app) or in the tray (the menu bar's,
// and the Dock's only while the window is on the screen; the tray until
// the Dock is chosen), chosen in the settings with how the tray's menu
// looks (Say's own or the system's), both kept beside the configuration
// (config.json: config-tray.json). The tray's menu is Say's menu (desk),
// Open Say and Quit at its first column's end.

// trayApp is Say's icon: where the choice is kept, the skin, the tray.
type trayApp struct {
	tray trayState
}

type trayState struct {
	mu        sync.Mutex
	path      string
	skin      string
	side      int
	quit      func()
	sound     func(name string)
	desk      *desk.Desk
	switching bool
	revision  uint64
}

// trayChoice is what the file keeps: the tray's look (Say lives in the
// tray; a Tray kept by an older Say is not read).
type trayChoice struct {
	Skin string `json:",omitempty"`
	Side int    `json:",omitempty"` // the system look's parts' column, its width (model.Side)
}

// initTray reads the choice of look (none made: the system's) and puts the icon
// in the tray.
func (a *trayApp) initTray(path string, quit func(), sound func(string)) {
	menus.SetLook(a.look, a.setLook)
	a.tray.mu.Lock()
	c := choiceKept(path)
	a.tray.path, a.tray.quit, a.tray.sound, a.tray.skin, a.tray.side = path, quit, sound, skin.Of(c.Skin), c.Side
	a.tray.mu.Unlock()
	a.startTray()
}

// skinKept is the look kept in the file (none chosen: the system's).
func skinKept(path string) string { return skin.Of(choiceKept(path).Skin) }

// choiceKept is what the file keeps (none: nothing chosen).
func choiceKept(path string) (v trayChoice) {
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &v)
	}
	return v
}

// side is the system look's parts' column's width kept (0: none).
func (a *trayApp) side() int {
	a.tray.mu.Lock()
	defer a.tray.mu.Unlock()
	return a.tray.side
}

// setSide keeps the column's width, dragged.
func (a *trayApp) setSide(w int) {
	a.tray.mu.Lock()
	defer a.tray.mu.Unlock()
	if a.tray.side != w {
		a.tray.side = w
		a.keepLocked()
	}
}

func (a *trayApp) traySkin() string {
	a.tray.mu.Lock()
	defer a.tray.mu.Unlock()
	return a.tray.skin
}

// keepLocked persists the choice before returning to the menu. The next
// launch can follow immediately, before the asynchronous switch finishes.
func (a *trayApp) keepLocked() {
	path, v := a.tray.path, trayChoice{a.tray.skin, a.tray.side}
	if path == "" {
		return
	}
	data, _ := json.Marshal(v)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		log.Printf("[gui] the tray choice not kept: %v", err)
	}
}

// setSkin shows the tray's menu in another look and keeps the choice.
func (a *trayApp) setSkin(name string) {
	a.tray.mu.Lock()
	a.tray.skin = skin.Of(name)
	a.tray.revision++
	d := a.tray.desk
	start := d != nil && !a.tray.switching
	if start {
		a.tray.switching = true
	}
	a.keepLocked()
	a.tray.mu.Unlock()
	if start {
		// Native callbacks must return to their main thread before switching.
		go a.applySkin(d.SetSkin, d.Skin, menus.LookFailed)
	}
}

// Only one transition can own the window. If more choices arrived in the
// meantime apply just the latest. Restore the old preference on failure.
func (a *trayApp) applySkin(change func(string) error, current func() string, failed func(string, error)) {
	for {
		a.tray.mu.Lock()
		name, rev := a.tray.skin, a.tray.revision
		a.tray.mu.Unlock()
		err := change(name)
		active := current()
		a.tray.mu.Lock()
		if a.tray.revision != rev {
			a.tray.mu.Unlock()
			continue
		}
		if a.tray.skin != active {
			a.tray.skin = active
			a.keepLocked()
		}
		a.tray.mu.Unlock()
		if err != nil {
			log.Printf("[desk] %s: %v", name, err)
			failed(name, err)
		}
		a.tray.mu.Lock()
		if a.tray.revision == rev {
			a.tray.switching = false
			a.tray.mu.Unlock()
			return
		}
		a.tray.mu.Unlock()
	}
}

// startTray puts the icon in the tray (the window's own, where there is
// one).
func (a *trayApp) startTray() {
	if !desk.Available() {
		return
	}
	a.tray.mu.Lock()
	quit, sound, name := a.tray.quit, a.tray.sound, a.tray.skin
	a.tray.mu.Unlock()
	d := desk.Start(desk.Options{
		Icon: gui.TrayIcon(),
		Logo: gui.Logo(),
		Own: []model.Own{
			{Key: "open", Text: lang.T(lang.TrayOpen), Do: a.open},
			{Key: "quit", Text: lang.T(lang.TrayQuit), Do: func() {
				if quit != nil {
					quit()
				}
			}},
		},
		Skin:  name,
		Sound: sound,
		// A call dialled from the tray: the window shows it, its menu the
		// one the call's status and its cancel go to.
		Dialling: func() {
			openWindow()
			ui.ShowHome(false)
		},
		Window:       openWindow,
		StartClassic: window.startClassic,
		Embedded:     window.embedded,
		Away: func() {
			app.UseSystemScreen() // calls are shown in the system look's window, as on a phone
			window.away()
		},
		Beside:   gui.Beside,
		Place:    window.place,
		SetPlace: window.setPlace,
		Side:     a.side,
		SetSide:  a.setSide,
		At: func() *model.Navigation {
			if window.hidden() {
				return nil
			}
			nav := ui.HomeNavigation()
			return &nav
		},
		Go: ui.RestoreHome,
	})
	d.SetSkin(name)
	a.tray.mu.Lock()
	a.tray.desk = d
	a.tray.mu.Unlock()
	window.opened = func(s string, file bool) { a.opened(d, s, file) }
	desk.OnOpen(window.opened)
	if link := startLink; link != "" { // the link Say was started with
		startLink = ""
		go window.opened(link, false)
	}
	// Opened again (its Dock icon): the window, a moment later, unless Say is
	// quitting meanwhile (the Dock sends it as Quit is chosen there too:
	// the window came on the screen as Say went).
	desk.OnAgain(func() {
		time.Sleep(reopenWait)
		if !gui.Quitting() {
			a.open()
		}
	})
	// A call beginning or ringing brings the window back in the look in use:
	// the system's its own (Say's not shown first, then taken away).
	ui.SetShowWindow(func() {
		if d.Skin() == skin.System && desk.HasWindow() {
			d.Open()
		} else {
			window.show()
		}
	})
	app.OnCall(d.Call)
	app.OnRing(d)
	if (name == skin.System || window.embedded) && desk.HasWindow() {
		d.Open()
	}
}

// opened: a say: link or a card's file the system opened in Say, shown in
// the main window: the link's person's card, else the Call tab with the
// address in its field; the card among the new ones, to confirm.
func (a *trayApp) opened(d *desk.Desk, s string, file bool) {
	// The main window, not the tray's panel: what is opened is shown in it.
	// Its screen hears the menu as it is shown again: wait for that before
	// going there (a link that starts Say comes before the window is up).
	before := d.ShownCount()
	d.Open()
	if d.Skin() == skin.System {
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
			if d.WindowShown() && d.ShownCount() != before {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	var err error
	if file {
		err = menus.OpenCard(s)
	} else {
		_, err = menus.OpenURL(s)
	}
	if err != nil {
		log.Printf("[desk] %q not opened: %v", menus.WithoutPass(s), err) // an invitation's pass not in the log
	}
}

// reopenWait is how long an «open again» waits for a Quit that may follow it.
const reopenWait = 400 * time.Millisecond

// open shows Say's window in the look chosen.
func (a *trayApp) open() {
	a.tray.mu.Lock()
	d := a.tray.desk
	a.tray.mu.Unlock()
	if d != nil {
		d.Open()
	}
}

// openWindow shows Say's window, its menu the menu's screen in use.
func openWindow() {
	if !window.embedded {
		app.UseGridScreen()
		ui.UseHome()
	}
	window.show()
}

// look is the settings' choice of how the tray looks (where the tray is
// to be had, in the window): Say's own on.
func (a *trayApp) look() (classic, shown bool) {
	return a.traySkin() == skin.Classic, desk.Available()
}

// setLook is the tray's look chosen.
func (a *trayApp) setLook(classic bool) {
	if classic {
		a.setSkin(skin.Classic)
	} else {
		a.setSkin(skin.System)
	}
}
