package menus

import (
	"log"
	"path/filepath"
	"slices"
	"strings"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/contacts"
)

// The first start's steps, a wall: until our card is chosen (or made) and
// who gets our picture is, Say's menu is they alone (Root). Say run
// before with a card of ours skips them (contacts.Snapshot.Welcomed).
//
//	hello: Say's name and line, as the App Store has them; Start asks
//	       for the system's book where there is one;
//	book:  the system's book given: skipped; else the folder the
//	       contacts are kept in (changed here), and the system's book;
//	me:    the card the system knows as ours: «Is this you?»; else the
//	       cards to choose ours from, + a new one;
//	photo: who gets our picture with our card in a call; Done.
const (
	wallHello = ""
	wallBook  = "book"
	wallMe    = "me"
	wallPhoto = "photo"
)

// walled: the first start's steps are not done.
func (a *homeApp) walled() bool { return !a.Store().Snapshot().Welcomed }

// wallAt is the step shown: the one reached, the book's skipped once the
// system's is given.
func (a *homeApp) wallAt(sn *contacts.Snapshot) string {
	a.mu.Lock()
	step := a.wall
	a.mu.Unlock()
	if step == wallBook && sn.Source == "os" && !sn.NeedAccess {
		return wallMe
	}
	return step
}

// wallTo goes to a step.
func (a *homeApp) wallTo(step string) {
	a.mu.Lock()
	a.wall, a.wallOther, a.wallFind = step, false, ""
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
			{Key: "w:name", Text: lang.T(lang.WelcomeName)},
			{Key: "w:line", Text: lang.T(lang.WelcomeLine)},
			{Key: "w:start", Text: lang.T(lang.WelcomeStart), Start: true, Apart: true, Do: func() {
				if sn.NeedAccess {
					go a.Store().AskAccess() // the system asks; given, the next step is skipped
				}
				a.wallTo(wallBook)
			}},
		}
	case wallBook:
		items = a.wallBookItems(sn)
	case wallMe:
		items = a.wallMeItems(sn)
	default:
		items = a.wallPhotoItems(sn)
	}
	return append(items, menu.CloseItem())
}

// wallBookItems: the folder the contacts are kept in, to change; Continue;
// the system's book where there is one.
func (a *homeApp) wallBookItems(sn *contacts.Snapshot) []menu.Item {
	dir := sn.Dir
	items := []menu.Item{{Key: "w:folder", Text: lang.T(lang.WelcomeFolder)}}
	if contacts.FolderFixed() {
		items = append(items, menu.Item{Key: "w:dir", Text: tilde(dir)})
	} else {
		items = append(items, menu.Item{Key: "dir", Text: tilde(dir), Field: &menu.Field{Placeholder: tilde(dir), Choose: "folder", Submit: func(path string) {
			if path != "" && path != dir {
				a.useFolder(path)
			}
		}}, Open: func() []menu.Item { return a.browse(fsRoot()) }, Enter: func() {
			a.newBrowse()
			menu.Get().Descend(pathKeys(filepath.Dir(dir)))
		}})
	}
	items = append(items, menu.Item{Key: "w:go", Text: lang.T(lang.FormKeep), Start: true, Apart: true, Do: func() {
		if sn.Source != "os" {
			a.useFolder(dir) // chosen: not asked for the system's again
		}
		a.wallTo(wallMe)
	}})
	if contacts.OSBookAvailable() {
		items = append(items, menu.Item{Key: "w:os", Text: lang.T(lang.HomeOSBook), Do: func() {
			a.useOS()
			a.wallTo(wallMe)
		}})
	}
	return items
}

