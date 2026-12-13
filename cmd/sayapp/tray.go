package main

import (
	"encoding/json"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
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
	mu    sync.Mutex
	path  string
	skin  string
	quit  func()
	sound func(name string)
	desk  *desk.Desk
}

// trayChoice is what the file keeps: the tray's look (Say lives in the
// tray; a Tray kept by an older Say is not read).
type trayChoice struct {
	Skin string `json:",omitempty"`
}

// initTray reads the choice of look (none made: the system's) and puts the icon
// in the tray.
func (a *trayApp) initTray(path string, quit func(), sound func(string)) {
	menus.SetLook(a.look, a.setLook)
	a.tray.mu.Lock()
	a.tray.path, a.tray.quit, a.tray.sound, a.tray.skin = path, quit, sound, skinKept(path)
	a.tray.mu.Unlock()
	a.startTray()
}

// skinKept is the look kept in the file (none chosen: the system's).
func skinKept(path string) string {
	var v trayChoice
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &v)
	}
	return skin.Of(v.Skin)
}

func (a *trayApp) traySkin() string {
	a.tray.mu.Lock()
	defer a.tray.mu.Unlock()
	return a.tray.skin
}

// keep writes the choice down.
func (a *trayApp) keep() {
	a.tray.mu.Lock()
	path, v := a.tray.path, trayChoice{a.tray.skin}
	a.tray.mu.Unlock()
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
	d := a.tray.desk
	a.tray.mu.Unlock()
	a.keep()
	if d != nil {
		// The windows change after the menu's action that chose the look, as
		// a phone's do (ClassicWindow.swift's skin): the system look's window
		// asks it from the main thread, which Say's window needs to be shown.
		go d.SetSkin(name)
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
		Window: openWindow,
		Away: func() {
			api.SetScreen(nil) // calls are shown in the system look's window, as on a phone
			gui.TakeAway()
		},
		Beside:   gui.Beside,
		Place:    gui.Place,
		SetPlace: gui.SetPlace,
		At: func() []string {
			if gui.Hidden() {
				return nil
			}
			return ui.HomeAt()
		},
		Go: func(keys []string) { ui.HomeGo(keys...) },
	})
	d.SetSkin(name)
	a.tray.mu.Lock()
	a.tray.desk = d
	a.tray.mu.Unlock()
	desk.OnOpen(func(s string, file bool) { a.opened(d, s, file) })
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
			gui.ShowWindow()
		}
	})
	app.OnCall(d.Call)
	app.OnRing(d)
	if name == skin.System && desk.HasWindow() {
		d.Open() // Say's own started off the screen (main)
	}
}

// opened: a say: link or a card's file the system opened in Say, shown in
// the tray's panel: the link's person's card, else the ways to call the
// address; the card among the new ones, to confirm.
func (a *trayApp) opened(d *desk.Desk, s string, file bool) {
	var err error
	if file {
		err = menus.OpenCard(s)
	} else {
		var addr string
		if addr, err = menus.OpenURL(s); err == nil && addr != "" {
			err = menus.OfferCall(addr)
		}
	}
	if err != nil {
		log.Printf("[desk] %q not opened: %v", s, err)
		return
	}
	d.Show()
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
	api.SetScreen(ui.Screen())
	ui.UseHome()
	gui.ShowWindow()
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
