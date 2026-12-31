// Package menus is Say's menu as a model (menus/menu), whoever draws it:
// the contacts, an address to call, our addresses, the settings, ghost
// mode, the diagnostics; the calls made from it and what the caller hears
// of them (ring.go). The data are the core's (api.StartApp: the address
// book, the calls); the menus, their words and sounds
// are Say's. An app draws it as it likes (api.go: the menu by its paths, as
// JSON; or desk/model).
package menus

import (
	"context"
	"github.com/svanichkin/say/internal/actions"
	"github.com/svanichkin/say/internal/session"
	"github.com/svanichkin/saycore/api"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/contacts"
	"github.com/svanichkin/saycore/core/app"
	"github.com/svanichkin/saycore/device"
)

// homeApp is the menu over the address book and the calls made from it
// (core/app: the data; the menu draws its snapshots and asks it for
// changes).
type homeApp struct {
	*app.App
	devices deviceKeys

	pairLink     string
	showPairCode bool

	wallOver chan struct{} // closed once the first start's steps are done (noteWall)
	wallOnce sync.Once

	mu     sync.Mutex
	typed  *contacts.Device // an address typed or pasted, its call's mode being chosen (home_call.go)
	dialed string           // an address a say: link gave, in the Call tab's field until it is called (OpenLink)
	// previewed: a device's address being typed (its field's Preview), the
	// links shown from it until it is set or given up; host the device's
	// as it is on the card.
	previewed struct {
		uid, host string
		d         contacts.Device
	}

	browsed map[string]dirList // the folder and file choosers' folders, read once while open

	hooks screenHooks // the screen's own (SetHooks)

	// The forms' drafts, by form: they live while the form is open (it is
	// built again after every change), a new one each time it is entered.
	drafts map[string]*draft
	// wall is the first start's step reached (welcome.go); wallFind: the
	// name searched for among the cards (the book's, the people apart).
	wall     string
	wallFind string
	// The system's book connected (welcome.go, storageItems): bookDenied,
	// the system said no; moveN, the folder's cards to offer moving there;
	// movedN, how many went.
	bookDenied    bool
	moveN, movedN int
	invFace       inviteFace // our face in the invitation (inviteface.go)
	storagePicked bool       // the first start's page: where the contacts are, chosen (storageChoices)
}