// wallMeItems: the card known as ours, «Is this you?»; else (or another
// asked for) every card to choose ours from, + a new one.
func (a *homeApp) wallMeItems(sn *contacts.Snapshot) []menu.Item {
	a.mu.Lock()
	other := a.wallOther
	a.mu.Unlock()
	if sn.Me != nil && !other {
		return []menu.Item{
			{Key: "w:you", Text: lang.T(lang.WelcomeIsYou)},
			{Key: "w:pic", Text: myName(sn), Picture: sn.Me.PhotoTag() != "", Avatar: avatar(sn.Me)},
			{Key: "w:me", Text: myName(sn)},
			{Key: "w:yes", Text: lang.T(lang.WelcomeYes), Start: true, Apart: true, Do: func() { a.wallTo(wallPhoto) }},
			{Key: "w:other", Text: lang.T(lang.WelcomeOther), Do: func() {
				a.mu.Lock()
				a.wallOther = true
				a.mu.Unlock()
				menu.Refresh()
			}},
		}
	}
	a.mu.Lock()
	find := a.wallFind
	a.mu.Unlock()
	// The name searched for: the cards narrowed as it is typed.
	look := func(v string) {
		a.mu.Lock()
		a.wallFind = v
		a.mu.Unlock()
		go menu.Refresh() // the cards (the menu's lock may be held here)
	}
	items := []menu.Item{
		{Key: "w:who", Text: lang.T(lang.WelcomeWho)},
		{Key: "w:find", Field: &menu.Field{Value: find, Placeholder: lang.T(lang.WelcomeFind), Set: look, Preview: look}},
	}
	n := 0
	for _, p := range sortedPeople(sn, sn.All) {
		p := p
		name := p.Display(sn.Display)
		if !nameHas(name, find) {
			continue
		}
		n++
		items = append(items, menu.Item{Key: "p:" + p.UID, Text: name, Avatar: avatar(p), Start: n == 1, Apart: n == 1, Do: func() {
			if err := a.Store().TakeAsMe(p.UID); err != nil {
				log.Printf("[contacts] our card: %v", err)
				return
			}
			a.wallTo(wallPhoto)
		}})
	}
	// + a new card of ours: its form; left with one made, it is asked
	// about («Is this you?»).
	return append(items, menu.Item{Key: "+", Act: menu.ActAdd, Bottom: true, Open: a.createMeMenu, Enter: a.newDraft("me"), Leave: func() {
		a.newDraft("me")()
		a.mu.Lock()
		a.wallOther = false
		a.mu.Unlock()
	}})
}

// wallPhotoItems: who gets our picture; Done ends the steps.
func (a *homeApp) wallPhotoItems(sn *contacts.Snapshot) []menu.Item {
	return []menu.Item{
		a.photoToItem(),
		{Key: "w:done", Text: lang.T(lang.WelcomeDone), Start: true, Apart: true, Do: func() {
			if err := a.Store().Welcome(); err != nil {
				log.Printf("[contacts] settings: %v", err)
			}
			a.wallTo(wallHello)
			menu.Get().GoTo([]string{"contacts"})
		}},
	}
}

// photoToItem is «Show my photo»: to anyone or to contacts, the one chosen
// ticked (a system look shows them in its place).
func (a *homeApp) photoToItem() menu.Item {
	to := a.Store().Snapshot().PhotoTo
	name := lang.WelcomePhotoAll
	if to == contacts.PhotoContacts {
		name = lang.WelcomePhotoContacts
	}
	return menu.Item{Key: "photo", Text: lang.T(lang.WelcomePhoto) + " " + lang.T(name), Name: lang.T(lang.WelcomePhoto), Inline: true, Open: a.photoToMenu}
}

func (a *homeApp) photoToMenu() []menu.Item {
	to := a.Store().Snapshot().PhotoTo
	var items []menu.Item
	for _, c := range []struct {
		to   string
		name lang.Key
	}{{contacts.PhotoAll, lang.WelcomePhotoAll}, {contacts.PhotoContacts, lang.WelcomePhotoContacts}} {
		c := c
		items = append(items, menu.Item{Key: "to:" + c.to, Text: lang.T(c.name), Tick: c.to == to, Start: c.to == to, Do: func() {
			if err := a.Store().SetPhotoTo(c.to); err != nil {
				log.Printf("[contacts] settings: %v", err)
			}
		}})
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// profileMenu is Settings → Profile: our card (its names, picture,
// devices), who gets our picture, which card is ours.
func (a *homeApp) profileMenu() []menu.Item {
	sn := a.Store().Snapshot()
	items := []menu.Item{
		{Key: "me", Text: myName(sn), Avatar: avatar(sn.Me), Open: a.myMenu},
		a.photoToItem(),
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
