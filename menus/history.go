package menus

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/svanichkin/say/internal/actions"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/contacts"
	"github.com/svanichkin/saycore/core/app"
)

// The history of calls (saycore's contacts.ReadCalls: a file a call, in
// a folder an address, the folder history in the folder of cards unless
// another was chosen): its column at the left of the first, a line a
// call, the newest first. Enter (a tap) calls back as the call was made;
// → (a system look's i) is the contact the address is on, else the card
// it sent waiting to be confirmed, else a new contact with the address.

// historyShown is how many calls the column shows, the newest.
const historyShown = 200

// historyItem is the history's item in the Call section (callItems): in
// Say's own look in the first column, in a system look at the Call tab's left.
func (a *homeApp) historyItem() menu.Item {
	return menu.Item{Key: "history", Text: lang.T(lang.HomeHistory), Short: lang.T(lang.HomeHistoryShort), Open: a.historyMenu}
}

// historyMenu is the calls, the newest first.
func (a *homeApp) historyMenu() []menu.Item {
	calls := a.History()
	if len(calls) > historyShown {
		calls = calls[:historyShown]
	}
	var items []menu.Item
	now := time.Now()
	for _, c := range calls {
		items = append(items, a.callLine(c, now))
	}
	if len(items) == 0 {
		items = append(items, menu.Item{Key: "none", Text: lang.T(lang.HomeHistoryNone)})
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// callLine is a call's line: ↙ (it called us) or ↗, who (their name in
// the book, else the address), when, how long or not answered. Enter calls
// the address back; → the contact it is on, the card waiting from it, or
// a new contact with it.
func (a *homeApp) callLine(c contacts.Call, now time.Time) menu.Item {
	sign := "↗ "
	switch {
	case c.From == "":
		sign = "" // no attributes: the way not known
	case c.Incoming():
		sign = "↙ "
	}
	name, p, _ := a.Store().PersonOf(c.Peer)
	if name == "" {
		name = c.Peer
	}
	how := contacts.Clock(c.Duration)
	if !c.Answered {
		how = lang.T(lang.HomeNotAnswered)
	}
	d := a.deviceAt(c.Peer)
	it := menu.Item{Key: "call:" + filepath.Base(filepath.Dir(c.Path)) + "/" + filepath.Base(c.Path),
		Text: sign + name + "  " + whenOf(c.At, now) + " · " + how,
		Do:   func() { actions.Current().Dial(func() { a.Call(d, a.LastWay(d.Host)) }) }}
	it.About = true
	switch pd := a.pendingAt(c.Peer); {
	case p != nil:
		uid := p.UID
		it.Open = func() []menu.Item { return a.personMenu(uid) }
	case pd != nil: // their card came in the call: to confirm
		it.Open = func() []menu.Item { return a.pendingCardMenu(pd) }
	default: // a new contact, the address on it
		it.Open, it.Leave = a.newPersonMenu, a.savePerson
		it.Enter = func() {
			a.newDraft("person")()
			dr := a.draftFor("person")
			a.mu.Lock()
			dr.devs = []*contacts.Device{&d}
			a.mu.Unlock()
		}
	}
	return it
}

// pendingAt is the card received from host waiting to be confirmed (nil:
// none).
func (a *homeApp) pendingAt(host string) *contacts.Pending {
	for _, pd := range a.Store().Snapshot().Pending {
		if strings.Trim(pd.From, "[]") == strings.Trim(host, "[]") {
			return pd
		}
	}
	return nil
}

// deviceAt is the device to call at host: the book's (its port), else the
// address alone.
func (a *homeApp) deviceAt(host string) contacts.Device {
	for _, p := range a.Store().Snapshot().All {
		for _, d := range p.Devices {
			if d.Host == host {
				return d
			}
		}
	}
	return contacts.Device{Host: host, Port: contacts.DefaultPort}
}

// whenOf is when a call was as its line tells it: the time today, the day
// and the time this year, else the date too.
func whenOf(at, now time.Time) string {
	switch {
	case at.Year() == now.Year() && at.YearDay() == now.YearDay():
		return at.Format("15:04")
	case at.Year() == now.Year():
		return at.Format("02.01 15:04")
	}
	return at.Format("02.01.2006 15:04")
}

// historyFolderItem is the history's folder in the contacts' settings (not
// where the folder of cards is the app's own: the history is in it).
func (a *homeApp) historyFolderItem() (menu.Item, bool) {
	if contacts.FolderFixed() {
		return menu.Item{}, false
	}
	dir := a.Store().HistoryDir()
	use := func(path string) {
		path = app.ExpandHome(path)
		if path == "" || path == dir {
			return
		}
		if err := a.Store().UseHistory(path); err != nil {
			api.LogV("[history] %s: %v", path, err)
		}
	}
	// Its name, the folder's path its value: Enter (the system's chooser of
	// folders where there is one) or → down the folders, as the cards'.
	return menu.Item{Key: "historydir", Text: tilde(dir), Name: lang.T(lang.HomeHistoryFolder),
		Field: &menu.Field{Placeholder: lang.T(lang.HomeHistoryFolder), Value: tilde(dir), Choose: "folder", Submit: use},
		Open:  func() []menu.Item { return a.browseTo(fsRoot(), dir, use, "historydir") }, Enter: func() {
			a.newBrowse()
			menu.Get().Descend(pathKeys(filepath.Dir(dir)))
		}}, true
}
