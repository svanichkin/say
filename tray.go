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
	"github.com/svanichkin/say/gui"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/ui"
)

// Say's icon: in the Dock (as any app) or in the tray (the menu bar's,
// and the Dock's only while the window is on the screen; the tray until
// the Dock is chosen), chosen in the settings
// and kept beside the configuration (config.json: config-tray.json). The tray's menu is the contacts, a
// green or red ● before each, each opening to its devices to call (one not
// there, or this one, not callable), our address (chosen: copied), then
// Open Say and Quit.

// trayApp is the menu (home.App) with Say's icon: where the choice is
// kept, whether it is on, and what the tray menu's IDs do.
type trayApp struct {
	*home.App
	tray trayState
}

type trayState struct {
	mu      sync.Mutex
	path    string
	on      bool
	actions map[int]func()
	quit    func()
}

// trayPath is the file keeping the choice ("" none: no configuration).
func trayPath(args []string) string {
	cfg := conf.ConfigPathFromArgs(args)
	if cfg == "" {
		return ""
	}
	return strings.TrimSuffix(cfg, filepath.Ext(cfg)) + "-tray.json"
}

// initTray reads the choice (none made: the tray) and, in the tray, puts
// the icon there.
func (a *trayApp) initTray(path string, quit func()) {
	a.SetHooks(home.Hooks{Changed: a.refreshTray, Settings: a.iconItem})
	core.OnPrefs(func() { a.refreshTray(); ui.HomeRefresh() }) // a switch turned in the tray or the menu
	a.tray.mu.Lock()
	a.tray.path, a.tray.quit, a.tray.on = path, quit, true
	if data, err := os.ReadFile(path); err == nil {
		var v struct{ Tray bool }
		if json.Unmarshal(data, &v) == nil {
			a.tray.on = v.Tray
		}
	}
	a.tray.mu.Unlock()
	a.refreshTray()
}

// trayOn reports whether Say lives in the tray.
func (a *trayApp) trayOn() bool {
	a.tray.mu.Lock()
	defer a.tray.mu.Unlock()
	return a.tray.on
}

// setTray moves the icon (true: to the tray) and keeps the choice.
func (a *trayApp) setTray(on bool) {
	a.tray.mu.Lock()
	a.tray.on = on
	path := a.tray.path
	a.tray.mu.Unlock()
	if path != "" {
		data, _ := json.Marshal(struct{ Tray bool }{on})
		if err := os.WriteFile(path, data, 0o644); err != nil {
			log.Printf("[gui] the tray choice not kept: %v", err)
		}
	}
	if !on {
		gui.SetTray(false, nil, nil)
		return
	}
	a.refreshTray()
}

// refreshTray builds the tray's menu again (the contacts or who is there
// changed); nothing when Say is in the Dock. Its items are the menu's
// (home.TrayItems), then Open Say and Quit.
func (a *trayApp) refreshTray() {
	if !gui.TrayAvailable() || !ui.PixelMode() || !a.trayOn() {
		return
	}
	actions := map[int]func(){}
	next := 0
	var conv func(items []menu.Item) []gui.TrayItem
	conv = func(items []menu.Item) []gui.TrayItem {
		var out []gui.TrayItem
		for _, it := range items {
			t := gui.TrayItem{Title: it.Text, On: it.Text != "" && !it.Off, Check: it.Tick}
			switch {
			case it.Online:
				t.Dot = 1
			case it.Offline:
				t.Dot = 2
			}
			if it.Open != nil {
				t.Sub = conv(it.Open())
			}
			if it.Do != nil {
				next++
				actions[next] = it.Do
				t.ID = next
			}
			out = append(out, t)
		}
		return out
	}
	a.tray.mu.Lock()
	quit := a.tray.quit
	a.tray.mu.Unlock()
	items := append(conv(a.TrayItems(gui.ShowWindow)), conv([]menu.Item{
		{Text: lang.T(lang.TrayOpen), Do: gui.ShowWindow},
		{},
		{Text: lang.T(lang.TrayQuit), Do: func() {
			if quit != nil {
				quit()
			}
		}},
	})...)
	a.tray.mu.Lock()
	a.tray.actions = actions
	a.tray.mu.Unlock()
	gui.SetTray(true, items, a.trayPick)
}

// trayPick does what a menu item chosen does.
func (a *trayApp) trayPick(id int) {
	a.tray.mu.Lock()
	f := a.tray.actions[id]
	a.tray.mu.Unlock()
	if f != nil {
		f()
	}
}

// iconItem is the settings' choice of where Say's icon lives (where the
// tray is to be had, in the window).
func (a *trayApp) iconItem() []menu.Item {
	if !gui.TrayAvailable() || !ui.PixelMode() {
		return nil
	}
	return []menu.Item{{Key: "icon", Text: lang.T(lang.HomeIcon), Open: func() []menu.Item {
		on := a.trayOn()
		return []menu.Item{
			{Key: "dock", Text: lang.T(lang.HomeInDock), Tick: !on, Start: !on, Do: func() { a.setTray(false) }},
			{Key: "tray", Text: lang.T(lang.HomeInTray), Tick: on, Start: on, Do: func() { a.setTray(true) }},
			menu.BackItem(), menu.CloseItem(),
		}
	}}}
}
