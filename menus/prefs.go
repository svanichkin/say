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
	Off    bool `json:"sounds_off"`
}

// loadSounds reads the switch beside the settings' file cfg (once for
// each file).
func loadSounds(cfg string) {
	sounds.Lock()
	defer sounds.Unlock()
	if cfg == "" || sounds.loaded && sounds.path == strings.TrimSuffix(cfg, filepath.Ext(cfg))+"-menu.json" {
		return
	}
	sounds.loaded, sounds.Off = true, false // on, until a file says not
	base := strings.TrimSuffix(cfg, filepath.Ext(cfg))
	sounds.path = base + "-menu.json"
	if data, err := os.ReadFile(sounds.path); err == nil {
		if err := json.Unmarshal(data, &sounds); err != nil {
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
	path := sounds.path
	data, _ := json.Marshal(struct {
		Off bool `json:"sounds_off"`
	}{sounds.Off})
	sounds.Unlock()
	if path != "" {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			log.Printf("[menu] the sounds' switch not kept: %v", err)
		}
	}
	menu.Refresh()
}
