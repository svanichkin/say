package core

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/svanichkin/say/conf"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/ui"
)

// The settings' switches (and the tray's Settings): the menus' sounds; the
// local network (Yggdrasil's discovery of Say nodes in it, which shows them
// our local address) and P2P (direct links through the NATs, which show a
// peer in a call our public address). Kept beside the configuration
// (config.json: config-net.json); -nolan and -nodirect (and -ghost) turn
// them off for that run whatever is kept.

var netPrefs struct {
	sync.Mutex
	path       string
	LAN        bool `json:"lan"`
	Direct     bool `json:"direct"`
	MenuSounds bool `json:"menu_sounds"`
	forcedLAN  bool // off by the command line
	forcedP2P  bool
	onChange   []func()
}

// PrefsPath is the file keeping them ("": no configuration).
func PrefsPath(args []string) string {
	cfg := conf.ConfigPathFromArgs(args)
	if cfg == "" {
		return ""
	}
	return strings.TrimSuffix(cfg, filepath.Ext(cfg)) + "-net.json"
}

// LoadPrefs reads them (both on when none are kept); noLAN, noDirect:
// the command line's.
func LoadPrefs(path string, noLAN, noDirect bool) {
	netPrefs.Lock()
	defer netPrefs.Unlock()
	netPrefs.path, netPrefs.LAN, netPrefs.Direct, netPrefs.MenuSounds = path, true, true, true
	netPrefs.forcedLAN, netPrefs.forcedP2P = noLAN, noDirect
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &netPrefs); err != nil {
			log.Printf("[net] %s: %v", path, err)
			netPrefs.LAN, netPrefs.Direct, netPrefs.MenuSounds = true, true, true
		}
	}
}

// LAN and Direct are the switches as they take effect.
func LAN() bool {
	netPrefs.Lock()
	defer netPrefs.Unlock()
	return netPrefs.LAN && !netPrefs.forcedLAN
}

// MenuSounds reports whether the menus make their sounds.
func MenuSounds() bool {
	netPrefs.Lock()
	defer netPrefs.Unlock()
	return netPrefs.MenuSounds
}

func Direct() bool {
	netPrefs.Lock()
	defer netPrefs.Unlock()
	return netPrefs.Direct && !netPrefs.forcedP2P
}

// The switches (setPref).
const (
	prefLAN = iota
	prefDirect
	prefMenuSounds
)

// setPref turns a switch, keeps it and applies it: the local network and
// P2P are what a call may turn on (call_links.go); a call in progress
// takes them at once.
func setPref(which int, on bool) {
	netPrefs.Lock()
	switch which {
	case prefLAN:
		netPrefs.LAN = on
	case prefDirect:
		netPrefs.Direct = on
	case prefMenuSounds:
		netPrefs.MenuSounds = on
	}
	path := netPrefs.path
	data, _ := json.Marshal(struct {
		LAN        bool `json:"lan"`
		Direct     bool `json:"direct"`
		MenuSounds bool `json:"menu_sounds"`
	}{netPrefs.LAN, netPrefs.Direct, netPrefs.MenuSounds})
	hooks := append([]func(){}, netPrefs.onChange...)
	netPrefs.Unlock()
	if path != "" {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			log.Printf("[net] the switches not kept: %v", err)
		}
	}
	for _, f := range hooks { // a call in progress takes them at once (call_links.go)
		f()
	}
}

// OnPrefs is told when a switch turns (the tray's menu, built again).
func OnPrefs(f func()) {
	netPrefs.Lock()
	netPrefs.onChange = append(netPrefs.onChange, f)
	netPrefs.Unlock()
}

// PrefItems are the switches as menu items: ✓ on, x off; Enter turns one.
// One the command line turned off stays off (Off: it blinks).
func PrefItems() []ui.HomeItem {
	netPrefs.Lock()
	forcedLAN, forcedP2P := netPrefs.forcedLAN, netPrefs.forcedP2P
	netPrefs.Unlock()
	lan, p2p, snd := LAN(), Direct(), MenuSounds()
	lm, lc := ui.OnOff(lan)
	pm, pc := ui.OnOff(p2p)
	sm, sc := ui.OnOff(snd)
	return []ui.HomeItem{
		{Key: "sounds", Text: lang.T(lang.HomeMenuSounds), Mark: sm, MarkColour: sc, Do: func() { setPref(prefMenuSounds, !snd) }},
		{Key: "lan", Text: lang.T(lang.HomeLAN), Mark: lm, MarkColour: lc, Off: forcedLAN, Do: func() { setPref(prefLAN, !lan) }},
		{Key: "p2p", Text: lang.T(lang.HomeP2P), Mark: pm, MarkColour: pc, Off: forcedP2P, Do: func() { setPref(prefDirect, !p2p) }},
	}
}
