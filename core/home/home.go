// Package home is Say's menu as a model (core/menu), whoever draws it: the
// contacts, an address to call, our addresses, the settings, ghost mode;
// who of the contacts is online (presence.go); the calls made from it.
package home

import (
	"context"
	"errors"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/svanichkin/say/contacts"
	"github.com/svanichkin/say/core"
	"github.com/svanichkin/say/core/menu"
	"github.com/svanichkin/say/device"
	"github.com/svanichkin/say/ghost"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/logs"
	"github.com/svanichkin/say/network/relay"
	"github.com/svanichkin/say/network/tcp"
	"github.com/svanichkin/say/tones"
)

// App is the menu over the address
// book (contacts.Store: it reads and writes, the menu draws its snapshots
// and asks it for changes), and the calls made from the menu.
type App struct {
	store *contacts.Store

	mu      sync.Mutex
	dial    func(ctx context.Context, ds []contacts.Device) error // calls devices at once (a person's); returns when the call is over
	calling context.CancelFunc
	typed   *contacts.Device // an address typed or pasted, its call's mode being chosen (home_call.go)

	browsed map[string]dirList // the folder and file choosers' folders, read once while open

	online map[string]bool // the devices whose Say answered last time, by host (presence.go)
	asked  map[string]bool // the devices asked last time
	// phones are the devices the relay wakes (presence.go): there, if
	// asleep, as the ones that answer; phonesKnown the ones it was asked
	// about (once each); phonesAt when it was asked without an answer.
	phones      map[string]bool
	phonesKnown map[string]bool
	phonesAt    time.Time
	// relayDial dials the relay over Yggdrasil (nil: the node not up yet).
	relayDial relay.DialFunc
	diag      diagState // the settings' Diagnostics
	hooks     Hooks     // the screen's own (SetHooks)
	// presenceKick asks now, not at the next round (askPresenceSoon).
	presenceKick chan struct{}

	// The forms' drafts, by form: they live while the form is open (it is
	// built again after every change), a new one each time it is entered.
	drafts map[string]*draft
}

// draftFor is the form's draft (made the first time).
func (a *App) draftFor(form string) *draft {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.drafts == nil {
		a.drafts = map[string]*draft{}
	}
	dr := a.drafts[form]
	if dr == nil {
		dr = &draft{}
		a.drafts[form] = dr
	}
	return dr
}

// newDraft starts the form afresh: entering it, and leaving it (made or
// not, what was typed does not stay to be shown).
func (a *App) newDraft(form string) func() {
	return func() {
		a.mu.Lock()
		delete(a.drafts, form)
		a.mu.Unlock()
	}
}

// Hooks are what a screen adds to the menu: Look, the choice of its look
// in the settings («Интерфейс»: Say's own, classic, or the system's),
// which is on (shown false: none offered now); SetLook, the one chosen.
type Hooks struct {
	Look    func() (classic, shown bool)
	SetLook func(classic bool)
}

// SetHooks gives the menu the screen's hooks.
func (a *App) SetHooks(h Hooks) {
	a.mu.Lock()
	a.hooks = h
	a.mu.Unlock()
}

// Store is the address book the menu draws.
func (a *App) Store() *contacts.Store { return a.store }

func New(configPath, contactsDir, self string, port int) *App {
	a := &App{presenceKick: make(chan struct{}, 1)}
	if err := ghost.Load(strings.TrimSuffix(configPath, filepath.Ext(configPath)) + "-ghost.json"); err != nil {
		log.Printf("[ghost] the voices: %v", err)
	}
	a.store = contacts.NewStore(contacts.SettingsPath(configPath), expandHome(contactsDir), kindLabel(), port, func() {
		menu.Refresh()
		a.askPresenceSoon() // the contacts came or changed: who of them is there
	})
	if self != "" {
		a.store.SetSelf(self)
	}
	menu.SetPhotos(a.store.Photo)
	return a
}

// avatar is the person's picture in the list: their card's, else their
// initials (nil: no card).
func avatar(p *contacts.Person) *menu.Avatar {
	if p == nil {
		return nil
	}
	return &menu.Avatar{UID: p.UID, Tag: p.PhotoTag(), Initials: p.Initials()}
}

// kindLabel is this device's label by its kind.
func kindLabel() string {
	switch device.Kind() {
	case "phone":
		return lang.T(lang.HomePhone)
	case "laptop":
		return lang.T(lang.HomeLaptop)
	}
	return lang.T(lang.HomeComputer)
}

func expandHome(p string) string {
	if strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, p[2:])
		}
	}
	return p
}

// setSelf is our address, once the node has it: it goes on our card.
func (a *App) SetSelf(addr string) { a.store.SetSelf(addr) }

// setDial is how calls are made, once the node is up and listening: to
// one device, or to a person's at once (the first to answer is the call).
func (a *App) SetDial(dial func(ctx context.Context, ds []contacts.Device) error) {
	a.mu.Lock()
	a.dial = dial
	a.mu.Unlock()
}

// nameOf is a caller's name in the address book ("": not there).
func (a *App) NameOf(host string) string { return a.store.NameOf(host) }

