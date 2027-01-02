package menus

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/svanichkin/say/menus/menu"
)

// The menus' sounds (the settings' switch, the tray's too): on until
// turned off, kept beside the core's settings (config.json:
// config-menu.json). Where the core kept it before (config-net.json:
// menu_sounds) is read while there is no file of its own yet.
var sounds struct {
	sync.Mutex
	path   string
	loaded bool
	Off    bool       `json:"sounds_off"`
	Lookup bool       `json:"lookup_services,omitempty"`
	Pins   []shortcut `json:"service_shortcuts,omitempty"`
}

// loadSounds reads the switch beside the settings' file cfg (once for
// each file).
func loadSounds(cfg string) {
	sounds.Lock()
	defer sounds.Unlock()
	if cfg == "" {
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
func SetMenuSounds(on bool) {
	sounds.Lock()
	sounds.Off = !on
	saveMenuPrefs()
}

// ServiceLookupEnabled is a local, opt-in preference. It is not synchronized.
func ServiceLookupEnabled() bool {
	sounds.Lock()
	defer sounds.Unlock()
	return sounds.Lookup
}

func setServiceLookup(on bool) {
	sounds.Lock()
	sounds.Lookup = on
	saveMenuPrefs()
}

// Called with sounds locked. Serialize both switches together.
func saveMenuPrefs() {
	if sounds.path != "" {
		data, _ := json.Marshal(&sounds)
		if err := os.WriteFile(sounds.path, data, 0600); err != nil {
			log.Printf("[menu] settings not kept: %v", err)
		}
	}
	sounds.Unlock()
	menu.Refresh()
}
