package menus

import (
	"bytes"
	"errors"
	"log"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/contacts"
)

// The first start's steps, a wall: until they are done, Say's menu is they
// alone (Root), and Say is not in the network. Say run before with a card
// of ours skips them (contacts.Snapshot.Welcomed).
//
//	hello:   Say's name (the App Store's), how its calls go; Start;
//	profile: one page: our card made (its picture, names, About, filled
//	         in from the system's book where there is one); the contacts'
//	         storage, where the system has a book (the folder, the book
//	         connected when switched on: our card taken there, the
//	         folder's others moved when asked); the privacy's four
//	         modes (the people apart from them in Settings); Done, with
//	         both names and the storage chosen, ends the steps.
const (
	wallHello   = ""
	wallProfile = "profile"
)

// wallForm is the form of our card on the wall (a draft's).
const wallForm = "wall"

// walled: the first start's steps are not done.
func (a *homeApp) walled() bool { return !a.Store().Snapshot().Welcomed }

// noteWall closes wallOver once the steps are done (they are never undone).
func (a *homeApp) noteWall() {
	if !a.walled() {
		a.wallOnce.Do(func() { close(a.wallOver) })
	}
}

// wallAt is the step shown.
func (a *homeApp) wallAt(*contacts.Snapshot) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.wall
}

// wallTo goes to a step.
func (a *homeApp) wallTo(step string) {
	a.mu.Lock()
	a.wall, a.wallFind = step, ""
	a.mu.Unlock()
	menu.Refresh()
}

// wallItems are the step's lines (Root while walled).
func (a *homeApp) wallItems() []menu.Item {
	sn := a.Store().Snapshot()
	var items []menu.Item
	switch a.wallAt(sn) {
	case wallHello:
		items = []menu.Item{
			{Key: "w:name", Text: lang.T(lang.WelcomeName), Role: menu.RoleHello},
			{Key: "w:line", Text: lang.T(lang.WelcomeLine), Role: menu.RoleWords},
			{Key: "w:start", Text: lang.T(lang.WelcomeStart), Role: menu.RoleNext, Start: true, Apart: true, Do: a.wallBegin},
		}
	default:
		items = a.wallProfileItems(sn)
	}
	return append(items, menu.CloseItem())
}

// wallBegin: the steps begin in the folder (the system's book only once
// connected, step 3), our card's form filled with ours if there is one.
func (a *homeApp) wallBegin() {
	sn := a.Store().Snapshot()
	if !sn.Chosen {
		a.useFolder(sn.Dir)
	}
	dr := a.draftFor(wallForm)
	if me := a.Store().Snapshot().Me; me != nil {
		a.mu.Lock()
		if dr.uid == "" {
			dr.uid, dr.given, dr.family, dr.about, dr.birthday = me.UID, me.Given, me.Family, me.About, me.Birthday
		}
		a.mu.Unlock()
	}
	a.wallTo(wallProfile)
}

// wallProfileItems: the first start's page: our card's form (its
// picture, names, About; a birthday only as a card filled in from has
// it), filled in from the system's book where there is one; the contacts'
// storage there; the privacy's modes; Done writes our card, once it has
// both names, the first and the last, and where the contacts are kept is
// chosen (not «Not chosen»), and ends the steps.
func (a *homeApp) wallProfileItems(sn *contacts.Snapshot) []menu.Item {
	dr := a.draftFor(wallForm)
	given := a.draftField("name", "given", &dr.given, lang.HomeGiven, nil)
	given.Start = true
	family := a.draftField("name", "family", &dr.family, lang.HomeFamily, nil)
	given.Field.Typed, family.Field.Typed = true, true // Done waits for both
	items := []menu.Item{
		{Key: "w:title", Text: lang.T(lang.WallProfile), Role: menu.RoleTitle},
		a.photoItem(a.draftPortrait(wallForm, dr)),
		given,
		family,
		a.draftField("", "about", &dr.about, lang.HomeAbout, nil),
	}
	choice := contacts.OSBookAvailable()
	if choice {
		items = append(items, a.fillItem(dr),
			menu.Item{Key: "w:storage", Text: lang.T(lang.WallStorage), Name: lang.T(lang.HomeContacts), Note: lang.T(lang.WallStorageNote), Inline: true,
				Open: func() []menu.Item { return a.storageItems(a.Store().Snapshot()) }})
	}
	items = append(items, menu.Item{Key: "w:privacy", Text: lang.T(lang.PrivTitle), Note: lang.T(lang.PrivNote), Inline: true,
		Open: func() []menu.Item { return a.privacySections(false) }})
	putting := a.invFace.puts() // the picture goes on the form first
	a.mu.Lock()
	ready := !putting && dr.bothNames() && (!choice || a.storagePicked)
	a.mu.Unlock()
	return append(items, menu.Item{Key: "w:done", Text: lang.T(lang.WallDone), Role: menu.RoleNext, Apart: true, Off: !ready, Do: func() {
		if err := a.wallSaveMe(dr); err != nil {
			log.Printf("[contacts] our card: %v", err)
			return
		}
		if err := a.Store().Welcome(); err != nil {
			log.Printf("[contacts] settings: %v", err)
		}
		a.newDraft(wallForm)()
		a.wallTo(wallHello)
		menu.Get().GoTo([]string{"contacts"})
	}})
}