// PersonAt is whoever has a device at host, as a call's screen shows
// them: their name, the device's label and their picture ("", "", nil:
// not in the address book).
func (a *App) PersonAt(host string) (name, label string, av *menu.Avatar) {
	name, p, label := a.store.PersonOf(host)
	return name, label, avatar(p)
}

// noted records a call with host: its person comes up first next time.
func (a *App) Noted(host string) { a.store.Noted(host) }

// lookup is the address of a person (by name) for `say <name>`.
func (a *App) Lookup(name string) (contacts.Device, bool) { return a.store.Lookup(name) }

// call dials a device from the menu, the way w (kept for its address), in
// ghost mode if its switch is on for it: the status screen while it rings,
// the call, then the home screen again.
func (a *App) Call(d contacts.Device, w Way) {
	a.store.SetVoiceCall(d.Host, w == Voice)
	a.mu.Lock()
	dial := a.dial
	a.mu.Unlock()
	if dial != nil { // nil: the node not up yet
		inGhost := ghost.For(d.Host)
		a.Place(d, func(ctx context.Context, d contacts.Device) error {
			defer dialWay(w, inGhost)()
			return dial(ctx, []contacts.Device{d})
		})
	}
}

// dialWay makes our next HELLO say how the call is made (ghost mode: the
// voice and links follow it; a voice call: the cameras off), until done.
func dialWay(w Way, inGhost bool) (done func()) {
	tcp.SetCallGhost(inGhost)
	tcp.SetCallVoice(w == Voice)
	return func() {
		tcp.SetCallGhost(false)
		tcp.SetCallVoice(false)
	}
}

// CallPerson calls the person's devices at once, the way w (kept for each
// address), in ghost mode if its switch is on for them (personGhost): not
// this device, nor one not there; the first to answer is the call.
func (a *App) CallPerson(uid string, w Way) {
	ds := a.callable(uid)
	a.mu.Lock()
	dial := a.dial
	a.mu.Unlock()
	if dial == nil || len(ds) == 0 { // nil: the node not up yet
		return
	}
	for _, d := range ds {
		a.store.SetVoiceCall(d.Host, w == Voice)
	}
	inGhost := a.personGhost(uid)
	a.Place(ds[0], func(ctx context.Context, _ contacts.Device) error {
		defer dialWay(w, inGhost)()
		return dial(ctx, ds)
	})
}

// callable are the person's devices a call goes to: not this device, nor
// one asked and not there.
func (a *App) callable(uid string) []contacts.Device {
	sn := a.store.Snapshot()
	p := sn.ByUID(uid)
	if p == nil {
		return nil
	}
	var ds []contacts.Device
	for _, d := range p.Devices {
		if d.Host != sn.Self && !a.deviceOffline(d.Host) {
			ds = append(ds, d)
		}
	}
	return ds
}

// CancelDial gives up the call being dialled (its redials too), if any;
// the home screen comes back when the dial returns (api.HangUp).
func (a *App) CancelDial() {
	a.mu.Lock()
	cancel := a.calling
	a.mu.Unlock()
	if cancel != nil {
		log.Printf("[p2p] the call being dialled is given up")
		cancel()
	}
}

// place makes a call with dial (the menu's few tries, or the command
// line's redials until hung up), then shows the home screen again.
func (a *App) Place(d contacts.Device, dial func(ctx context.Context, d contacts.Device) error) {
	a.mu.Lock()
	if a.calling != nil {
		a.mu.Unlock()
		return // a call on
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.calling = cancel
	a.mu.Unlock()
	menu.Get().Show(false)
	menu.Get().DialCancel(cancel)
	go func() {
		err := dial(ctx, d)
		menu.Get().DialCancel(nil)
		a.mu.Lock()
		a.calling = nil
		a.mu.Unlock()
		cancel()
		if core.NotTaken(err) { // busy, declined, unanswered: the fail sound, home at once
			device.PlayTone(tones.Fail(), tones.Rate, false)
		}
		if err != nil && !errors.Is(err, context.Canceled) && !core.NotTaken(err) {
			log.Printf("[p2p] call to %s: %v", d.Addr(), err)
			time.Sleep(2 * time.Second) // the reason stays on the screen a moment
		}
		menu.Refresh()
		menu.Get().Show(true)
	}()
}

// paste is an address pasted on the home screen: it is called.
func (a *App) Paste(s string) {
	host, port, err := contacts.ParseAddr(s)
	if err != nil {
		return
	}
	a.chooseMode(contacts.Device{Host: host, Port: port})
}

// ---- the menu ----

// root is the first column: the contacts, an address to call, ours (to
// copy), the settings, quit. The contacts
// are where they were chosen, else the system's book or the usual folder
// (contacts.DefaultFolder); the system asks for its book the first time
// the contacts are opened.
func (a *App) Root() []menu.Item {
	items := []menu.Item{
		{Key: "contacts", Text: lang.T(lang.HomeContacts), Start: true, Open: a.contactsMenu, Enter: func() {
			if a.store.Snapshot().NeedAccess {
				go a.store.AskAccess()
			}
		}},
		// An address typed and Enter: how to call it (not an address: it blinks).
		{Key: "dial", Short: lang.T(lang.HomeDialTab), Field: &menu.Field{Placeholder: lang.T(lang.HomeDial), Submit: a.dialTyped}},
	}
	if it, ok := a.typedItem(); ok {
		items = append(items, it)
	}
	return append(items,
		menu.Item{Key: "settings", Text: lang.T(lang.HomeSettings), Open: a.settingsMenu},
		menu.CloseItem(),
	)
}

// dialTyped calls the address typed on the home screen.
func (a *App) dialTyped(v string) {
	host, port, err := contacts.ParseAddr(v)
	if err != nil {
		menu.Get().Blink("dial")
		return
	}
	a.chooseMode(contacts.Device{Host: host, Port: port})
}

// CallAddress calls an address typed in an app's own field (its call
// buttons beside it), the way w, in ghost mode or not (kept for it); not an
// address: an error.
func (a *App) CallAddress(s string, w Way, inGhost bool) error {
	host, port, err := contacts.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return err
	}
	ghost.SetFor(host, inGhost)
	a.Call(contacts.Device{Host: host, Port: port}, w)
	return nil
}

