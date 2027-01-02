package menus

import (
	"strconv"

	"github.com/svanichkin/say/internal/actions"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/contacts"
	"github.com/svanichkin/saycore/core/app"
)

// How a call is made: after a device or an address is chosen to call, a
// column of «Позвонить» (a voice call), «Видеозвонок» and the switch «Режим
// призрака» (✓ on, x off: a call either way in it, or not), the way made
// last with that address chosen first, the switch as it was left for it. A
// voice call starts with both cameras off (network/tcp: video=0). In ghost
// mode our voice is masked (package ghost), our eyes covered, no direct
// link is asked (the peer learns only our Yggdrasil address) and nothing
// of us is sent: no name, no version, no card (network/tcp).

// wayItems are the ways to call, a menu's items: call is made the way
// chosen; last, the way of the call made last, chosen first (start: one is
// chosen as the menu opens); inGhost, the switch of ghost mode, ghostTo
// turns it, whoever is there or not; off: none to call.
func wayItems(last app.Way, inGhost, start, off bool, call func(app.Way), ghostTo func(bool)) []menu.Item {
	return []menu.Item{
		{Key: "plain", Text: lang.T(lang.CallPlain), Icon: "phone", Off: off, Start: start && last == app.Voice, Do: func() { call(app.Voice) }},
		{Key: "video", Text: lang.T(lang.CallVideo), Icon: "video", Off: off, Start: start && last == app.Video, Do: func() { call(app.Video) }},
		{Key: "ghost", Text: lang.T(lang.HomeGhost), State: menu.SwitchOf(inGhost), Do: func() { ghostTo(!inGhost) }},
	}
}

// cardWays keeps the ghost switch in the card and returns the two
// classic call icons for placement after any copy action.
func cardWays(items, ways []menu.Item, classic bool) (body, footer []menu.Item) {
	if !classic {
		ways[0].Apart = true
		return append(items, ways...), nil
	}
	for _, it := range ways {
		if it.State != "" {
			items = append(items, it)
			continue
		}
		it.Name, it.Text, it.Bottom = it.Text, "", true
		footer = append(footer, it)
	}
	return items, footer
}

// callModeMenu is the column of the ways to call d.
func (a *homeApp) callModeMenu(d contacts.Device) []menu.Item {
	items := a.serviceItems(d)
	// once a way is chosen, the address typed is done with
	call := func(w app.Way) {
		a.mu.Lock()
		a.clearServiceLocked()
		a.typed = nil
		a.mu.Unlock()
		actions.Current().Dial(func() { a.Call(d, w) })
	}
	ghostTo := func(on bool) {
		if on {
			a.mu.Lock()
			a.clearServiceLocked()
			a.mu.Unlock()
		}
		a.SetGhost(d.Host, on)
	}
	items = append(items, wayItems(a.LastWay(d.Host), a.Ghost(d.Host), true, false, call, ghostTo)...)
	return append(items, menu.BackItem(), menu.CloseItem())
}

// chooseMode opens the way to call an address typed or pasted: it shows
// under the field (the first column's, or the Call tab's), opened at once.
func (a *homeApp) chooseMode(devices []contacts.Device, raw string) {
	lookup := raw != "" && len(devices) == 1 && CanLookupService(raw)
	a.mu.Lock()
	a.clearServiceLocked()
	if lookup {
		a.lookupLocked(raw, devices[0])
	}
	a.typed = devices
	a.dialed = ""
	a.mu.Unlock()
	menu.Get().GoTo(a.callPath("typed"))
}

// typedItem is the address typed or pasted, opening the way to call it
// (false: none).
func (a *homeApp) typedItem() (menu.Item, bool) {
	a.mu.Lock()
	devices := a.typed
	a.mu.Unlock()
	if len(devices) == 0 {
		return menu.Item{}, false
	}
	if len(devices) == 1 {
		d := devices[0]
		return menu.Item{Key: "typed", Text: d.Shown(), Open: func() []menu.Item { return a.callModeMenu(d) }, Leave: func() {
			a.mu.Lock()
			defer a.mu.Unlock()
			if p := a.service; p != nil && p.target == d && p.loading {
				p.cancel()
				a.service = &serviceResult{target: d, raw: p.raw, cancel: func() {}}
			}
		}}, true
	}
	return menu.Item{Key: "typed", Text: lang.T(lang.HomeDevice), Open: func() []menu.Item {
		items := make([]menu.Item, 0, len(devices)+2)
		for i, d := range devices {
			items = append(items, menu.Item{Key: "target:" + strconv.Itoa(i), Text: d.Shown(), Open: func() []menu.Item { return a.callModeMenu(d) }})
		}
		return append(items, menu.BackItem(), menu.CloseItem())
	}}, true
}
