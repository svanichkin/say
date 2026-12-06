package home

import (
	"github.com/svanichkin/say/core/menu"
	"github.com/svanichkin/say/device"
	"github.com/svanichkin/say/ghost"
	"github.com/svanichkin/say/lang"
)

// TrayItems is the menu as Say's tray shows it (its icon's menu): the
// people, each device opening the two ways to call it (show is done
// before a call: the window shown); our addresses (chosen: copied); the
// settings' switches. An item with no Text is a separator; Off: not to be
// chosen; Tick: checked; Online and Offline: a green or red dot. The tray
// adds its own items after (open the window, quit).
func (a *App) TrayItems(show func()) []menu.Item {
	sn := a.store.Snapshot()
	var items []menu.Item
	for _, p := range sortedPeople(sn, sn.People) {
		var sub []menu.Item
		for _, d := range p.Devices {
			d := d
			callable := d.Host != sn.Self && !a.deviceOffline(d.Host)
			// a device opens the two ways to call it, the one made last ticked
			last := ghost.For(d.Host)
			calls := []menu.Item{
				{Text: lang.T(lang.CallPlain), Off: !callable, Tick: !last, Do: func() { show(); a.Call(d, false) }},
				{Text: lang.T(lang.CallGhost), Off: !callable, Tick: last, Do: func() { show(); a.Call(d, true) }},
			}
			online := a.deviceOnline(d.Host)
			sub = append(sub, menu.Item{
				Text: lang.T(lang.HomeCallOn, labelText(d)), Off: !callable,
				Online: online, Offline: !online && d.Host != sn.Self,
				Open: func() []menu.Item { return calls },
			})
		}
		online := a.personOnline(p, sn.Self)
		s := sub
		items = append(items, menu.Item{Text: p.Display(sn.Display), Off: len(sub) == 0,
			Online: online, Offline: !online && a.personOffline(p, sn.Self),
			Open: func() []menu.Item { return s }})
	}
	if len(items) > 0 {
		items = append(items, menu.Item{}) // a separator
	}
	// Our addresses, as in the menu's "My addresses": this Say's and our
	// card's other devices', each with its label; chosen, it is copied.
	if mine := myAddresses(sn); len(mine) > 0 {
		var sub []menu.Item
		for _, m := range mine {
			addr := m.addr
			sub = append(sub, menu.Item{Text: m.text(), Do: func() { device.CopyToClipboard(addr) }})
		}
		items = append(items, menu.Item{Text: lang.T(lang.HomeMyAddresses), Open: func() []menu.Item { return sub }}, menu.Item{})
	}
	// The settings: the network's switches and the menu's sounds, ticked
	// when on.
	var settings []menu.Item
	for _, it := range append(NetItems(), soundsItem()) {
		settings = append(settings, menu.Item{Text: it.Text, Off: it.Off, Tick: it.Mark == "✓", Do: it.Do})
	}
	return append(items, menu.Item{Text: lang.T(lang.HomeSettings), Open: func() []menu.Item { return settings }}, menu.Item{})
}