// contactsMenu: our card first, set apart from the people, add one.
func (a *App) contactsMenu() []menu.Item {
	sn := a.store.Snapshot()
	online, offline := a.personOnline(sn.Me, sn.Self), a.personOffline(sn.Me, sn.Self)
	// Our card: green or red by our other devices; this device alone on it, its grey ●.
	items := []menu.Item{{Key: "me", Text: myName(sn), Online: online, Offline: offline, Here: sn.Me != nil && !online && !offline, Open: a.myMenu, Avatar: avatar(sn.Me)}}
	for i, p := range sortedPeople(sn, sn.People) {
		p := p
		it := menu.Item{Key: "p:" + p.UID + p.Name(), Text: p.Display(sn.Display), Online: a.personOnline(p, sn.Self), Offline: a.personOffline(p, sn.Self), Open: func() []menu.Item { return a.personMenu(p.UID) }, Avatar: avatar(p)}
		it.Start = p.UID != "" && p.UID == sn.Last
		it.Apart = i == 0 // our card above, set apart
		items = append(items, it)
	}
	if n := len(sn.Pending); n > 0 {
		items = append(items, menu.Item{Key: "pending", Text: lang.T(lang.HomePending) + " " + strconv.Itoa(n), Open: a.pendingMenu})
	}
	return append(items,
		a.addPersonItem(),
		menu.BackItem(), menu.CloseItem())
}

// pendingMenu: the cards received in calls from addresses not in the book,
// each by its name and the calling device's label.
func (a *App) pendingMenu() []menu.Item {
	sn := a.store.Snapshot()
	var items []menu.Item
	for _, pd := range sn.Pending {
		pd := pd
		text := pd.Display(sn.Display)
		for _, d := range pd.Devices {
			if d.Host == pd.From && d.Label != "" {
				text += " — " + d.Label
			}
		}
		items = append(items, menu.Item{Key: "pending:" + pd.From, Text: text, Open: func() []menu.Item { return a.pendingCardMenu(pd) }})
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// pendingCardMenu: what to do with a received card: confirm it (a new
// contact), add it to a contact of the same name, or delete it.
func (a *App) pendingCardMenu(pd *contacts.Pending) []menu.Item {
	sn := a.store.Snapshot()
	done := func(err error) {
		if err != nil {
			log.Printf("[contacts] a received card: %v", err)
		}
		menu.Get().BackTo("contacts")
	}
	items := []menu.Item{menu.Item{Key: "confirm", Text: lang.T(lang.HomeConfirm), Do: func() { done(a.store.Confirm(pd, "")) }}}
	for _, q := range sn.SameName(pd.Person) {
		q := q
		items = append(items, menu.Item{Key: "into:" + q.UID, Text: lang.T(lang.HomeAddTo, q.Display(sn.Display)), Do: func() { done(a.store.Confirm(pd, q.UID)) }})
	}
	items = append(items, menu.Item{Key: "delete", Text: lang.T(lang.HomeDelete), Do: func() {
		a.store.Reject(pd)
		menu.Get().BackTo("contacts")
	}})
	return append(items, menu.BackItem(), menu.CloseItem())
}

// sortedPeople are people by their names as shown.
func sortedPeople(sn *contacts.Snapshot, ps []*contacts.Person) []*contacts.Person {
	out := append([]*contacts.Person(nil), ps...)
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Display(sn.Display)) < strings.ToLower(out[j].Display(sn.Display))
	})
	return out
}

// myName is our card's name as shown; "…" while the book is read;
// "Choose my contact" while there is no card of ours (myMenu: the cards).
func myName(sn *contacts.Snapshot) string {
	switch {
	case !sn.Ready:
		return "…"
	case sn.Me != nil:
		return sn.Me.Display(sn.Display)
	}
	return lang.T(lang.HomeChooseMe)
}

// labelText is a device's label, as its card has it; its address without.
func labelText(d contacts.Device) string {
	if d.Label == "" {
		return d.Shown()
	}
	return d.Label
}

// myMenu: our card, as anyone's (calls to our other devices);
// without one, the cards to choose ours from (pickMeMenu) at once.
func (a *App) myMenu() []menu.Item {
	sn := a.store.Snapshot()
	if sn.Me == nil {
		return a.pickMeMenu()
	}
	return a.personMenu(sn.Me.UID)
}

