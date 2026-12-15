package menus

import (
	"os"

	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/contacts"
)

// A say: link (say://[201::1]:7777, as cards keep a device's address) or a
// card's file (.vcf) opened in Say: the system hands it to the app, the app
// to these.

// OpenLink opens a say: link: a device in the book at its address, the card
// of the person (known: true); an address no one in the book has, its
// address in the Call tab's field with that tab shown, ready to call (the
// address, for a look with a field of its own: OpenURL's).
func (a *homeApp) OpenLink(link string) (contacts.Device, bool, error) {
	d, err := contacts.ParseDevice(link) // label@address, the address in Braille too
	if err != nil {
		return contacts.Device{}, false, err
	}
	host := d.Host
	sn := a.Store().Snapshot()
	show := func(keys []string) (contacts.Device, bool, error) {
		a.mu.Lock()
		a.dialed = "" // the card shown: no address left in the Call tab's field
		a.mu.Unlock()
		menu.Get().GoTo(keys)
		return d, true, nil
	}
	if sn.Me != nil && sn.Me.Has(host) {
		return show([]string{"contacts", "me"})
	}
	for _, p := range sn.People {
		if p.Has(host) {
			return show([]string{"contacts", "p:" + p.UID})
		}
	}
	a.mu.Lock()
	a.dialed = d.Named() // the address with its label, Braille read
	a.mu.Unlock()
	menu.Get().GoTo([]string{"dial"}) // the Call tab, the field chosen (its own column's item: no column)
	return d, false, nil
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
	menu.Get().GoTo([]string{"contacts", "pending", "pending:" + from})
	return nil
}