// wallSaveMe writes the form our card.
func (a *homeApp) wallSaveMe(dr *draft) error {
	a.mu.Lock()
	c := *dr
	a.mu.Unlock()
	if !c.bothNames() {
		return errors.New("no first or last name")
	}
	// Filled in from the system's book, and the contacts are in it now: that
	// card is ours, not a copy beside it; its picture, not chosen anew, stays.
	if sn := a.Store().Snapshot(); c.uid == "" && c.from != nil && sn.Source == "os" {
		if p := sn.Same(c.from); p != nil {
			c.uid = p.UID
			if p.PhotoTag() != "" && bytes.Equal(c.photo, c.fromPic) {
				c.photo = nil
			}
		}
	}
	uid, err := a.Store().CreateMe(c.uid, c.card)
	if uid != "" {
		a.mu.Lock()
		dr.uid = uid
		dr.photo, dr.face = nil, nil // on the card now
		a.mu.Unlock()
	}
	return err
}

// fillItem is «Fill in from the address book»: the system's window of
// contacts where the screen has one (a card chosen there needs no access
// to the book; it comes as a card's file), else the book's cards to
// choose from (the system asks for the book first).
func (a *homeApp) fillItem(dr *draft) menu.Item {
	return menu.Item{Key: "w:fill", Apart: true, Field: &menu.Field{Placeholder: lang.T(lang.WallFill), Choose: "contact", Submit: func(path string) {
		data, err := os.ReadFile(path)
		if err != nil {
			return
		}
		os.Remove(path) // the window's copy of the card
		if p, err := contacts.ReadCard(data); err == nil {
			a.fillFrom(dr, p, p.NewPhoto())
		}
	}}, Open: a.bookCardsMenu(dr)}
}

// fillFrom puts a card's on the form.
func (a *homeApp) fillFrom(dr *draft, p *contacts.Person, photo []byte) {
	a.mu.Lock()
	dr.from, dr.fromPic = p, nil
	dr.given, dr.family, dr.middle, dr.nick = p.Given, p.Family, p.Middle, p.Nick
	if p.Given+p.Family == "" {
		dr.given = p.Name()
	}
	if p.About != "" {
		dr.about = p.About
	}
	if p.Birthday != "" {
		dr.birthday = p.Birthday
	}
	if len(photo) > 0 {
		dr.photo = contacts.SquarePhoto(photo)
		dr.fromPic, dr.face = dr.photo, nil
	}
	a.mu.Unlock()
	menu.Get().BackTo("w:fill")
	menu.Refresh()
}

// bookCardsMenu is the system's book's cards to fill the form from, a name
// searched for narrowing them (a screen without the system's window).
func (a *homeApp) bookCardsMenu(dr *draft) func() []menu.Item {
	return func() []menu.Item {
		if contacts.OSBookStatus() != contacts.Granted && !contacts.OSBookAccess() {
			return []menu.Item{{Key: "w:denied", Text: lang.T(lang.WallDenied)}, menu.BackItem(), menu.CloseItem()}
		}
		b, err := contacts.LoadOS()
		if err != nil {
			log.Printf("[contacts] the system's address book: %v", err)
		}
		items := []menu.Item{a.findField()}
		a.mu.Lock()
		find := a.wallFind
		a.mu.Unlock()
		for _, p := range b.All {
			p := p
			if !nameHas(p.Name(), find) {
				continue
			}
			items = append(items, menu.Item{Key: "c:" + p.UID, Text: p.Name(), Do: func() {
				a.fillFrom(dr, p, contacts.OSPhoto(p.UID))
			}})
		}
		return append(items, menu.BackItem(), menu.CloseItem())
	}
}

// findField is the name searched for: the lines under it narrowed as it
// is typed.
func (a *homeApp) findField() menu.Item {
	a.mu.Lock()
	find := a.wallFind
	a.mu.Unlock()
	look := func(v string) {
		a.mu.Lock()
		a.wallFind = v
		a.mu.Unlock()
		go menu.Refresh() // the lines (the menu's lock may be held here)
	}
	return menu.Item{Key: "find", Field: &menu.Field{Value: find, Placeholder: lang.T(lang.WelcomeFind), Set: look, Preview: look}}
}

