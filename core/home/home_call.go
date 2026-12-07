package home

import (
	"github.com/svanichkin/say/contacts"
	"github.com/svanichkin/say/core/menu"
	"github.com/svanichkin/say/ghost"
	"github.com/svanichkin/say/lang"
)

// How a call is made: after a device or an address is chosen to call, a
// column of «Позвонить» (a voice call), «Видеозвонок» and the switch «Режим
// призрака» (✓ on, x off: a call either way in it, or not), the way made
// last with that address chosen first, the switch as it was left for it. A
// voice call starts with both cameras off (network/tcp: video=0). In ghost
// mode our voice is masked (package ghost), our eyes covered, no direct
// link is asked (the peer learns only our Yggdrasil address) and nothing
// of us is sent: no name, no version, no card (network/tcp).

// Way is how a call is made: with video or not (ghost mode apart, kept for
// each address: ghost.For).
type Way int

const (
	Voice Way = iota // a voice call: the cameras off at first
	Video            // a video call
)

// wayItems are the ways to call, a menu's items: call is made the way
// chosen; last, the way of the call made last, chosen first (start: one is
// chosen as the menu opens); inGhost, the switch of ghost mode, ghostTo
// turns it; off: none to call.
func wayItems(last Way, inGhost, start, off bool, call func(Way), ghostTo func(bool)) []menu.Item {
	mark, colour := menu.OnOff(inGhost)
	return []menu.Item{
		{Key: "plain", Text: lang.T(lang.CallPlain), Icon: "phone", Off: off, Start: start && last == Voice, Do: func() { call(Voice) }},
		{Key: "video", Text: lang.T(lang.CallVideo), Icon: "video", Off: off, Start: start && last == Video, Do: func() { call(Video) }},
		{Key: "ghost", Text: lang.T(lang.HomeGhost), Mark: mark, MarkColour: colour, Off: off, Do: func() { ghostTo(!inGhost) }},
	}
}

// lastWay is how the call with host was made last (a video call at first).
func (a *App) lastWay(host string) Way {
	if a.store.VoiceCall(host) {
		return Voice
	}
	return Video
}

// personGhost reports whether the switch of ghost mode is on for the
// person (their card's turns it for all their devices): on for any of
// them.
func (a *App) personGhost(uid string) bool {
	p := a.store.Snapshot().ByUID(uid)
	if p == nil {
		return false
	}
	for _, d := range p.Devices {
		if ghost.For(d.Host) {
			return true
		}
	}
	return false
}

// callModeMenu is the column of the ways to call d.
func (a *App) callModeMenu(d contacts.Device) []menu.Item {
	// once a way is chosen, the address typed is done with
	call := func(w Way) {
		a.mu.Lock()
		a.typed = nil
		a.mu.Unlock()
		a.Call(d, w)
	}
	ghostTo := func(on bool) { ghost.SetFor(d.Host, on) }
	return append(wayItems(a.lastWay(d.Host), ghost.For(d.Host), true, false, call, ghostTo), menu.BackItem(), menu.CloseItem())
}

// chooseMode opens the way to call an address typed or pasted: it shows on
// the first column under the field, opened at once.
func (a *App) chooseMode(d contacts.Device) {
	a.mu.Lock()
	a.typed = &d
	a.mu.Unlock()
	menu.Get().OpenKey("typed")
}

// typedItem is the address typed or pasted, opening the way to call it
// (false: none).
func (a *App) typedItem() (menu.Item, bool) {
	a.mu.Lock()
	d := a.typed
	a.mu.Unlock()
	if d == nil {
		return menu.Item{}, false
	}
	dd := *d
	return menu.Item{Key: "typed", Text: dd.Shown(), Open: func() []menu.Item { return a.callModeMenu(dd) }}, true
}
