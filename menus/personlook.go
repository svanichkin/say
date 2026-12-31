package menus

import (
	"bytes"
	"log"
	"sync"
	"time"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/contacts"
)

// A contact's own look: Внешность on their card has the items of Settings →
// Внешность but ghost mode's, their picture over them. What is chosen is
// the app's bytes (SetAppearance's), kept on the card (contacts' Look).

// personLookWait is how long after the last change a look goes on to the
// card: a slider moved is one change, not a card written at each step.
const personLookWait = 700 * time.Millisecond

// personLooks are the looks as they are shown: by the cards of a snapshot,
// over them those not on their cards yet.
var personLooks struct {
	sync.Mutex
	of      *contacts.Snapshot
	by      map[string][]byte
	waiting map[string]*lookWaiting
}

type lookWaiting struct {
	look  []byte
	timer *time.Timer
}

// personLookItem is Внешность of the contact p; ok false: our own card
// (Settings has ours), or an app with none.
func (a *homeApp) personLookItem(p *contacts.Person) (it menu.Item, ok bool) {
	a.mu.Lock()
	appearance := a.hooks.Appearance
	a.mu.Unlock()
	if me := a.Store().Snapshot().Me; appearance == nil || me != nil && me.UID == p.UID {
		return it, false
	}
	uid := p.UID
	return menu.Item{Key: "look", Text: lang.T(lang.GhostLook), Open: func() []menu.Item {
		var head []menu.Item
		if p := a.Store().Snapshot().ByUID(uid); p != nil {
			head = []menu.Item{{Key: "shown", Text: lang.T(lang.HomePhoto), Avatar: avatar(p), Picture: true}}
		}
		return append(appearance(uid, head...), menu.BackItem(), menu.CloseItem())
	}}, true
}

// PersonLook is the look of the contact alone (nil: none), the app's bytes.
func PersonLook(uid string) []byte {
	a, err := theMenu()
	if err != nil {
		return nil
	}
	sn := a.Store().Snapshot()
	l := &personLooks
	l.Lock()
	defer l.Unlock()
	if w := l.waiting[uid]; w != nil {
		return w.look
	}
	if l.of != sn { // asked with each picture drawn: the cards gone through once
		l.of, l.by = sn, map[string][]byte{}
		for _, p := range sn.All {
			if len(p.Look()) > 0 && (sn.Me == nil || p.UID != sn.Me.UID) {
				l.by[p.UID] = p.Look()
			}
		}
	}
	return l.by[uid]
}

// SetPersonLook shows the contact so at once (nil: as everyone), and keeps it
// on their card a moment later.
func SetPersonLook(uid string, look []byte) {
	a, err := theMenu()
	if err != nil {
		return
	}
	w := &lookWaiting{look: look}
	l := &personLooks
	l.Lock()
	defer l.Unlock()
	if l.waiting == nil {
		l.waiting = map[string]*lookWaiting{}
	}
	if was := l.waiting[uid]; was != nil {
		was.timer.Stop()
	}
	l.waiting[uid] = w
	w.timer = time.AfterFunc(personLookWait, func() { a.keepPersonLook(uid, w) })
}

func (a *homeApp) keepPersonLook(uid string, w *lookWaiting) {
	if p := a.Store().Snapshot().ByUID(uid); p != nil && !bytes.Equal(p.Look(), w.look) {
		if _, err := a.Store().Update(uid, func(p *contacts.Person) { p.SetLook(w.look) }); err != nil {
			log.Printf("[contacts] a contact's look: %v", err)
		}
	}
	l := &personLooks
	l.Lock()
	defer l.Unlock()
	if l.waiting[uid] == w { // not another chosen meanwhile
		delete(l.waiting, uid)
	}
}