// storageItems: the first start's page's «Contacts storage», as
// Settings has it (the system's book or the folder) with «Not chosen»
// first; then the folder's other cards to move there once the book is
// in use.
func (a *homeApp) storageItems(sn *contacts.Snapshot) []menu.Item {
	items := a.storageChoices(sn, true)
	if sn.Source == "os" {
		items = append(items, a.moveItems()...)
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// moveItems: the folder's cards to move into the system's book, just
// connected (how many), or how many went.
func (a *homeApp) moveItems() []menu.Item {
	a.mu.Lock()
	moving, moved := a.moveN, a.movedN
	a.mu.Unlock()
	switch {
	case moving > 0:
		return []menu.Item{{Key: "s:move", Text: lang.T(lang.WallMove, moving), Do: a.moveFolder}}
	case moved > 0:
		return []menu.Item{{Key: "s:moved", Text: lang.T(lang.WallMoved, moved)}}
	}
	return nil
}

// connectBook connects the system's book (the system asks for it): our
// card goes there, done told; the folder's others with Say addresses are
// offered.
func (a *homeApp) connectBook(done func()) {
	go func() {
		n, err := a.Store().ConnectSystem()
		a.mu.Lock()
		a.bookDenied = errors.Is(err, contacts.ErrNoAccess)
		a.mu.Unlock()
		if err == nil {
			done()
		}
		if err != nil {
			log.Printf("[contacts] the system's address book: %v", err)
		}
		a.setMove(n, 0)
	}()
}

// moveFolder moves the folder's cards into the system's book.
func (a *homeApp) moveFolder() {
	go func() {
		n, err := a.Store().MoveFolder()
		if err != nil {
			log.Printf("[contacts] the folder's cards to the system's book: %v", err)
		}
		a.setMove(0, n)
	}()
}

func (a *homeApp) setMove(moving, moved int) {
	a.mu.Lock()
	a.moveN, a.movedN = moving, moved
	a.mu.Unlock()
	menu.Refresh()
}

// The privacy's sections' names and the modes'.
var privNames = map[string]lang.Key{
	contacts.PrivPhoto: lang.PrivPhoto, contacts.PrivAbout: lang.PrivAbout,
	contacts.PrivBirthday: lang.PrivBirthday, contacts.PrivCalls: lang.PrivCalls,
}

var modeNames = map[string]lang.Key{
	contacts.ModeAll: lang.PrivAll, contacts.ModeContacts: lang.PrivContacts, contacts.ModeNobody: lang.PrivNobody,
}

// apartNames are the names of the people apart from a section (who may
// call us: allowed and not; the others: shown and not).
func apartNames(section string) (never, always lang.Key) {
	if section == contacts.PrivCalls {
		return lang.PrivNeverAllow, lang.PrivAlwaysAllow
	}
	return lang.PrivNeverShow, lang.PrivAlwaysShow
}

// privacySections are the four sections, each its mode after its name,
// opening in its place: its modes alone (the first start's page), or with
// the people apart from it (Settings → Privacy), what a call may turn on
// (NetItems) under them.
func (a *homeApp) privacySections(apart bool) []menu.Item {
	var items []menu.Item
	for _, sec := range contacts.PrivSections {
		sec := sec
		r := a.Store().Privacy(sec)
		items = append(items, menu.Item{Key: "priv:" + sec, Text: lang.T(privNames[sec]) + " " + lang.T(modeNames[r.Mode]),
			Name: lang.T(privNames[sec]), Inline: true, Open: func() []menu.Item { return a.privacyMenu(sec, apart) }})
	}
	if apart {
		net := NetItems() // a block of its own
		net[0].Apart = true
		items = append(items, net...)
		items = append(items, menu.Item{Key: "services", Text: ServiceLookupName(), Open: func() []menu.Item {
			on := ServiceLookupEnabled()
			lines := paragraph("notice", ServiceLookupNotice())
			return append(lines, menu.Item{Key: "lookup", Text: ServiceLookupName(), State: menu.SwitchOf(on), Do: func() { setServiceLookup(!on) }}, menu.BackItem(), menu.CloseItem())
		}})
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// privacyMenu is a section's: everyone, our contacts, no one (the one on
// ticked), then (apart) the people apart from it, as the mode has them.
func (a *homeApp) privacyMenu(sec string, apart bool) []menu.Item {
	r := a.Store().Privacy(sec)
	var items []menu.Item
	for _, m := range []string{contacts.ModeAll, contacts.ModeContacts, contacts.ModeNobody} {
		m := m
		items = append(items, menu.Item{Key: "mode:" + m, Text: lang.T(modeNames[m]), Tick: r.Mode == m, Start: r.Mode == m, Do: func() {
			r := a.Store().Privacy(sec)
			r.Mode = m
			a.setPrivacy(sec, r)
		}})
	}
	if !apart {
		return append(items, menu.BackItem(), menu.CloseItem())
	}
	// Skip the extra choice when the rule has only one direction.
	neverCount, alwaysCount := a.exceptionCounts(r)
	var exceptions menu.Item
	switch {
	case r.HasNever() && r.HasAlways():
		exceptions = menu.Item{Key: "exceptions", Open: func() []menu.Item {
			r := a.Store().Privacy(sec)
			neverCount, alwaysCount := a.exceptionCounts(r)
			never, always := apartNames(sec)
			return []menu.Item{
				a.apartItem(sec, "never", never, neverCount),
				a.apartItem(sec, "always", always, alwaysCount),
				menu.BackItem(), menu.CloseItem(),
			}
		}}
		labelExceptions(&exceptions, lang.PrivExceptions, neverCount+alwaysCount)
	case r.HasNever():
		exceptions = a.apartItem(sec, "never", lang.PrivExceptions, neverCount)
	default:
		exceptions = a.apartItem(sec, "always", lang.PrivExceptions, alwaysCount)
	}
	exceptions.Apart = true
	items = append(items, exceptions)
	return append(items, menu.BackItem(), menu.CloseItem())
}

func (a *homeApp) setPrivacy(sec string, r contacts.Rule) {
	if err := a.Store().SetPrivacy(sec, r); err != nil {
		log.Printf("[contacts] settings: %v", err)
	}
	menu.Refresh()
}

func labelExceptions(it *menu.Item, name lang.Key, n int) {
	it.Name = lang.T(name)
	it.Text = it.Name
	if n > 0 {
		it.Text += " " + strconv.Itoa(n)
	}
}

func (a *homeApp) apartItem(sec, list string, name lang.Key, n int) menu.Item {
	it := menu.Item{Key: list, Open: func() []menu.Item { return a.apartMenu(sec, list) }, Leave: func() {
		a.mu.Lock()
		a.wallFind = ""
		a.mu.Unlock()
	}}
	labelExceptions(&it, name, n)
	return it
}

// Count only selectable contacts. Stored address rules still apply to calls.
func (a *homeApp) exceptionCounts(r contacts.Rule) (never, always int) {
	if len(r.Never)+len(r.Always) == 0 {
		return 0, 0
	}
	selected := make(map[string]bool, len(r.Never)+len(r.Always))
	for _, id := range r.Always {
		selected[id] = true
	}
	for _, id := range r.Never {
		selected[id] = false
	}
	for _, p := range a.Store().Snapshot().People {
		if allow, ok := selected[p.UID]; ok {
			if allow {
				always++
			} else {
				never++
			}
		}
	}
	return never, always
}

// Exceptions are selected by contact, regardless of how many devices called.
func (a *homeApp) apartMenu(sec, list string) []menu.Item {
	sn := a.Store().Snapshot()
	r := a.Store().Privacy(sec)
	in := r.Never
	if list == "always" {
		in = r.Always
	}
	a.mu.Lock()
	find := a.wallFind
	a.mu.Unlock()
	toggle := func(who string) func() {
		return func() {
			r := a.Store().Privacy(sec)
			r.Never = slices.DeleteFunc(r.Never, func(w string) bool { return w == who })
			r.Always = slices.DeleteFunc(r.Always, func(w string) bool { return w == who })
			if !slices.Contains(in, who) {
				if list == "never" {
					r.Never = append(r.Never, who)
				} else {
					r.Always = append(r.Always, who)
				}
			}
			a.setPrivacy(sec, r)
		}
	}
	items := []menu.Item{a.findField()}
	for _, p := range sortedPeople(sn, sn.People) {
		name := p.Display(sn.Display)
		if !nameHas(name, find) {
			continue
		}
		items = append(items, menu.Item{Key: "p:" + p.UID, Text: name, Avatar: avatar(p), Tick: slices.Contains(in, p.UID), Do: toggle(p.UID)})
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// profileMenu is Settings → Profile: our card (its names, picture, About,
// birthday, devices), which card is ours.
func (a *homeApp) profileMenu() []menu.Item {
	sn := a.Store().Snapshot()
	items := []menu.Item{
		{Key: "me", Text: myName(sn), Avatar: avatar(sn.Me), Open: a.myMenu},
	}
	if !sn.SystemMe { // the system knows ours (macOS's My Card): nothing to choose
		items = append(items, a.myCardItem())
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// nameHas: every word of find begins a word of name (case aside); an
// empty find is in every name.
func nameHas(name, find string) bool {
	words := strings.Fields(strings.ToLower(name))
	for _, w := range strings.Fields(strings.ToLower(find)) {
		if !slices.ContainsFunc(words, func(n string) bool { return strings.HasPrefix(n, w) }) {
			return false
		}
	}
	return true
}
