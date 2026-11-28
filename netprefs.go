package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/svanichkin/say/conf"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/network"
	"github.com/svanichkin/say/ui"
)

// The network's switches in the settings (and the tray's Settings): the
// local network (Yggdrasil's discovery of Say nodes in it, which shows them
// our local address) and P2P (direct links through the NATs, which show a
// peer in a call our public address). Kept beside the configuration
// (config.json: config-net.json); -nolan and -nodirect (and -ghost) turn
// them off for that run whatever is kept.

var netPrefs struct {
	sync.Mutex
	path      string
	LAN       bool `json:"lan"`
	Direct    bool `json:"direct"`
	forcedLAN bool // off by the command line
	forcedP2P bool
	onChange  []func()
}

// netPrefsPath is the file keeping them ("": no configuration).
func netPrefsPath(args []string) string {
	cfg := conf.ConfigPathFromArgs(args)
	if cfg == "" {
		return ""
	}
	return strings.TrimSuffix(cfg, filepath.Ext(cfg)) + "-net.json"
}

// loadNetPrefs reads them (both on when none are kept); noLAN, noDirect:
// the command line's.
func loadNetPrefs(path string, noLAN, noDirect bool) {
	netPrefs.Lock()
	defer netPrefs.Unlock()
	netPrefs.path, netPrefs.LAN, netPrefs.Direct = path, true, true
	netPrefs.forcedLAN, netPrefs.forcedP2P = noLAN, noDirect
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &netPrefs); err != nil {
			log.Printf("[net] %s: %v", path, err)
			netPrefs.LAN, netPrefs.Direct = true, true
		}
	}
}

// netLAN and netDirect are the switches as they take effect.
func netLAN() bool {
	netPrefs.Lock()
	defer netPrefs.Unlock()
	return netPrefs.LAN && !netPrefs.forcedLAN
}

func netDirect() bool {
	netPrefs.Lock()
	defer netPrefs.Unlock()
	return netPrefs.Direct && !netPrefs.forcedP2P
}

// setNetPref turns a switch, keeps it and applies it (network.SetLAN and
// SetDirect: the Yggdrasil node takes them as it starts; once it takes
// them as it runs, at once).
func setNetPref(lan bool, on bool) {
	netPrefs.Lock()
	if lan {
		netPrefs.LAN = on
	} else {
		netPrefs.Direct = on
	}
	path := netPrefs.path
	data, _ := json.Marshal(struct {
		LAN    bool `json:"lan"`
		Direct bool `json:"direct"`
	}{netPrefs.LAN, netPrefs.Direct})
	hooks := append([]func(){}, netPrefs.onChange...)
	netPrefs.Unlock()
	if path != "" {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			log.Printf("[net] the switches not kept: %v", err)
		}
	}
	network.SetLAN(netLAN())
	network.SetDirect(netDirect())
	for _, f := range hooks {
		f()
	}
}

// onNetPrefs is told when a switch turns (the tray's menu, built again).
func onNetPrefs(f func()) {
	netPrefs.Lock()
	netPrefs.onChange = append(netPrefs.onChange, f)
	netPrefs.Unlock()
}

// netItems are the switches as menu items: ✓ on, x off; Enter turns one.
// One the command line turned off stays off (Off: it blinks).
func netItems() []ui.HomeItem {
	netPrefs.Lock()
	forcedLAN, forcedP2P := netPrefs.forcedLAN, netPrefs.forcedP2P
	netPrefs.Unlock()
	lan, p2p := netLAN(), netDirect()
	lm, lc := ui.OnOff(lan)
	pm, pc := ui.OnOff(p2p)
	return []ui.HomeItem{
		{Key: "lan", Text: lang.T(lang.HomeLAN), Mark: lm, MarkColour: lc, Off: forcedLAN, Do: func() { setNetPref(true, !lan) }},
		{Key: "p2p", Text: lang.T(lang.HomeP2P), Mark: pm, MarkColour: pc, Off: forcedP2P, Do: func() { setNetPref(false, !p2p) }},
	}
}