// personMenu: the person's card: their names and nickname (fields, each
// written as it is left), then, set apart, a call to all their devices at
// once or one in ghost mode (our own card: to our other devices), then,
// set apart, their
// devices by their labels
// (a green ● answering, a red one not, a grey one this device), each
// opening to its own column (deviceMenu); − under the line takes the
// person out of Say (our own card too).
func (a *App) personMenu(uid string) []menu.Item {
	sn := a.store.Snapshot()
	p := sn.ByUID(uid)
	if p == nil {
		return []menu.Item{menu.BackItem(), menu.CloseItem()}
	}
	update := a.updater(uid)
	name := func(key, value string, ph lang.Key, need string, set func(p *contacts.Person, v string)) menu.Item {
		return menu.Item{Key: key, Field: &menu.Field{Value: value, Placeholder: lang.T(ph), Need: need, Set: func(v string) {
			update(func(p *contacts.Person) { set(p, v) })
		}}}
	}
	items := []menu.Item{
		{Key: "photo", Text: lang.T(lang.HomePhoto), Avatar: avatar(p), Picture: true, Open: func() []menu.Item { return a.photoMenu(uid) }},
		name("given", p.Given, lang.HomeGiven, "name", func(p *contacts.Person, v string) { p.Given = v }),
		name("family", p.Family, lang.HomeFamily, "name", func(p *contacts.Person, v string) { p.Family = v }),
		name("middle", p.Middle, lang.HomeMiddle, "", func(p *contacts.Person, v string) { p.Middle = v }),
		name("nick", p.Nick, lang.HomeNick, "name", func(p *contacts.Person, v string) { p.Nick = v }),
	}
	if len(p.Devices) > 0 { // a call to all their devices at once (on our own card: to our others, not this one)
		off := len(a.callable(uid)) == 0
		last := Video
		for _, d := range p.Devices {
			if d.Host == sn.LastHost[uid] {
				last = a.lastWay(d.Host)
			}
		}
		// Chosen as the card opens: the way of the call made last (a video
		// call at first); none to call, the device called last.
		ghostTo := func(on bool) {
			for _, d := range p.Devices {
				ghost.SetFor(d.Host, on)
			}
		}
		ways := wayItems(last, a.personGhost(uid), !off, off, func(w Way) { a.CallPerson(uid, w) }, ghostTo)
		ways[0].Apart = true
		items = append(items, ways...)
	}
	for i, d := range p.Devices {
		i := i
		it := menu.Item{Key: "dev:" + strconv.Itoa(i), Text: labelText(d), Apart: i == 0, Online: a.deviceOnline(d.Host),
			Open:    func() []menu.Item { return a.deviceMenu(uid, i) },
			Offline: d.Host != sn.Self && !a.deviceOnline(d.Host), // a red ● until it answers
			Here:    d.Host == sn.Self}                            // this device: a grey ●
		it.Start = d.Host == sn.LastHost[uid]
		items = append(items, it)
	}
	if sn.Me != nil && uid == sn.Me.UID { // our card given away: the names, the nickname, the picture, the Say addresses, nothing else
		share := menu.Item{Key: "share", Text: menu.Clipboard, Bottom: true, Flash: lang.T(lang.HomeCopied),
			Share: func() (string, []byte) {
				name := p.Name()
				if name == "" {
					name = "Say"
				}
				return name + ".vcf", a.store.ShareCard()
			}}
		// A screen without the system's sharing: the card's file copied
		// (pasted, it is the .vcf).
		share.Do = func() {
			if file, err := menu.SharedFile(share); err == nil {
				device.CopyFileToClipboard(file)
			}
		}
		items = append(items, share)
	}
	// − : the person out of Say (our own card too: made again at the next
	// start).
	items = append(items, deleteItem(func() {
		if err := a.store.Remove(uid); err != nil {
			log.Printf("[contacts] %v", err)
		}
		menu.Get().BackTo("me") // the contacts
	}))
	return append(items, menu.BackItem(), menu.CloseItem())
}