// draftFor is the form's draft (made the first time).
func (a *homeApp) draftFor(form string) *draft {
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
func (a *homeApp) newDraft(form string) func() {
	return func() {
		a.mu.Lock()
		delete(a.drafts, form)
		a.mu.Unlock()
	}
}

// screenHooks are what a screen adds to the menu: Look, the choice of its look
// in the settings («Интерфейс»: Say's own, classic, or the system's),
// which is on (shown false: none offered now); SetLook, the one chosen;
// Settings, the screen's own items in the settings, after it.
type screenHooks struct {
	Look     func() (classic, shown bool)
	SetLook  func(classic bool)
	Settings func() []menu.Item
	// Appearance: the screen's own in Внешность (the shape of faces), before
	// ghost mode's (who ""), and in a contact's, head over each column.
	Appearance func(who string, head ...menu.Item) []menu.Item
}

// SetHooks gives the menu the screen's hooks.
func (a *homeApp) SetHooks(h screenHooks) {
	a.mu.Lock()
	a.hooks = h
	a.mu.Unlock()
}

// newHome makes the menu over the address book at configPath (contactsDir its
// folder, self our address), not on the network, the first start's steps
// done (newWalled: not): for the tests.
func newHome(configPath, contactsDir, self string, port int) *homeApp {
	a := newWalled(configPath, contactsDir, self, port)
	a.Store().Welcome()
	return a
}

func newWalled(configPath, contactsDir, self string, port int) *homeApp {
	return over(app.New(configPath, contactsDir, self, kindLabel(), port, changed))
}

// over is the menu over the data d: the calls made from it shown (the
// status screen while one rings, the home screen again) and heard.
func over(d *app.App) *homeApp {
	a := &homeApp{App: d, wallOver: make(chan struct{})}
	a.SetEvents(app.Events{
		Dialing: func(cancel context.CancelFunc) { // the status screen while it rings
			a.mu.Lock()
			a.dialed = "" // the address a say: link gave: called
			a.mu.Unlock()
			if c := session.Current(); c != nil {
				c.Dial()
			}
			ringDialing()
			menu.Get().Show(false)
			menu.Get().DialCancel(cancel)
		},
		Step: func() {
			ringStep()
			menu.Get().Dialled()
		},
		Ended: func(err error) {
			if c := session.Current(); c != nil {
				c.DialDone()
			}
			menu.Get().DialCancel(nil)
			ringOver(err)
		},
		Dialed: func(error) { menu.Get().Show(true) }, // the home screen again
	})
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

// PersonAt is whoever has a device at host, as a call's screen shows
// them: their name, the device's label and their picture ("", "", nil:
// not in the address book).
func (a *homeApp) PersonAt(host string) (name, label string, av *menu.Avatar) {
	name, p, label := a.Store().PersonOf(host)
	return name, label, avatar(p)
}

// paste is an address pasted on the home screen: it is called.
func (a *homeApp) Paste(s string) {
	if a.openPair(s) {
		return
	}
	d, err := contacts.ParseDevice(s) // the address, in Braille too
	if err != nil {
		return
	}
	a.chooseMode(d)
}

// ---- the menu ----

// root is the first column: the contacts, an address to call (Say's own
// look: its field, the address typed, the history, the invitation; a system
// look: the Call tab, callMenu, those at its left), the settings, quit. The contacts
// are where they were chosen, else the system's book or the usual folder
// (contacts.DefaultFolder); the system asks for its book the first time
// the contacts are opened.
func (a *homeApp) Root() []menu.Item {
	if a.walled() { // the first start's steps: they alone
		return a.wallItems()
	}
	items := []menu.Item{
		{Key: "contacts", Text: lang.T(lang.HomeContacts), Start: true, Open: a.contactsMenu, Enter: func() {
			if a.Store().Snapshot().NeedAccess {
				go a.Store().AskAccess()
			}
		}},
	}
	if a.classicLook() {
		items = append(items, a.callItems()...)
	} else {
		items = append(items, menu.Item{Key: callTab, Text: lang.T(lang.HomeDialTab), Open: a.callMenu})
	}
	return append(items,
		menu.Item{Key: "settings", Text: lang.T(lang.HomeSettings), Open: a.settingsMenu},
		menu.CloseItem(),
	)
}

// callTab is a system look's Call tab: the address to call, the history,
// the invitation.
const callTab = "call"

// callItems: the address to call, a field (an address typed and Enter: how
// to call it; not an address: it blinks), the address typed, the history of
// calls, the invitation.
func (a *homeApp) callItems() []menu.Item {
	items := []menu.Item{
		{Key: "dial", Short: lang.T(lang.HomeDialTab), Field: &menu.Field{Placeholder: lang.T(lang.HomeDial), Value: a.dialedNow(), Submit: a.dialTyped}},
	}
	if it, ok := a.typedItem(); ok {
		items = append(items, it)
	}
	return append(items, a.historyItem(), a.inviteItem())
}

// callMenu is a system look's Call tab: its parts at the left.
func (a *homeApp) callMenu() []menu.Item {
	return append(a.callItems(), menu.BackItem(), menu.CloseItem())
}

// classicLook: Say's own look draws the menu (no look offered: a
// terminal's), not a system one.
func (a *homeApp) classicLook() bool {
	a.mu.Lock()
	look := a.hooks.Look
	a.mu.Unlock()
	if look == nil {
		return true
	}
	classic, _ := look()
	return classic
}

// callPath is the path to the Call tab's key: in a system look in its tab.
func (a *homeApp) callPath(key string) []string {
	if a.classicLook() {
		return []string{key}
	}
	return []string{callTab, key}
}

// dialedNow is the address a say: link put in the Call tab's field.
func (a *homeApp) dialedNow() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.dialed
}

// dialTyped calls the address typed on the home screen.
func (a *homeApp) dialTyped(v string) {
	if a.openPair(v) {
		return
	}
	a.mu.Lock()
	a.dialed = "" // the link's address: used
	a.mu.Unlock()
	d, err := contacts.ParseDevice(v) // the address, in Braille too
	if err != nil {
		menu.Get().Blink("dial")
		return
	}
	a.chooseMode(d)
}

// contactsMenu: our card first, set apart from the people, add one.
func (a *homeApp) contactsMenu() []menu.Item {
	sn := a.Store().Snapshot()
	items := []menu.Item{{Key: "me", Text: myName(sn), Open: a.myMenu, Avatar: avatar(sn.Me)}}
	for i, p := range sortedPeople(sn, sn.People) {
		p := p
		it := menu.Item{Key: "p:" + p.UID, FrameKey: "p:" + p.UID + p.Name(), Text: p.Display(sn.Display), Open: func() []menu.Item { return a.personMenu(p.UID) }, Avatar: avatar(p)}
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
func (a *homeApp) pendingMenu() []menu.Item {
	sn := a.Store().Snapshot()
	var items []menu.Item
	for _, pd := range sn.Pending {
		pd := pd
		text := pd.Display(sn.Display)
		for _, d := range pd.Devices {
			if d.Host == pd.From && d.Label != "" {
				text += " — " + d.Label
			}
		}
		items = append(items, menu.Item{Key: "pending:" + pd.From, Text: text, Pop: true, Open: func() []menu.Item { return a.pendingCardMenu(pd) }})
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// pendingCardMenu: what to do with a received card: add it to a contact
// of the same name (first), confirm it (a new contact), or delete it.
func (a *homeApp) pendingCardMenu(pd *contacts.Pending) []menu.Item {
	sn := a.Store().Snapshot()
	done := func(err error) { // the contact it went into opened
		if err != nil {
			log.Printf("[contacts] a received card: %v", err)
			menu.Get().BackTo("contacts")
			return
		}
		for _, p := range a.Store().Snapshot().People {
			for _, d := range p.Devices {
				if d.Host == pd.From {
					menu.Get().GoTo([]string{"contacts", "p:" + p.UID})
					return
				}
			}
		}
		menu.Get().BackTo("contacts")
	}
	// A contact of the same name first: adding to it is what is chosen at
	// once, a second card of one person made only on purpose.
	var items []menu.Item
	for _, q := range sn.SameName(pd.Person) {
		q := q
		items = append(items, menu.Item{Key: "into:" + q.UID, Text: lang.T(lang.HomeAddTo, q.Display(sn.Display)), Do: func() { done(a.Store().Confirm(pd, q.UID)) }})
	}
	items = append(items, menu.Item{Key: "confirm", Text: lang.T(lang.HomeConfirm), Do: func() { done(a.Store().Confirm(pd, "")) }})
	items = append(items, menu.Item{Key: "delete", Text: lang.T(lang.HomeDelete), Danger: true, Confirm: lang.T(lang.HomeDeleteForever), Do: func() {
		a.Store().Reject(pd)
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
func (a *homeApp) myMenu() []menu.Item {
	sn := a.Store().Snapshot()
	if sn.Me == nil {
		return a.pickMeMenu()
	}
	return a.personMenu(sn.Me.UID)
}

// personMenu: the person's card: their names and nickname (fields, each
// written as it is left), then, set apart, a call to all their devices at
// once or one in ghost mode (our own card: to our other devices), how they
// are shown (personLookItem), then, set apart, their
// devices by their labels
// (a green ● answering, a red one not, a grey one being asked or this
// device), each
// opening to its own column (deviceMenu); under the line + adds a device
// (newDeviceMenu), 🗑 takes the person out of Say (not our own card).
func (a *homeApp) personMenu(uid string) []menu.Item {
	sn := a.Store().Snapshot()
	p := sn.ByUID(uid)
	if p == nil {
		return []menu.Item{menu.BackItem(), menu.CloseItem()}
	}
	update := a.updater(uid)
	name := func(key, value string, ph lang.Key, need string, set func(p *contacts.Person, v string)) menu.Item {
		return menu.Item{Key: key, Field: &menu.Field{Value: value, Placeholder: lang.T(ph), Need: need, Card: true, Set: func(v string) {
			update(func(p *contacts.Person) { set(p, v) })
		}}}
	}
	items := []menu.Item{
		a.photoItem(a.cardPortrait(p)),
		name("given", p.Given, lang.HomeGiven, "name", func(p *contacts.Person, v string) { p.Given = v }),
		name("family", p.Family, lang.HomeFamily, "name", func(p *contacts.Person, v string) { p.Family = v }),
		name("middle", p.Middle, lang.HomeMiddle, "", func(p *contacts.Person, v string) { p.Middle = v }),
		name("nick", p.Nick, lang.HomeNick, "name", func(p *contacts.Person, v string) { p.Nick = v }),
		name("about", p.About, lang.HomeAbout, "", func(p *contacts.Person, v string) { p.About = v }),
	}
	if it, ok := a.personLookItem(p); ok {
		items = append(items, it)
	}
	if len(p.Devices) > 0 { // a call to all their devices at once (on our own card: to our others, not this one)
		off := len(a.Callable(uid)) == 0
		last := app.Video
		for _, d := range p.Devices {
			if d.Host == sn.LastHost[uid] {
				last = a.LastWay(d.Host)
			}
		}
		// Chosen as the card opens: the way of the call made last (a video
		// call at first); none to call, the device called last.
		ghostTo := func(on bool) { a.SetPersonGhost(uid, on) }
		ways := wayItems(last, a.PersonGhost(uid), !off, off, func(w app.Way) { actions.Current().Dial(func() { a.CallPerson(uid, w) }) }, ghostTo)
		ways[0].Apart = true
		items = append(items, ways...)
	}
	keys := a.devices.keys(p)
	for i, d := range p.Devices {
		key := keys[i]
		it := menu.Item{Key: key, Text: labelText(d), Apart: i == 0,
			Open: func() []menu.Item { return a.deviceMenu(uid, key) }}
		it.Start = d.Host == sn.LastHost[uid]
		items = append(items, it)
	}
	if sn.Me != nil && uid == sn.Me.UID { // our card given away: the names, the nickname, the picture, the Say addresses, nothing else
		share := menu.Item{Key: "share", Act: menu.ActShare, Bottom: true, Flash: lang.T(lang.HomeCopied),
			Share: func() (string, []byte) {
				name := p.Name()
				if name == "" {
					name = "Say"
				}
				return name + ".vcf", a.Store().ShareCard()
			}}
		// A screen without the system's sharing: the card's file copied
		// (pasted, it is the .vcf).
		share.Do = func() {
			if file, err := menu.SharedFile(share); err == nil {
				menu.CopyFile(file)
			}
		}
		items = append(items, share)
	}
	items = append(items, a.addDeviceItem(uid))
	if sn.Me == nil || uid != sn.Me.UID { // 🗑: the person out of Say (our own card stays: it would be made again at the next start)
		items = append(items, deleteItem(func() {
			if err := a.Store().Remove(uid); err != nil {
				log.Printf("[contacts] %v", err)
			}
			menu.Get().BackTo("me") // the contacts
		}))
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// deviceMenu: the person's device: its label (a field), its address (a
// field; this device's is not edited: it is this Say's own), the lines
// copying its links (linkItems), then, set apart, a call to it or one in
// ghost mode (to one not there: grey, Enter blinks; this device: none); 🗑
// takes it off the card (pressed twice), back to the person; an address
// erased or not one changes nothing.
func (a *homeApp) deviceMenu(uid, key string) []menu.Item {
	sn := a.Store().Snapshot()
	p := sn.ByUID(uid)
	if p == nil {
		return []menu.Item{menu.BackItem(), menu.CloseItem()}
	}
	i := slices.Index(a.devices.keys(p), key)
	if i < 0 {
		return []menu.Item{menu.BackItem(), menu.CloseItem()}
	}
	d := p.Devices[i]
	here := d.Host == sn.Self
	update := a.updater(uid)
	host := d.Host
	setDevice := func(f func(d *contacts.Device)) {
		next := host
		_, err := a.Store().Update(uid, func(p *contacts.Person) {
			for k := range p.Devices {
				if p.Devices[k].Host == host {
					f(&p.Devices[k])
					next = p.Devices[k].Host
					return
				}
			}
		})
		if err != nil {
			log.Printf("[contacts] %v", err)
			return
		}
		a.devices.moved(uid, host, next)
		host = next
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
	items := []menu.Item{{Key: "label", Field: &menu.Field{Value: d.Label, Placeholder: lang.T(lang.HomeLabel), Card: true, Set: func(v string) {
		setDevice(func(d *contacts.Device) { d.Label = v })
	}}}}
	if !here { // the address edited (a system look: only while the card is)
		items = append(items, menu.Item{Key: "addr", View: "edit", Field: &menu.Field{Value: d.Shown(), Placeholder: lang.T(lang.HomeAddress), Card: true, Set: func(v string) {
			a.preview(uid, host, "")
			if h, port, err := contacts.ParseAddr(v); err == nil { // [address]:port, the port where not 7777
				setDevice(func(d *contacts.Device) { d.Host, d.Port = h, port })
			}
		}, Preview: func(v string) { a.preview(uid, host, v) }}})
	}
	items = append(items, linkItems(a.previewOf(uid, d))...)
	if !here { // this device is not called: no calls, no −
		off := !a.CanCall(d.Host) // off the network ourselves: not called, its label chosen as it opens
		ways := wayItems(a.LastWay(d.Host), a.Ghost(d.Host), !off, off, func(w app.Way) { actions.Current().Dial(func() { a.Call(d, w) }) }, func(on bool) { a.SetGhost(d.Host, on) })
		ways[0].Apart = true
		items = append(items, ways...)
		items = append(items, deleteItem(remove))
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// linkItems are the device's address and port given away, its label not,
// each line giving its link to the system's sharing (Link), or copying it
// where there is none: say://[address]:port, and the same in Braille
// (contacts.Device.Link, BrailleLink); a block of their own, shown while a
// card is read (a system look's: its fields edited, the address field
// instead).
func linkItems(d contacts.Device) []menu.Item {
	d.Label = ""
	link, braille := d.Link(), d.BrailleLink()
	return []menu.Item{
		// shown as addresses are, the link's brackets only with a port
		{Key: "link", Text: d.Shown(), Icon: "copy", View: "read", Apart: true, Flash: lang.T(lang.HomeCopied), Do: func() { menu.Copy(link) }, Link: func() string { return link }},
		{Key: "braille", Text: strings.TrimPrefix(braille, "say://"), Icon: "copy", View: "read", Flash: lang.T(lang.HomeCopied), Do: func() { menu.Copy(braille) }, Link: func() string { return braille }},
	}
}

// preview keeps the address being typed for the device at host on uid's
// card (v not an address, or "": none), its links shown from it.
func (a *homeApp) preview(uid, host, v string) {
	a.mu.Lock()
	a.previewed.uid, a.previewed.host, a.previewed.d = "", "", contacts.Device{}
	if d, err := contacts.ParseDevice(v); err == nil && v != "" {
		a.previewed.uid, a.previewed.host, a.previewed.d = uid, host, d
	}
	a.mu.Unlock()
	go menu.Refresh() // the links (the menu's lock may be held here)
}

// previewOf is the device d of uid's card as its address is being typed
// (preview), else as it is.
func (a *homeApp) previewOf(uid string, d contacts.Device) contacts.Device {
	a.mu.Lock()
	defer a.mu.Unlock()
	if p := a.previewed; p.uid == uid && p.host == d.Host {
		d.Host, d.Port = p.d.Host, p.d.Port
	}
	return d
}

// updater writes changes to a card.
func (a *homeApp) updater(uid string) func(f func(p *contacts.Person)) {
	return func(f func(p *contacts.Person)) {
		if _, err := a.Store().Update(uid, f); err != nil {
			log.Printf("[contacts] %v", err)
		}
	}
}

// deleteItem is − under the line, red: its first press makes it read
// "Delete forever" (moving off takes that back), the second does del.
func deleteItem(del func()) menu.Item {
	return menu.Item{Key: "del", Act: menu.ActDelete, Bottom: true, Danger: true, Confirm: lang.T(lang.HomeDeleteForever), Do: del}
}

// draft is a card being made, kept while its form is open.
type draft struct {
	uid      string
	given    string
	family   string
	middle   string
	nick     string
	about    string             // what we tell of ourselves (About)
	birthday string             // contacts.ParseBirthday's
	photo    []byte             // the picture chosen (JPEG; nil: none)
	face     []byte             // its face, as our card keeps it (cardFace; nil: none)
	devs     []*contacts.Device // a new person's devices
	from     *contacts.Person   // the system's book's card it was filled in from (nil: none)
	fromPic  []byte             // its picture, as put on the form
}

// card puts the draft on the card made of it.
func (dr *draft) card(p *contacts.Person) {
	dr.names(p)
	if dr.photo != nil {
		p.SetPhoto(dr.photo)
		p.SetFace(dr.face)
	}
}

func (dr *draft) names(p *contacts.Person) {
	p.Given, p.Family, p.Middle, p.Nick = dr.given, dr.family, dr.middle, dr.nick
	if dr.about != "" || dr.birthday != "" { // a form with them (our card's on the wall)
		p.About, p.Birthday = dr.about, dr.birthday
	}
}

func (dr *draft) named() bool { return dr.given+dr.family+dr.nick != "" }

// bothNames: the first name and the last one are filled in (what our own
// card needs at the first start).
func (dr *draft) bothNames() bool {
	return strings.TrimSpace(dr.given) != "" && strings.TrimSpace(dr.family) != ""
}

// draftField is a line of a draft's form: its value as it is now, set into
// the draft (under the lock), then commit (nil: nothing more); need names
// the group of fields of which one must be filled ("": none).
func (a *homeApp) draftField(need, key string, v *string, ph lang.Key, commit func()) menu.Item {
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
		go menu.Refresh() // the picture's initials (the menu's lock may be held here)
	}}}
}

// newPersonMenu adds a person: their picture, names, then each device as a pair of
// fields, its label and its address, one pair always empty at the end (an
// address typed in it: another comes); an address erased takes its pair
// away. Nothing is written until the form is left (savePerson): then,
// with a name and an address, the card is made.
func (a *homeApp) newPersonMenu() []menu.Item {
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
	given := a.draftField("name", "given", &dr.given, lang.HomeGiven, nil)
	given.Start = true // typed at once, the picture above it
	items := []menu.Item{
		a.photoItem(a.draftPortrait("person", dr)),
		given,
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

// addDeviceItem is + on a card: a new device of the person (newDeviceMenu).
func (a *homeApp) addDeviceItem(uid string) menu.Item {
	form := "device:" + uid
	return menu.Item{Key: "+", Act: menu.ActAdd, Bottom: true, Open: func() []menu.Item { return a.newDeviceMenu(form) },
		Enter: a.newDraft(form), Leave: func() { a.saveDevice(uid, form) }}
}

// newDeviceMenu adds a device to a card: its label and its address (one
// needed), as the new person's form's pair. Nothing is written until the
// form is left (saveDevice).
func (a *homeApp) newDeviceMenu(form string) []menu.Item {
	dr := a.draftFor(form)
	a.mu.Lock()
	if len(dr.devs) == 0 {
		dr.devs = append(dr.devs, &contacts.Device{Port: contacts.DefaultPort})
	}
	d := dr.devs[0]
	label, addr := d.Label, ""
	if d.Host != "" {
		addr = d.Shown()
	}
	a.mu.Unlock()
	return []menu.Item{
		{Key: "label", Start: true, Field: &menu.Field{Value: label, Placeholder: lang.T(lang.HomeLabel), Set: func(v string) {
			a.mu.Lock()
			d.Label = v
			a.mu.Unlock()
		}}},
		{Key: "addr", Field: &menu.Field{Value: addr, Placeholder: lang.T(lang.HomeAddress), Need: "addr", Set: func(v string) {
			h, port, err := contacts.ParseAddr(v)
			if v != "" && err != nil {
				return
			}
			a.mu.Lock()
			d.Host, d.Port = h, port
			a.mu.Unlock()
		}}},
		menu.BackItem(), menu.CloseItem(),
	}
}

// saveDevice is leaving the new device's form: with an address the device
// is put on the card (one already on it is not put twice), else nothing is.
// (The menu's lock is held: no menu calls.)
func (a *homeApp) saveDevice(uid, form string) {
	a.mu.Lock()
	dr := a.drafts[form]
	delete(a.drafts, form)
	var d contacts.Device
	if dr != nil && len(dr.devs) > 0 {
		d = *dr.devs[0]
	}
	a.mu.Unlock()
	if d.Host == "" {
		return
	}
	if _, err := a.Store().Update(uid, func(p *contacts.Person) {
		for _, x := range p.Devices {
			if x.Host == d.Host {
				return
			}
		}
		p.Devices = append(p.Devices, d)
	}); err != nil {
		log.Printf("[contacts] new device: %v", err)
	}
}

// savePerson is leaving the new person's form: with a name and an address
// the card is made, else nothing is; the form starts afresh next time.
// (The menu's lock is held: no menu calls.)
func (a *homeApp) savePerson() {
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
	if _, err := a.Store().Update("", func(p *contacts.Person) {
		dr.card(p)
		p.Devices = devs
	}); err != nil {
		log.Printf("[contacts] new person: %v", err)
	}
}

// ---- settings ----

// settingsMenu: the contacts' settings, the privacy, this device, ghost
// mode, the menu's sounds, the screen's look (screenHooks.Look) and its own (screenHooks.Settings).
func (a *homeApp) settingsMenu() []menu.Item {
	items := []menu.Item{
		{Key: "profile", Text: lang.T(lang.HomeProfile), Open: a.profileMenu},
		{Key: "contacts", Text: lang.T(lang.WallStorage), Inline: true, Open: a.contactsSettingsMenu},
		{Key: "privacy", Text: lang.T(lang.PrivTitle), Open: func() []menu.Item {
			return a.privacySections(true)
		}},
		{Key: "device", Text: lang.T(lang.HomeDevice), Inline: true, Open: a.thisDeviceMenu},
		{Key: "sync", Text: lang.T(lang.SyncTitle), Open: a.syncMenu},
		a.interfaceItem(),
		a.appearanceItem(),
		a.voiceItem(),
	}
	a.mu.Lock()
	own := a.hooks.Settings
	a.mu.Unlock()
	if own != nil {
		items = append(items, own()...)
	}
	items = append(items, a.diagItem()) // last: how Say is connected
	return append(items, menu.BackItem(), menu.CloseItem())
}

// appearanceItem is «Внешность»: how we look, our camera over it and its
// groups (ghost mode's cover on it): the screen's own (the shape of faces,
// in groups), then Призрак, ghost mode's cover.
func (a *homeApp) appearanceItem() menu.Item {
	return menu.Item{Key: "look", Text: lang.T(lang.GhostLook), Camera: true, Open: func() []menu.Item {
		a.mu.Lock()
		h := a.hooks
		a.mu.Unlock()
		var items []menu.Item
		if h.Appearance != nil {
			items = h.Appearance("")
		}
		ghost := menu.Item{Key: "ghost", Text: lang.T(lang.FaceGhost), Open: func() []menu.Item {
			return append(a.ghostLookItems(), menu.BackItem(), menu.CloseItem())
		}}
		return append(items, ghost, menu.BackItem(), menu.CloseItem())
	}}
}

// interfaceItem is «Интерфейс»: the look (where one is offered) and the
// menu's sounds.
func (a *homeApp) interfaceItem() menu.Item {
	return menu.Item{Key: "interface", Text: lang.T(lang.HomeSkin), Inline: true, Open: func() []menu.Item {
		var items []menu.Item
		if it, ok := a.lookItem(); ok {
			items = append(items, it)
		}
		sounds := soundsItem()
		sounds.Apart = len(items) > 0 // apart from the look
		return append(items, sounds, menu.BackItem(), menu.CloseItem())
	}}
}

// lookItem is «Интерфейс» and the look chosen after it, opening the two
// to choose from (screenHooks.Look; false: none offered).
func (a *homeApp) lookItem() (menu.Item, bool) {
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
	return menu.Item{Key: "skin", Text: lang.T(lang.HomeSkin) + " " + name, Name: lang.T(lang.HomeSkin), Inline: true, Open: func() []menu.Item {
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
func (a *homeApp) contactsSettingsMenu() []menu.Item {
	sn := a.Store().Snapshot()
	sys := sn.Source == "os"
	var items []menu.Item
	if contacts.OSBookAvailable() {
		items = append(items, a.storageChoices(sn, false)...)
		if sys { // the book just connected: the folder's cards to move there
			if move := a.moveItems(); len(move) > 0 {
				move[0].Apart = true
				items = append(items, move...)
			}
		}
	}
	if !sys && !contacts.FolderFixed() {
		// The folder's path: the screen's own chooser of folders where it
		// has one; else entering it shows the folders from the top down to
		// the ones ours is among, ours ticked in the middle; < goes up.
		dir := sn.Dir
		items = append(items, menu.Item{Key: "dir", Text: tilde(dir), Field: &menu.Field{Placeholder: tilde(dir), Choose: "folder", Submit: func(path string) {
			if path != "" && path != dir {
				a.useFolder(path)
			}
		}}, Open: func() []menu.Item { return a.browse(fsRoot()) }, Enter: func() {
			a.newBrowse()
			menu.Get().Descend(pathKeys(filepath.Dir(dir)))
		}})
	}
	if !sys {
		items = append(items, a.phoneFolderItems()...)
	}
	if it, ok := a.historyFolderItem(); ok {
		items = append(items, it)
	}
	items = append(items, a.displayItem()) // which card is ours: Settings → Profile
	return append(items, menu.BackItem(), menu.CloseItem())
}

// phoneFolderItems: the folder of cards where the app alone reaches the
// system's (Phone): chosen in the system's own chooser, its name shown; then
// back to Say's.
func (a *homeApp) phoneFolderItems() []menu.Item {
	p := thePhone()
	if p == nil {
		return nil
	}
	use := func(uri string) {
		go func() { // aside: a folder's files are read
			if err := p.UseFolder(uri); err != nil {
				log.Printf("[contacts] the folder chosen: %v", err)
				menu.Get().Flash("dir", lang.T(lang.HomeNoAccess))
			}
			menu.Refresh()
		}()
	}
	name := p.FolderName()
	shown := name
	if shown == "" {
		shown = lang.T(lang.HomeChooseFolder)
	}
	items := []menu.Item{{Key: "dir", Field: &menu.Field{Placeholder: shown, Choose: "folder", Submit: func(uri string) {
		if uri != "" {
			use(uri)
		}
	}}}}
	if name != "" {
		items = append(items, menu.Item{Key: "dir:own", Text: lang.T(lang.HomeSayFolder), Do: func() { use("") }})
	}
	return items
}

// storageChoices: where the contacts come from, the system's address book
// or the folder, the one in use ticked (the system asks for access the
// first time); on the first start's page (wall) first «Not chosen», ticked
// until one is (the folder meanwhile): a no leaves it, the book chosen
// again then opens the system's settings.
func (a *homeApp) storageChoices(sn *contacts.Snapshot, wall bool) []menu.Item {
	sys := sn.Source == "os"
	a.mu.Lock()
	picked := !wall || a.storagePicked
	a.mu.Unlock()
	pick := func(on bool) {
		a.mu.Lock()
		a.storagePicked = on
		a.mu.Unlock()
	}
	var items []menu.Item
	if wall {
		items = append(items, menu.Item{Key: "s:none", Text: lang.T(lang.WallNone), Tick: !picked, Start: !picked, Do: func() {
			pick(false)
			if sys {
				a.useFolder(sn.Dir)
				a.setMove(0, 0)
			}
			menu.Refresh()
		}})
	}
	return append(items,
		menu.Item{Key: "os", Text: lang.T(lang.HomeOSBook), Tick: picked && sys, Start: picked && sys, Do: func() {
			if sys {
				pick(true)
				menu.Refresh()
				return
			}
			a.mu.Lock()
			denied := a.bookDenied
			a.mu.Unlock()
			switch {
			case wall && denied && contacts.OSBookStatus() != contacts.Granted: // the system said no: «Not chosen» still, its settings to let Say in
				openSettings()
				menu.Refresh()
			case wall: // the system asks; a no leaves «Not chosen», nothing said
				a.connectBook(func() { pick(true) })
			default:
				a.useOS()
			}
		}},
		menu.Item{Key: "folder", Text: lang.T(lang.HomeFolder), Tick: picked && !sys, Start: picked && !sys, Do: func() {
			pick(true)
			if sys {
				a.useFolder(sn.Dir)
				a.setMove(0, 0)
			}
			menu.Refresh()
		}})
}

// useOS switches to the system's address book once the system lets Say
// read it (the first time it asks the user: aside, the menu goes on): our
// card goes there, the folder's others are offered (ConnectSystem).
func (a *homeApp) useOS() {
	go func() {
		n, err := a.Store().ConnectSystem()
		if err != nil {
			api.LogV("[contacts] the system's address book: %v", err)
			menu.Get().BackTo("os")
			menu.Get().Flash("os", lang.T(lang.HomeNoAccess))
			return
		}
		a.setMove(n, 0)
	}()
}

// useFolder makes dir where the contacts come from.
func (a *homeApp) useFolder(dir string) {
	if err := a.Store().UseFolder(dir); err != nil {
		log.Printf("[contacts] %s: %v", dir, err)
	}
}

// displayItem: how people are named in the list.
func (a *homeApp) displayItem() menu.Item {
	return menu.Item{Key: "display", Text: lang.T(lang.HomeDisplay) + " " + lang.T(displayName[a.Store().Snapshot().Display]), Name: lang.T(lang.HomeDisplay), Inline: true, Open: a.displayMenu}
}

// addPersonItem is + under the line: a new person's form (the contacts,
// the cards to edit).
func (a *homeApp) addPersonItem() menu.Item {
	return menu.Item{Key: "+", Act: menu.ActAdd, Bottom: true, Open: a.newPersonMenu, Enter: a.newDraft("person"), Leave: a.savePerson}
}

// displayMenu is the ways to name people, the one chosen ticked; each shown
// as our own name looks in it (its name where our card lacks what it takes).
func (a *homeApp) displayMenu() []menu.Item {
	sn := a.Store().Snapshot()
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
			a.Store().SetDisplay(st.style)
		}})
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// myCardItem is our card's line: the cards, ours ticked.
func (a *homeApp) myCardItem() menu.Item {
	return menu.Item{Key: "card", Text: lang.T(lang.HomeMyCard), Name: lang.T(lang.HomeMyCard), Inline: true, Open: a.pickMeMenu}
}

// pickMeMenu is every card, ours ticked; choosing one makes it ours (in a
// folder its file is marked "me"; this Say's address goes on it); while none
// is, + makes a new one (a folder's file, or a card in the system's book).
func (a *homeApp) pickMeMenu() []menu.Item {
	sn := a.Store().Snapshot()
	var items []menu.Item
	for _, p := range sortedPeople(sn, sn.All) {
		p := p
		mine := sn.Me != nil && p.UID == sn.Me.UID
		items = append(items, menu.Item{Key: "p:" + p.UID, Text: p.Display(sn.Display), Tick: mine, Start: mine, Do: func() {
			if err := a.Store().TakeAsMe(p.UID); err != nil {
				log.Printf("[contacts] our card: %v", err)
			}
		}})
	}
	// One of them ours: nothing to add (the form that has just made it stays
	// until it is left).
	if sn.Me == nil || a.makingMe() {
		items = append(items, menu.Item{Key: "+", Act: menu.ActAdd, Bottom: true, Open: a.createMeMenu, Enter: a.newDraft("me"), Leave: a.newDraft("me")})
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// makingMe: the form of a new card of ours is open and has made one.
func (a *homeApp) makingMe() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	dr := a.drafts["me"]
	return dr != nil && dr.uid != ""
}

// createMeMenu makes our card: its picture, its names (this Say's address goes on it,
// labelled with this device's kind), written as soon as it has one.
func (a *homeApp) createMeMenu() []menu.Item {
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
		set := c.card
		if c.uid != "" { // made: its picture is changed on it
			set = c.names
		}
		uid, err := a.Store().CreateMe(c.uid, set)
		if err != nil {
			log.Printf("[contacts] our card: %v", err)
		}
		if uid != "" {
			a.mu.Lock()
			dr.uid = uid
			a.mu.Unlock()
		}
	}
	pic := a.draftPortrait("me", dr)
	a.mu.Lock()
	uid := dr.uid
	a.mu.Unlock()
	if p := a.Store().Snapshot().ByUID(uid); p != nil {
		pic = a.cardPortrait(p)
	}
	given := a.draftField("name", "given", &dr.given, lang.HomeGiven, commit)
	given.Start = true // typed at once, the picture above it
	return []menu.Item{
		a.photoItem(pic),
		given,
		a.draftField("name", "family", &dr.family, lang.HomeFamily, commit),
		a.draftField("", "middle", &dr.middle, lang.HomeMiddle, commit),
		a.draftField("name", "nick", &dr.nick, lang.HomeNick, commit),
		menu.BackItem(), menu.CloseItem(),
	}
}

// thisDeviceMenu is this device's label on our card, typed in at once;
// erased, it is the device's kind again (laptop, computer). Without a card
// of ours: choosing or making it first.
func (a *homeApp) thisDeviceMenu() []menu.Item {
	sn := a.Store().Snapshot()
	if sn.Me == nil {
		return []menu.Item{a.myCardItem(), menu.BackItem(), menu.CloseItem()}
	}
	current := ""
	var here *contacts.Device // this device on our card: its links
	for _, d := range sn.Me.Devices {
		if d.Host == sn.Self {
			current, here = d.Label, &d
			break
		}
	}
	items := []menu.Item{
		menu.Item{Key: "label", Start: true, Field: &menu.Field{Value: current, Placeholder: sn.Kind, Set: func(v string) {
			if v == "" {
				v = sn.Kind
			}
			if err := a.Store().SetHereLabel(v); err != nil {
				log.Printf("[contacts] this device's label: %v", err)
			}
		}}},
	}
	if here != nil { // this device's links, copied by a tap
		items = append(items, linkItems(*here)...)
	} else if d, err := contacts.ParseDevice(api.Address()); err == nil {
		items = append(items, linkItems(d)...)
	}
	return append(items, menu.BackItem(), menu.CloseItem())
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
func (a *homeApp) newBrowse() {
	a.mu.Lock()
	a.browsed = map[string]dirList{}
	a.mu.Unlock()
}

// dirList is a folder's folders (links to folders too) and its pictures,
// by name.
type dirList struct{ folders, pictures []string }

// folders is a folder's folders.
func (a *homeApp) folders(dir string) []string { return a.listDir(dir).folders }

// listDir is a folder's folders and pictures, read once while a chooser is
// open.
func (a *homeApp) listDir(dir string) dirList {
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
func (a *homeApp) browse(dir string) []menu.Item {
	return a.browseTo(dir, a.Store().Snapshot().Dir, a.useFolder, "dir")
}

// browseTo is browse for a folder in use current, use making one chosen
// the one, x back to the item closeTo (the history's folder too).
func (a *homeApp) browseTo(dir, current string, use func(string), closeTo string) []menu.Item {
	var items []menu.Item
	for _, name := range a.folders(dir) {
		sub := filepath.Join(dir, name)
		// Hidden folders are left out, but for the one on the way to ours.
		if strings.HasPrefix(name, ".") && sub != current && !strings.HasPrefix(current, sub+string(filepath.Separator)) {
			continue
		}
		it := menu.Item{Key: "dir:" + name, Text: name, Leaf: true, Open: func() []menu.Item { return a.browseTo(sub, current, use, closeTo) }, Enter: func() {
			use(sub)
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
	return append(items, menu.BackItem(), menu.Item{Key: "x", Close: true, CloseTo: closeTo})
}

// NetItems are the settings' switches (core's) as menu items: ✓ on, x off;
// Enter turns one. One the command line turned off stays off (Off: it
// blinks).
func NetItems() []menu.Item {
	forcedLAN, forcedP2P := api.NetLANForced(), api.NetDirectForced()
	lan, p2p := api.NetLAN(), api.NetDirect()
	return []menu.Item{
		{Key: "lan", Text: lang.T(lang.HomeLAN), State: menu.SwitchOf(lan), Off: forcedLAN, Do: func() { api.SetNetLAN(!lan) }},
		{Key: "p2p", Text: lang.T(lang.HomeP2P), State: menu.SwitchOf(p2p), Off: forcedP2P, Do: func() { api.SetNetDirect(!p2p) }},
	}
}

// soundsItem turns the menu's sounds.
func soundsItem() menu.Item {
	snd := MenuSounds()
	return menu.Item{Key: "sounds", Text: lang.T(lang.HomeMenuSounds), State: menu.SwitchOf(snd), Do: func() { SetMenuSounds(!snd) }}
}

// displayName names the ways names are shown (after Отображение контактов).
var displayName = map[string]lang.Key{
	contacts.ShowNick:        lang.HomeNick,
	contacts.ShowGivenFamily: lang.HomeShowGivenFamily,
	contacts.ShowFamilyGiven: lang.HomeShowFamilyGiven,
	contacts.ShowShort:       lang.HomeShowShort,
}
