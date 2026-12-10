package menus

import (
	"os"

	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/contacts"
)

// A say: link (say:[201::1]:7777, as cards keep a device's address) or a
// card's file (.vcf) opened in Say: the system hands it to the app, the app
// to these.

// ShowAddress opens the card of the person with a device at the link's
// address (true); an address no one in the book has: false, nothing done
// (the screen offers to call it its way: OfferCall, a phone's own field).
func (a *homeApp) ShowAddress(link string) (contacts.Device, bool, error) {
	host, port, err := contacts.ParseAddr(link)
	if err != nil {
		return contacts.Device{}, false, err
	}
	d := contacts.Device{Host: host, Port: port}
	sn := a.Store().Snapshot()
	if sn.Me != nil && sn.Me.Has(host) {
		menu.Get().BackTo("contacts")
		menu.Get().Descend([]string{"contacts", "me"})
		return d, true, nil
	}
	for _, p := range sn.People {
		if p.Has(host) {
			menu.Get().BackTo("contacts")
			menu.Get().Descend([]string{"contacts", "p:" + p.UID + p.Name()})
			return d, true, nil
		}
	}
	return d, false, nil
}

// OfferCall shows the ways to call d from the first column (as an address
// typed there).
func (a *homeApp) OfferCall(d contacts.Device) {
	menu.Get().BackTo("contacts")
	a.chooseMode(d)
}

// OpenCard takes the card in the file at path (a .vcf opened in Say) among
// the pending ones and opens it there: confirm it, add it to someone, or
// delete it.
func (a *homeApp) OpenCard(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	from, err := a.Store().ReceivedFile(data)
	if err != nil {
		return err
	}
	menu.Get().BackTo("contacts")
	menu.Get().Descend([]string{"contacts", "pending", "pending:" + from})
	return nil
}