// deviceMenu: the person's device i: its label (a field), its address (a
// field; this device's is shown, not edited: it is this Say's own), then,
// set apart, a call to it or one in ghost mode (to one not there: grey,
// Enter blinks; this device: none); − under the line takes it off the card
// (pressed twice), as erasing its address does, back to the person.
func (a *App) deviceMenu(uid string, i int) []menu.Item {
	sn := a.store.Snapshot()
	p := sn.ByUID(uid)
	if p == nil || i >= len(p.Devices) {
		return []menu.Item{menu.BackItem(), menu.CloseItem()}
	}
	d := p.Devices[i]
	here := d.Host == sn.Self
	update := a.updater(uid)
	host := d.Host
	setDevice := func(f func(d *contacts.Device)) {
		update(func(p *contacts.Person) {
			for k := range p.Devices {
				if p.Devices[k].Host == host {
					f(&p.Devices[k])
					host = p.Devices[k].Host
					return
				}
			}
		})
	}
	remove := func() { // the device goes, back to the person
		update(func(p *contacts.Person) {
			kept := p.Devices[:0]
			for _, x := range p.Devices {
				if x.Host != host {
					kept = append(kept, x)
				}
			}
			p.Devices = kept
		})
		menu.Get().BackTo("given")
	}
	items := []menu.Item{{Key: "label", Field: &menu.Field{Value: d.Label, Placeholder: lang.T(lang.HomeLabel), Set: func(v string) {
		setDevice(func(d *contacts.Device) { d.Label = v })
	}}}}
	if here { // this Say's address, as it is given to others: Enter copies it
		addr := d.Shown()
		items = append(items, menu.Item{Key: "addr", Text: addr, Icon: "copy", Flash: lang.T(lang.HomeCopied), Do: func() { device.CopyToClipboard(addr) }})
	} else {
		items = append(items, menu.Item{Key: "addr", Field: &menu.Field{Value: d.Shown(), Placeholder: lang.T(lang.HomeAddress), Set: func(v string) {
			if v == "" { // erased: the device goes
				remove()
				return
			}
			if h, port, err := contacts.ParseAddr(v); err == nil { // [address]:port, the port where not 7777
				setDevice(func(d *contacts.Device) { d.Host, d.Port = h, port })
			}
		}}})
	}
	if !here { // this device is not called: no calls, no −
		off := a.deviceOffline(d.Host) // one not there: not called, its label chosen as it opens
		ways := wayItems(a.lastWay(d.Host), ghost.For(d.Host), !off, off, func(w Way) { a.Call(d, w) }, func(on bool) { ghost.SetFor(d.Host, on) })
		ways[0].Apart = true
		items = append(append(items, ways...), deleteItem(remove))
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// deviceTitle is a device in a form's list: its label, else its address,
// else what it is to get.
func deviceTitle(d contacts.Device) string {
	if d.Label == "" && d.Host == "" {
		return lang.T(lang.HomeLabel)
	}
	return labelText(d)
}

// updater writes changes to a card.
func (a *App) updater(uid string) func(f func(p *contacts.Person)) {
	return func(f func(p *contacts.Person)) {
		if _, err := a.store.Update(uid, f); err != nil {
			log.Printf("[contacts] %v", err)
		}
	}
}

// deleteItem is − under the line, red: its first press makes it read
// "Delete forever" (moving off takes that back), the second does del.
func deleteItem(del func()) menu.Item {
	return menu.Item{Key: "del", Text: menu.Trash, Bottom: true, Danger: true, Confirm: lang.T(lang.HomeDeleteForever), Do: del}
}

// draft is a card being made, kept while its form is open.
type draft struct {
	uid    string
	given  string
	family string
	middle string
	nick   string
	devs   []*contacts.Device // a new person's devices
}

func (dr *draft) names(p *contacts.Person) {
	p.Given, p.Family, p.Middle, p.Nick = dr.given, dr.family, dr.middle, dr.nick
}

func (dr *draft) named() bool { return dr.given+dr.family+dr.nick != "" }

// draftField is a line of a draft's form: its value as it is now, set into
// the draft (under the lock), then commit (nil: nothing more); need names
// the group of fields of which one must be filled ("": none).
func (a *App) draftField(need, key string, v *string, ph lang.Key, commit func()) menu.Item {
	a.mu.Lock()
	value := *v
	a.mu.Unlock()
	return menu.Item{Key: key, Field: &menu.Field{Value: value, Placeholder: lang.T(ph), Need: need, Set: func(s string) {
		a.mu.Lock()
		*v = s
		a.mu.Unlock()
		if commit != nil {
			commit()
		}
	}}}
}

// newPersonMenu adds a person: names, then each device as a pair of
// fields, its label and its address, one pair always empty at the end (an
// address typed in it: another comes); an address erased takes its pair
// away. Nothing is written until the form is left (savePerson): then,
// with a name and an address, the card is made.
func (a *App) newPersonMenu() []menu.Item {
	dr := a.draftFor("person")
	a.mu.Lock()
	if n := len(dr.devs); n == 0 || dr.devs[n-1].Host != "" {
		dr.devs = append(dr.devs, &contacts.Device{Port: contacts.DefaultPort}) // the pair to fill
	}
	devs := append([]*contacts.Device(nil), dr.devs...)
	labels, addrs := make([]string, len(devs)), make([]string, len(devs))
	for i, d := range devs {
		labels[i] = d.Label
		if d.Host != "" {
			addrs[i] = d.Shown()
		}
	}
	a.mu.Unlock()
	items := []menu.Item{
		a.draftField("name", "given", &dr.given, lang.HomeGiven, nil),
		a.draftField("name", "family", &dr.family, lang.HomeFamily, nil),
		a.draftField("", "middle", &dr.middle, lang.HomeMiddle, nil),
		a.draftField("name", "nick", &dr.nick, lang.HomeNick, nil),
	}
	for i, d := range devs {
		d, n := d, strconv.Itoa(i)
		items = append(items,
			menu.Item{Key: "label:" + n, Apart: true, Field: &menu.Field{Value: labels[i], Placeholder: lang.T(lang.HomeLabel), Set: func(v string) {
				a.mu.Lock()
				d.Label = v
				a.mu.Unlock()
			}}},
			menu.Item{Key: "addr:" + n, Field: &menu.Field{Value: addrs[i], Placeholder: lang.T(lang.HomeAddress), Need: "addr", Live: true, Set: func(v string) {
				h, port, err := contacts.ParseAddr(v)
				if v != "" && err != nil {
					return
				}
				a.mu.Lock()
				if v == "" { // erased: the pair goes (the last, empty one stays)
					var kept []*contacts.Device
					for _, x := range dr.devs {
						if x != d {
							kept = append(kept, x)
						}
					}
					dr.devs = kept
				} else {
					d.Host, d.Port = h, port
				}
				a.mu.Unlock()
				go menu.Refresh() // another pair, or one fewer (the menu's lock may be held here)
			}}})
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// savePerson is leaving the new person's form: with a name and an address
// the card is made, else nothing is; the form starts afresh next time.
// (The menu's lock is held: no menu calls.)
func (a *App) savePerson() {
	a.mu.Lock()
	dr := a.drafts["person"]
	delete(a.drafts, "person")
	var devs []contacts.Device
	if dr != nil {
		for _, d := range dr.devs {
			if d.Host != "" {
				devs = append(devs, *d)
			}
		}
	}
	a.mu.Unlock()
	if dr == nil || !dr.named() || len(devs) == 0 {
		return
	}
	if _, err := a.store.Update("", func(p *contacts.Person) {
		dr.names(p)
		p.Devices = devs
	}); err != nil {
		log.Printf("[contacts] new person: %v", err)
	}
}

// ---- settings ----

// settingsMenu: the contacts' settings, this device, the network, ghost
// mode, the menu's sounds, the screen's look (Hooks.Look).
func (a *App) settingsMenu() []menu.Item {
	items := []menu.Item{
		{Key: "contacts", Text: lang.T(lang.HomeContacts), Open: a.contactsSettingsMenu},
		{Key: "device", Text: lang.T(lang.HomeThisDevice), Open: a.thisDeviceMenu},
		{Key: "net", Text: lang.T(lang.HomeNetwork), Open: netMenu},
		{Key: "ghost", Text: lang.T(lang.HomeGhost), Open: a.ghostMenu},
		soundsItem(),
	}
	if it, ok := a.lookItem(); ok {
		items = append(items, it)
	}
	items = append(items, a.diagItem()) // last: how Say is connected
	return append(items, menu.BackItem(), menu.CloseItem())
}

// lookItem is «Интерфейс» and the look chosen after it, opening the two
// to choose from (Hooks.Look; false: none offered).
func (a *App) lookItem() (menu.Item, bool) {
	a.mu.Lock()
	h := a.hooks
	a.mu.Unlock()
	if h.Look == nil || h.SetLook == nil {
		return menu.Item{}, false
	}
	on, shown := h.Look()
	if !shown {
		return menu.Item{}, false
	}
	name := lang.T(lang.HomeSkinSystem)
	if on {
		name = lang.T(lang.HomeSkinClassic)
	}
	return menu.Item{Key: "skin", Text: lang.T(lang.HomeSkin) + " " + name, Open: func() []menu.Item {
		on, _ := h.Look()
		return []menu.Item{
			{Key: "classic", Text: lang.T(lang.HomeSkinClassic), Tick: on, Start: on, Do: func() { h.SetLook(true) }},
			{Key: "system", Text: lang.T(lang.HomeSkinSystem), Tick: !on, Start: !on, Do: func() { h.SetLook(false) }},
			menu.BackItem(), menu.CloseItem(),
		}
	}}, true
}

// contactsSettingsMenu: where the contacts come from, the system's address
// book or the folder (where there is a book to choose: the one in use
// ticked, choosing one stays here), the folder's path (to choose another;
// not where the folder is the app's own), our card, how names show.
func (a *App) contactsSettingsMenu() []menu.Item {
	sn := a.store.Snapshot()
	sys := sn.Source == "os"
	var items []menu.Item
	if contacts.OSBookAvailable() {
		items = append(items,
			// the system asks for access the first time
			menu.Item{Key: "os", Text: lang.T(lang.HomeOSBook), Tick: sys, Start: sys, Do: func() {
				if !sys {
					a.useOS()
				}
			}},
			menu.Item{Key: "folder", Text: lang.T(lang.HomeFolder), Tick: !sys, Start: !sys, Do: func() {
				if sys {
					a.useFolder(sn.Dir)
				}
			}})
	}
	if !sys && !contacts.FolderFixed() {
		// The folder's path: entering it shows the folders from the top down
		// to the ones ours is among, ours ticked in the middle; < goes up.
		dir := sn.Dir
		items = append(items, menu.Item{Key: "dir", Text: tilde(dir), Open: func() []menu.Item { return a.browse(fsRoot()) }, Enter: func() {
			a.newBrowse()
			menu.Get().Descend(pathKeys(filepath.Dir(dir)))
		}})
	}
	if !sn.SystemMe { // the system knows ours (macOS's My Card): nothing to choose
		items = append(items, a.myCardItem())
	}
	items = append(items, a.displayItem())
	return append(items, menu.BackItem(), menu.CloseItem())
}

// useOS switches to the system's address book once the system lets Say
// read it (the first time it asks the user: aside, the menu goes on).
func (a *App) useOS() {
	go func() {
		if err := a.store.UseSystem(); err != nil {
			logs.LogV("[contacts] the system's address book: %v", err)
			menu.Get().BackTo("os")
			menu.Get().Flash("os", lang.T(lang.HomeNoAccess))
		}
	}()
}

// useFolder makes dir where the contacts come from.
func (a *App) useFolder(dir string) {
	if err := a.store.UseFolder(dir); err != nil {
		log.Printf("[contacts] %s: %v", dir, err)
	}
}

// displayItem: how people are named in the list.
func (a *App) displayItem() menu.Item {
	return menu.Item{Key: "display", Text: lang.T(lang.HomeDisplay) + " " + lang.T(displayName[a.store.Snapshot().Display]), Open: a.displayMenu}
}

// addPersonItem is + under the line: a new person's form (the contacts,
// the cards to edit).
func (a *App) addPersonItem() menu.Item {
	return menu.Item{Key: "+", Text: "+", Bottom: true, Open: a.newPersonMenu, Enter: a.newDraft("person"), Leave: a.savePerson}
}

// displayMenu is the ways to name people, the one chosen ticked; each shown
// as our own name looks in it (its name where our card lacks what it takes).
func (a *App) displayMenu() []menu.Item {
	sn := a.store.Snapshot()
	styles := []struct {
		style string
		name  lang.Key
	}{
		{contacts.ShowNick, lang.HomeNick},
		{contacts.ShowGivenFamily, lang.HomeShowGivenFamily},
		{contacts.ShowFamilyGiven, lang.HomeShowFamilyGiven},
		{contacts.ShowShort, lang.HomeShowShort},
	}
	var items []menu.Item
	seen := map[string]bool{}
	for _, st := range styles {
		st := st
		text := lang.T(st.name)
		if me := sn.Me; me != nil {
			if ex := me.Display(st.style); ex != "" && !seen[ex] && (st.style != contacts.ShowNick || me.Nick != "") &&
				(st.style != contacts.ShowShort || me.Family != "") {
				text = ex
			}
		}
		seen[text] = true
		items = append(items, menu.Item{Key: "show:" + st.style, Text: text, Tick: st.style == sn.Display, Start: st.style == sn.Display, Do: func() {
			a.store.SetDisplay(st.style)
		}})
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// myCardItem is our card's line: the cards, ours ticked.
func (a *App) myCardItem() menu.Item {
	return menu.Item{Key: "card", Text: lang.T(lang.HomeMyCard), Open: a.pickMeMenu}
}

// pickMeMenu is every card, ours ticked; choosing one makes it ours (in a
// folder its file is marked "me"; this Say's address goes on it); + makes
// a new one (a folder's file, or a card in the system's book).
func (a *App) pickMeMenu() []menu.Item {
	sn := a.store.Snapshot()
	var items []menu.Item
	for _, p := range sortedPeople(sn, sn.All) {
		p := p
		mine := sn.Me != nil && p.UID == sn.Me.UID
		items = append(items, menu.Item{Key: "p:" + p.UID, Text: p.Display(sn.Display), Tick: mine, Start: mine, Do: func() {
			if err := a.store.TakeAsMe(p.UID); err != nil {
				log.Printf("[contacts] our card: %v", err)
			}
		}})
	}
	items = append(items, menu.Item{Key: "+", Text: "+", Bottom: true, Open: a.createMeMenu, Enter: a.newDraft("me"), Leave: a.newDraft("me")})
	return append(items, menu.BackItem(), menu.CloseItem())
}

// createMeMenu makes our card: its names (this Say's address goes on it,
// labelled with this device's kind), written as soon as it has one.
func (a *App) createMeMenu() []menu.Item {
	dr := a.draftFor("me")
	commit := func() {
		a.mu.Lock()
		c := *dr
		a.mu.Unlock()
		if !c.named() {
			return
		}
		// The card made stays this form's even if marking it ours failed:
		// the next field changes it, not another card.
		uid, err := a.store.CreateMe(c.uid, c.names)
		if err != nil {
			log.Printf("[contacts] our card: %v", err)
		}
		if uid != "" {
			a.mu.Lock()
			dr.uid = uid
			a.mu.Unlock()
		}
	}
	return []menu.Item{
		a.draftField("name", "given", &dr.given, lang.HomeGiven, commit),
		a.draftField("name", "family", &dr.family, lang.HomeFamily, commit),
		a.draftField("", "middle", &dr.middle, lang.HomeMiddle, commit),
		a.draftField("name", "nick", &dr.nick, lang.HomeNick, commit),
		menu.BackItem(), menu.CloseItem(),
	}
}

// thisDeviceMenu is this device's label on our card, typed in at once;
// erased, it is the device's kind again (laptop, computer). Without a card
// of ours: choosing or making it first.
func (a *App) thisDeviceMenu() []menu.Item {
	sn := a.store.Snapshot()
	if sn.Me == nil {
		return []menu.Item{a.myCardItem(), menu.BackItem(), menu.CloseItem()}
	}
	current := ""
	for _, d := range sn.Me.Devices {
		if d.Host == sn.Self {
			current = d.Label
			break
		}
	}
	return []menu.Item{
		menu.Item{Key: "label", Start: true, Field: &menu.Field{Value: current, Placeholder: sn.Kind, Set: func(v string) {
			if v == "" {
				v = sn.Kind
			}
			if err := a.store.SetHereLabel(v); err != nil {
				log.Printf("[contacts] this device's label: %v", err)
			}
		}}},
		menu.BackItem(), menu.CloseItem(),
	}
}

// tilde shows a path in the home folder as ~/...
func tilde(p string) string {
	h := homeDir()
	if p == h {
		return "~"
	}
	if strings.HasPrefix(p, h+string(filepath.Separator)) {
		return "~" + p[len(h):]
	}
	return p
}

// newBrowse starts a folder chooser: each folder is read once while it is
// open.
func (a *App) newBrowse() {
	a.mu.Lock()
	a.browsed = map[string]dirList{}
	a.mu.Unlock()
}

// dirList is a folder's folders (links to folders too) and its pictures,
// by name.
type dirList struct{ folders, pictures []string }

// folders is a folder's folders.
func (a *App) folders(dir string) []string { return a.listDir(dir).folders }

// listDir is a folder's folders and pictures, read once while a chooser is
// open.
func (a *App) listDir(dir string) dirList {
	a.mu.Lock()
	if list, ok := a.browsed[dir]; ok {
		a.mu.Unlock()
		return list
	}
	a.mu.Unlock()
	entries, _ := os.ReadDir(dir)
	var list dirList
	for _, e := range entries {
		if !e.IsDir() {
			if e.Type()&os.ModeSymlink == 0 {
				if isPicture(e.Name()) {
					list.pictures = append(list.pictures, e.Name())
				}
				continue
			}
			// A link to a folder is a folder (/var, /tmp on macOS).
			if fi, err := os.Stat(filepath.Join(dir, e.Name())); err != nil || !fi.IsDir() {
				continue
			}
		}
		list.folders = append(list.folders, e.Name())
	}
	byName := func(l []string) {
		sort.Slice(l, func(i, j int) bool { return strings.ToLower(l[i]) < strings.ToLower(l[j]) })
	}
	byName(list.folders)
	byName(list.pictures)
	a.mu.Lock()
	if a.browsed == nil {
		a.browsed = map[string]dirList{}
	}
	a.browsed[dir] = list
	a.mu.Unlock()
	return list
}

// pathKeys are the browse items from the top down to dir: its folders' keys.
func pathKeys(dir string) []string {
	rel, err := filepath.Rel(fsRoot(), dir)
	if err != nil || rel == "." {
		return nil
	}
	var keys []string
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		keys = append(keys, "dir:"+part)
	}
	return keys
}

func fsRoot() string {
	if runtime.GOOS == "windows" {
		return filepath.VolumeName(homeDir()) + `\`
	}
	return "/"
}

func homeDir() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return "/"
	}
	return h
}

// browse is a folder's folders (the one in use ticked): going into one
// chooses it (one without folders is only chosen); < goes back up.
func (a *App) browse(dir string) []menu.Item {
	current := a.store.Snapshot().Dir
	var items []menu.Item
	for _, name := range a.folders(dir) {
		sub := filepath.Join(dir, name)
		// Hidden folders are left out, but for the one on the way to ours.
		if strings.HasPrefix(name, ".") && sub != current && !strings.HasPrefix(current, sub+string(filepath.Separator)) {
			continue
		}
		it := menu.Item{Key: "dir:" + name, Text: name, Leaf: true, Open: func() []menu.Item { return a.browse(sub) }, Enter: func() {
			a.useFolder(sub)
		}}
		switch {
		case sub == current: // the folder in use: ticked, the list at it
			it.Tick, it.Start = true, true
		case strings.HasPrefix(current, sub+string(filepath.Separator)): // on the way to it
			it.Start = true
		}
		items = append(items, it)
	}
	// x: back to the folder's menu, where the way down began.
	return append(items, menu.BackItem(), menu.Item{Key: "x", Close: true, CloseTo: "dir"})
}

// NetItems are the settings' switches (core's) as menu items: ✓ on, x off;
// Enter turns one. One the command line turned off stays off (Off: it
// blinks).
func NetItems() []menu.Item {
	forcedLAN, forcedP2P := core.Forced()
	lan, p2p := core.LAN(), core.Direct()
	lm, lc := menu.OnOff(lan)
	pm, pc := menu.OnOff(p2p)
	return []menu.Item{
		{Key: "lan", Text: lang.T(lang.HomeLAN), Mark: lm, MarkColour: lc, Off: forcedLAN, Do: func() { core.SetLAN(!lan) }},
		{Key: "p2p", Text: lang.T(lang.HomeP2P), Mark: pm, MarkColour: pc, Off: forcedP2P, Do: func() { core.SetDirect(!p2p) }},
	}
}

// netMenu is the network's switches.
func netMenu() []menu.Item { return append(NetItems(), menu.BackItem(), menu.CloseItem()) }

// soundsItem turns the menu's sounds.
func soundsItem() menu.Item {
	snd := core.MenuSounds()
	m, c := menu.OnOff(snd)
	return menu.Item{Key: "sounds", Text: lang.T(lang.HomeMenuSounds), Mark: m, MarkColour: c, Do: func() { core.SetMenuSounds(!snd) }}
}

// displayName names the ways names are shown (after Отображение контактов).
var displayName = map[string]lang.Key{
	contacts.ShowNick:        lang.HomeNick,
	contacts.ShowGivenFamily: lang.HomeShowGivenFamily,
	contacts.ShowFamilyGiven: lang.HomeShowFamilyGiven,
	contacts.ShowShort:       lang.HomeShowShort,
}
