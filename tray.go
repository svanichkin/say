package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/svanichkin/say/conf"
	"github.com/svanichkin/say/core"
	"github.com/svanichkin/say/core/home"
	"github.com/svanichkin/say/core/menu"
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

// trayApp is the menu (home.App) with Say's icon: where the choice is
// kept, whether it is on, the skin, the tray.
type trayApp struct {
	*home.App
	tray trayState
}

type trayState struct {
	mu    sync.Mutex
	path  string
	on    bool
	skin  string
	quit  func()
	sound func(name string)
	desk  *desk.Desk
}

// trayChoice is what the file keeps.
type trayChoice struct {
	Tray bool
	Skin string `json:",omitempty"`
}

// trayPath is the file keeping the choice ("" none: no configuration).
func trayPath(args []string) string {
	cfg := conf.ConfigPathFromArgs(args)
	if cfg == "" {
		return ""
	}
	return strings.TrimSuffix(cfg, filepath.Ext(cfg)) + "-tray.json"
}

// initTray reads the choice (none made: the tray, Say's look) and, in the
// tray, puts the icon there.
func (a *trayApp) initTray(path string, quit func(), sound func(string)) {
	a.SetHooks(home.Hooks{Settings: a.iconItem})
	core.OnPrefs(menu.Refresh) // a switch turned in the tray or the window: both drawn again
	a.tray.mu.Lock()
	a.tray.path, a.tray.quit, a.tray.sound, a.tray.on, a.tray.skin = path, quit, sound, true, skin.Classic
	if data, err := os.ReadFile(path); err == nil {
		var v trayChoice
		if json.Unmarshal(data, &v) == nil {
			a.tray.on, a.tray.skin = v.Tray, skin.Of(v.Skin)
		}
	}
	on := a.tray.on
	a.tray.mu.Unlock()
	if on {
		a.startTray()
	}
}

// trayOn reports whether Say lives in the tray.
func (a *trayApp) trayOn() bool {
	a.tray.mu.Lock()
	defer a.tray.mu.Unlock()
	return a.tray.on
}

func (a *trayApp) traySkin() string {
	a.tray.mu.Lock()
	defer a.tray.mu.Unlock()
	return a.tray.skin
}

// keep writes the choice down.
func (a *trayApp) keep() {
	a.tray.mu.Lock()
	path, v := a.tray.path, trayChoice{a.tray.on, a.tray.skin}
	a.tray.mu.Unlock()
	if path == "" {
		return
	}
	data, _ := json.Marshal(v)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		log.Printf("[gui] the tray choice not kept: %v", err)
	}
}

// setTray moves the icon (true: to the tray) and keeps the choice.
func (a *trayApp) setTray(on bool) {
	a.tray.mu.Lock()
	a.tray.on = on
	d := a.tray.desk
	a.tray.mu.Unlock()
	a.keep()
	if on {
		a.startTray()
	} else if d != nil {
		d.Stop()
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
		d.SetSkin(name)
	}
}

// startTray puts the icon in the tray (the window's own, where there is
// one).
func (a *trayApp) startTray() {
	if !desk.Available() || !ui.PixelMode() {
		return
	}
	a.tray.mu.Lock()
	quit, sound, name := a.tray.quit, a.tray.sound, a.tray.skin
	a.tray.mu.Unlock()
	d := desk.Start(desk.Options{
		Icon: gui.TrayIcon(),
		Own: []model.Own{
			{Key: "open", Text: lang.T(lang.TrayOpen), Do: openWindow},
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
			ui.Menu().Show(false)
		},
	})
	d.SetSkin(name)
	a.tray.mu.Lock()
	a.tray.desk = d
	a.tray.mu.Unlock()
}

// openWindow shows Say's window, its menu the menu's screen in use.
func openWindow() {
	menu.Use(ui.Menu())
	gui.ShowWindow()
}

// iconItem is the settings' choice of where Say's icon lives and how its
// tray looks (where the tray is to be had, in the window).
func (a *trayApp) iconItem() []menu.Item {
	if !desk.Available() || !ui.PixelMode() {
		return nil
	}
	return []menu.Item{
		{Key: "icon", Text: lang.T(lang.HomeIcon), Open: func() []menu.Item {
			on := a.trayOn()
			return []menu.Item{
				{Key: "dock", Text: lang.T(lang.HomeInDock), Tick: !on, Start: !on, Do: func() { a.setTray(false) }},
				{Key: "tray", Text: lang.T(lang.HomeInTray), Tick: on, Start: on, Do: func() { a.setTray(true) }},
				menu.BackItem(), menu.CloseItem(),
			}
		}},
		{Key: "skin", Text: lang.T(lang.HomeSkin), Open: func() []menu.Item {
			s := a.traySkin()
			return []menu.Item{
				{Key: skin.Classic, Text: lang.T(lang.HomeSkinClassic), Tick: s == skin.Classic, Start: s == skin.Classic, Do: func() { a.setSkin(skin.Classic) }},
				{Key: skin.System, Text: lang.T(lang.HomeSkinSystem), Tick: s == skin.System, Start: s == skin.System, Do: func() { a.setSkin(skin.System) }},
				menu.BackItem(), menu.CloseItem(),
			}
		}},
	}
}
