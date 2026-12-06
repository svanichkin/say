package home

import (
	"github.com/svanichkin/say/contacts"
	"github.com/svanichkin/say/core/menu"
	"github.com/svanichkin/say/ghost"
	"github.com/svanichkin/say/lang"
)

// How a call is made: after a device or an address is chosen to call, a
// column of two, «Позвонить» and «Позвонить в режиме призрака», the one
// made last with that address chosen first. In ghost mode our voice is
// masked (package ghost), no direct link is asked (the peer learns only our
// Yggdrasil address) and nothing of us is sent: no name, no version, no
// card (network/tcp).

// callModeMenu is the column of the two ways to call d.
func (a *App) callModeMenu(d contacts.Device) []menu.Item {
	// once a way is chosen, the address typed is done with
	call := func(ghostMode bool) {
		a.mu.Lock()
		a.typed = nil
		a.mu.Unlock()
		a.Call(d, ghostMode)
	}
	last := ghost.For(d.Host)
	return []menu.Item{
		{Key: "plain", Text: lang.T(lang.CallPlain), Icon: "phone", Start: !last, Do: func() { call(false) }},
		{Key: "ghost", Text: lang.T(lang.CallGhost), Icon: "ghost", Start: last, Do: func() { call(true) }},
		back(), closeItem(),
	}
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
