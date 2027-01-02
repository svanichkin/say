package menus

import (
	"encoding/json"
	"errors"
	"github.com/svanichkin/saycore/core"
	"github.com/svanichkin/saycore/prefs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/svanichkin/say/menus/menu"
)

// The menus' sounds (the settings' switch, the tray's too): on until
// turned off, kept beside the core's settings (config.json:
// config-menu.json). Where the core kept it before (config-net.json:
// menu_sounds) is read while there is no file of its own yet.
var sounds struct {
	sync.Mutex
	path    string
	Edited  map[string]int64 `json:"edited,omitempty"`
	Classic bool             `json:"classic,omitempty"`
	loaded  bool
	Off     bool       `json:"sounds_off"`
	Lookup  bool       `json:"lookup_services,omitempty"`
	Pins    []shortcut `json:"service_shortcuts,omitempty"`
}

// loadSounds reads the switch beside the settings' file cfg (once for
// each file).
func loadSounds(cfg string) {
	sounds.Lock()
	defer sounds.Unlock()
	if cfg == "" {
		sounds.Edited = nil
		sounds.Classic = false
		sounds.loaded = false
		sounds.path = ""
		sounds.Lookup = false
		sounds.Pins = nil
		return
	}
	if sounds.loaded && sounds.path == strings.TrimSuffix(cfg, filepath.Ext(cfg))+"-menu.json" {
		return
	}
	sounds.Pins = nil
	sounds.Edited = nil
	sounds.Classic = false
	sounds.loaded, sounds.Off, sounds.Lookup = true, false, false // on, until a file says not
	base := strings.TrimSuffix(cfg, filepath.Ext(cfg))
	sounds.path = base + "-menu.json"
	if data, err := os.ReadFile(sounds.path); err == nil {
		if err := json.Unmarshal(data, &sounds); err != nil {
			sounds.Lookup = false
			sounds.Pins = nil
			log.Printf("[menu] %s: %v", sounds.path, err)
		}
		return
	}
	var old struct {
		MenuSounds *bool `json:"menu_sounds"`
	}
	if data, err := os.ReadFile(base + "-net.json"); err == nil && json.Unmarshal(data, &old) == nil && old.MenuSounds != nil {
		sounds.Off = !*old.MenuSounds
	}
}

// MenuSounds reports whether the menus make their sounds.
func MenuSounds() bool {
	sounds.Lock()
	defer sounds.Unlock()
	return !sounds.Off
}

// SetMenuSounds turns the menus' sounds on or off and keeps it; every
// screen shows it.
func SetMenuSounds(on bool) { changeMenu("sounds", func() { sounds.Off = !on }) }

func ServiceLookupEnabled() bool {
	sounds.Lock()
	defer sounds.Unlock()
	return sounds.Lookup
}

func setServiceLookup(on bool) { changeMenu("lookup", func() { sounds.Lookup = on }) }

func changeMenu(k string, change func()) {
	prefs.Lock.Lock()
	sounds.Lock()
	change()
	saveMenuPrefs(k)
}

// Called with both locks held. Do not refresh a window under either lock.
func saveMenuPrefs(k string) {
	err := writeMenuLocked(k, prefs.Next(sounds.Edited[k]))
	sounds.Unlock()
	prefs.Lock.Unlock()
	if err != nil {
		log.Printf("[menu] settings not kept: %v", err)
	}
	prefs.Changed()
	menu.Refresh()
}
func writeMenuLocked(k string, at int64) error {
	if sounds.Edited == nil {
		sounds.Edited = map[string]int64{}
	}
	sounds.Edited[k] = at
	if sounds.path == "" {
		return nil
	}
	data, err := json.Marshal(&sounds)
	if err != nil {
		return err
	}
	return os.WriteFile(sounds.path, data, 0600)
}

func menuPreferences() prefs.Store {
	groups := core.NetworkPreferences()
	for _, k := range []string{"sounds", "lookup", "shortcuts", "classic"} {
		groups[k] = prefs.Group{Read: func() ([]byte, time.Time, error) {
			sounds.Lock()
			defer sounds.Unlock()
			var value any
			legacy := false
			switch k {
			case "sounds":
				value = !sounds.Off
				legacy = sounds.Off
			case "lookup":
				value = sounds.Lookup
				legacy = sounds.Lookup
			case "shortcuts":
				value = append([]shortcut{}, sounds.Pins...)
				legacy = len(sounds.Pins) > 0
			case "classic":
				value = sounds.Classic
			}
			at := sounds.Edited[k]
			if at == 0 && legacy {
				at = 1
			}
			b, e := json.Marshal(value)
			return b, prefs.Stamp(at), e
		}, Apply: func(b []byte, at time.Time) error {
			var pins []shortcut
			if k == "shortcuts" {
				if json.Unmarshal(b, &pins) != nil || pins == nil || len(pins) > 32 {
					return errors.New("invalid service shortcuts")
				}
				for _, item := range pins {
					if !item.valid() {
						return errors.New("invalid shortcut")
					}
				}
			} else if string(b) != "true" && string(b) != "false" {
				return errors.New("invalid switch")
			}
			on := string(b) == "true"
			sounds.Lock()
			if sounds.Edited[k] > at.UnixMilli() {
				sounds.Unlock()
				return nil
			}
			oldOff, oldLookup, oldClassic, oldPins, prev := sounds.Off, sounds.Lookup, sounds.Classic, sounds.Pins, sounds.Edited[k]
			switch k {
			case "sounds":
				sounds.Off = !on
			case "lookup":
				sounds.Lookup = on
			case "classic":
				sounds.Classic = on
			case "shortcuts":
				sounds.Pins = pins
			}
			err := writeMenuLocked(k, at.UnixMilli())
			if err != nil {
				sounds.Off, sounds.Lookup, sounds.Classic, sounds.Pins, sounds.Edited[k] = oldOff, oldLookup, oldClassic, oldPins, prev
			}
			sounds.Unlock()
			if k == "classic" && err == nil {
				go applySharedLook()
			}
			return err
		}}
	}
	return prefs.Store{Groups: groups, Refresh: menu.Refresh}
}

func applySharedLook() {
	menuMu.Lock()
	get, set := menuHooks.Look, menuHooks.SetLook
	menuMu.Unlock()
	if get == nil || set == nil {
		return
	}
	sounds.Lock()
	classic, chosen := sounds.Classic, sounds.Edited["classic"] > 0
	sounds.Unlock()
	if active, available := get(); chosen && available && active != classic {
		set(classic)
	}
}
func chooseLook(set func(bool), classic bool) {
	set(classic)
	changeMenu("classic", func() { sounds.Classic = classic })
}
