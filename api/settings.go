package api

import (
	"errors"
	"github.com/svanichkin/say/contacts"
	"path/filepath"
	"sync"

	"github.com/svanichkin/say/core"
	"github.com/svanichkin/say/ghost"
	"github.com/svanichkin/say/network/tcp"
	"github.com/svanichkin/say/network/udp"
)

// Settings is how Say's core runs: where its files are, the calls' sound
// and picture. A computer's come from its command line and configuration;
// a phone's are PhoneSettings. Configure takes them, before Start.
type Settings struct {
	// Key is the file keeping the node's key: Say's address is for good.
	Key string
	// Prefs is the file of the settings' switches (Local network, P2P).
	Prefs string
	// Verbose: the node's own log too.
	Verbose bool
	// Version is told to the peer in the handshake.
	Version string

	// AudioCodec: opus, amrnb or g722.
	AudioCodec string
	// Microphone: our voice is sent (off: only the peer's is heard).
	Microphone bool
	// SystemVoice: the system's voice processing (its echo cancelling).
	SystemVoice bool

	// VideoCodec: smooth (pixels) or say (cells); VideoQ and VideoQMax
	// the smooth coder's quality on a path with trouble and on a clean
	// one (0: its own).
	VideoCodec           string
	VideoQ, VideoQMax    int
	MaxVideoFPS          int // 0: no cap
	VideoHold, VideoBand int // the cells' hold threshold, the band's rows (0: one band)

	// Ghost: every call in ghost mode, with no direct link and no peering
	// in the local network (the peer never learns our IP address).
	Ghost bool
	// NoLAN, NoDirect: the local network's peering, the direct link off,
	// whatever the switches say.
	NoLAN, NoDirect bool

	// NetSim sends the media through a simulated bad path; HoldDebug shows
	// the cells held (both for testing).
	NetSim    string
	HoldDebug bool

	// Menu is the menu's settings file (StartMenu); Contacts the folder of
	// its cards ("": the one chosen in it, or the default), ContactsFixed
	// the app's own (a phone's: no other is chosen); Port the contacts'
	// port when a card gives none.
	Menu          string
	Contacts      string
	ContactsFixed bool
	Port          int
}

// PhoneSettings are a phone's, its files in dir (the app's own folder),
// the contacts in contactsDir (a folder of vCards the user reaches, the
// Files app's): the system's voice processing (its echo cancelling, as
// FaceTime's), the smooth coder's pixels.
func PhoneSettings(dir, contactsDir string) *Settings {
	return &Settings{
		Menu:          filepath.Join(dir, "config.json"),
		Contacts:      contactsDir,
		ContactsFixed: true,
		Port:          contacts.DefaultPort,
		Key:           filepath.Join(dir, "ygg.json"),
		Prefs:         filepath.Join(dir, "config-net.json"),
		Version:       Version,
		AudioCodec:    "amrnb",
		Microphone:    true,
		SystemVoice:   true,
		VideoCodec:    "smooth",
		VideoHold:     13,
	}
}

var (
	settingsMu sync.Mutex
	settings   *Settings // Configure's, nil before
)

// Configure sets how the core runs (s), before Start and StartMenu: an unknown codec or
// path simulation is an error (Say does not start).
func Configure(s *Settings) error {
	if s == nil {
		return errors.New("say: no settings")
	}
	if err := udp.SetAudioCodec(s.AudioCodec); err != nil {
		return err
	}
	if err := udp.SetVideoCodec(s.VideoCodec, s.VideoQ, s.VideoQMax); err != nil {
		return err
	}
	if err := udp.SetNetSim(s.NetSim); err != nil {
		return err
	}
	udp.Configure(true, true)
	udp.SetMicrophone(s.Microphone)
	udp.SetSystemVoice(s.SystemVoice)
	udp.SetMaxVideoFPS(s.MaxVideoFPS)
	udp.SetVideoShapeHold(s.VideoHold)
	udp.SetVideoBandRows(s.VideoBand)
	udp.SetVideoHoldDebug(s.HoldDebug)
	tcp.SetLocalInfo(s.Version, s.AudioCodec) // the handshake: our version, the codec we send
	tcp.SetGhostAlways(s.Ghost)
	tcp.SetGhostMemory(ghost.For, ghost.SetFor) // ghost mode remembered by address
	// The switches, the settings' own off over them; ghost mode hides our
	// IP address. They take effect during calls; at rest both are off.
	core.LoadPrefs(s.Prefs, s.NoLAN || s.Ghost, s.NoDirect || s.Ghost)
	c := *s
	settingsMu.Lock()
	settings = &c
	settingsMu.Unlock()
	stopMenu() // a menu made before was the old settings': StartMenu makes it anew
	menuMu.Lock()
	menuApp = nil
	menuMu.Unlock()
	return nil
}

// configured is Configure's settings (nil before).
func configured() *Settings {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	return settings
}
