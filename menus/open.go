package menus

import (
	"fmt"
	"net"
	"os"
	"strings"

	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/contacts"
)

// A say: link (say://[201::1]:7777, as cards keep a device's address) or a
// card's file (.vcf) opened in Say: the system hands it to the app, the app
// to these.

// OpenLink opens a choice of targets for a multi-device invitation. For
// a single address it shows the matching card or fills the dial field.
// A true result means navigation has already been handled.
func (a *homeApp) OpenLink(link string) (contacts.Device, bool, error) {
	if a.openPair(link) {
		return contacts.Device{}, true, nil
	}
	devices, err := a.takeInvite(link) // the address in Braille too; an invitation's pass kept
	if err != nil {
		return contacts.Device{}, false, err
	}
	if len(devices) > 1 {
		a.chooseMode(devices, "")
		return contacts.Device{}, true, nil
	}
	d := devices[0]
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
	a.dialed = d.Shown() // the address, Braille read
	a.mu.Unlock()
	menu.Get().GoTo(a.callPath("dial")) // the Call tab, the field chosen (its own column's item: no column)
	return d, false, nil
}

// Additional addresses are optional, after the name and before the
// portrait. Linked devices validate the same invitation after sync.
func (a *homeApp) takeInvite(s string) ([]contacts.Device, error) {
	devices, pass, err := contacts.ParseInviteTargets(s)
	if err != nil {
		return nil, err
	}
	if pass != nil {
		if err := a.Store().KeepInvitation(devices, pass); err != nil {
			return nil, err
		}
	}
	return devices, nil
}

// WithoutPass is a link opened, for a log: an invitation's pass left out.
func WithoutPass(link string) string { return contacts.WithoutPass(link) }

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

// CommandAddress reads the address given on the command line: an IPv6
// address, bare or [host]:port, or the address in Braille (its port in it
// or after it); its Port 0 when it names none. Anything else is an error: a
// link, label@, IPv4, a host name.
func CommandAddress(s string) (contacts.Device, error) {
	s = strings.TrimSpace(s)
	if ip := net.ParseIP(strings.Trim(s, "[]")); ip != nil { // [host] or host: no port
		if ip.To4() != nil {
			return contacts.Device{}, fmt.Errorf("%q: IPv4", s)
		}
		return contacts.Device{Host: ip.String()}, nil
	}
	if strings.HasPrefix(strings.ToLower(s), "say:") {
		return contacts.Device{}, fmt.Errorf("%q: a link", s)
	}
	d, err := contacts.ParseDevice(s) // [host]:port, or Braille
	if err == nil && net.ParseIP(d.Host).To4() != nil {
		err = fmt.Errorf("%q: IPv4", s)
	}
	return d, err
}
