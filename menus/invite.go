package menus

import (
	"net/url"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/contacts"
)

// InvitePage is the page an invitation opens (docs/me in the repository,
// on GitHub Pages; it takes no "/" before the #): who invites, a download of Say for the device it is
// opened on, a call to the one who invites.
const InvitePage = "https://svanichkin.github.io/say/me"

// InviteLink is the page with what it shows after the #, which no server
// sees, in Braille patterns: this device's address as its Braille link has
// it (say:// left out: the page opens say://<it>; its length is known), our
// name, a pattern a byte of its UTF-8, and our face (menus/dots; nil: none)
// as a smiley, its bytes hidden after it: a link that loses them on its way
// is good without. Nothing escaped: the link is given away as text, read as
// it is. "" without an address.
func InviteLink(name string, d contacts.Device, face []byte) string {
	return passLink(name, d, nil, face)
}

// passLink inserts the optional Braille pass between the address and name.
// A pass that cannot be written: "", no link that lost it.
func passLink(name string, d contacts.Device, pass, face []byte, others ...contacts.Device) string {
	addr := strings.TrimPrefix(d.BrailleLink(), "say://")
	if addr == "" || len(pass) > 0 && contacts.PassText(pass) == "" {
		return ""
	}
	link := InvitePage + "#" + addr + contacts.PassText(pass) + brailleText(strings.TrimSpace(name))
	// Keep the first address, pass and name in their original positions.
	// Older readers ignore the suffix. A comma cannot occur in Braille.
	seen := map[string]bool{addr: true}
	var extra strings.Builder
	for _, device := range others {
		address := strings.TrimPrefix(device.BrailleLink(), "say://")
		if address == "" || seen[address] {
			continue
		}
		seen[address] = true
		extra.WriteByte(',')
		extra.WriteString(address)
	}
	link += extra.String()
	if len(face) > 0 {
		link += "🙂" + hiddenBytes(face)
	}
	return link
}

// hiddenBytes is z in Unicode's 256 variation selectors, one a byte: nothing
// is seen of them after a letter.
func hiddenBytes(z []byte) string {
	var b strings.Builder
	for _, c := range z {
		if c < 16 {
			b.WriteRune(0xFE00 + rune(c))
		} else {
			b.WriteRune(0xE0100 + rune(c) - 16)
		}
	}
	return b.String()
}

// brailleText is s a Braille pattern a byte (U+2800 + the byte).
func brailleText(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		b.WriteRune(rune(0x2800 + int(s[i])))
	}
	return b.String()
}

// inviteLink is the invitation shown now from this device: our card's name
// as the settings show names (the nickname, where that is chosen), this
// device's address and current pass, then other devices in the same link.
func (a *homeApp) inviteLink() string { return a.invitation(false) }

// Cameras expect an ASCII URL. Keep the same page and fragment format,
// omitting the embedded photo and unusually long names to limit QR density.
// The pass is the current one (none active: none; nothing is made here, the
// menu drawn again makes no secret).
func (a *homeApp) invitation(qr bool) string { return a.passInvitation(qr, a.Store().Invitation()) }

func (a *homeApp) passInvitation(qr bool, pass []byte) string {
	sn := a.Store().Snapshot()
	if sn.Self == "" {
		return ""
	}
	// Until the card names this device, the port Say listens on.
	d, name := contacts.Device{Host: sn.Self, Port: sn.Port}, ""
	self := contacts.Braille(sn.Self) // the same however a card writes it
	var others []contacts.Device
	if sn.Me != nil {
		name = sn.Me.Display(sn.Display)
		others = append(others, sn.Me.Devices...)
		for _, md := range sn.Me.Devices {
			if contacts.Braille(md.Host) == self {
				d = md
				break
			}
		}
	}
	// Linked devices may already be known before the card has synced.
	// Prefer the card's explicit port over the directory's default.
	if circle := a.Store().Circle(); circle != nil {
		known := map[string]bool{self: true}
		for _, md := range others {
			known[contacts.Braille(md.Host)] = true
		}
		for _, host := range circle.Peers() {
			if !known[contacts.Braille(host)] {
				others = append(others, contacts.Device{Host: host, Port: contacts.DefaultPort})
			}
		}
	}
	if qr {
		if len(name) > 48 {
			name = ""
		}
		// Too long for a QR: the name goes first. No address is ever left
		// out, rather there is no QR (the link itself has them all).
		for _, shown := range []string{name, ""} {
			link := passLink(shown, d, pass, nil, others...)
			if link == "" {
				return ""
			}
			link = InvitePage + "#" + url.PathEscape(strings.TrimPrefix(link, InvitePage+"#"))
			if qrCode(link) != nil {
				return link
			}
		}
		return ""
	}
	return passLink(name, d, pass, a.invFace.now(a.faceOf(sn.Me)), others...)
}

// noOneCalls: «Who can call me» is «No one»: the links made are managed,
// none is made or given away.
func (a *homeApp) noOneCalls() bool {
	return a.Store().Privacy(contacts.PrivCalls).Mode == contacts.ModeNobody
}

// The native Apple list creates only on +. Other views still show the
// original sharing shortcuts on the first visit.
func (a *homeApp) inviteItem() menu.Item {
	return menu.Item{Key: "invite", Text: lang.T(lang.HomeInvite), Open: a.inviteMenu, Enter: func() {
		if (runtime.GOOS == "darwin" || runtime.GOOS == "ios") && !a.classicLook() {
			return
		}
		st := a.Store()
		if len(st.Invitations()) == 0 && st.NewInvitation() != nil {
			menu.Refresh()
		}
	}}
}

// Resolve the same invitation again when the sharing sheet is ready.
// An expired or disabled link must never turn into an unrestricted one.
func (a *homeApp) inviteShareItems(id string) []menu.Item {
	items, qr := a.inviteContent(id)
	if qr.Avatar != nil {
		items = append(items, menu.Item{Key: "show-qr", Icon: "qrcode", Text: lang.T(lang.SyncShowQR), Direct: true, Open: func() []menu.Item {
			qr, ok := a.inviteQRItem(a.Store().InvitationSecret(id))
			if !ok {
				return []menu.Item{menu.BackItem(), menu.CloseItem()}
			}
			return []menu.Item{qr, menu.BackItem(), menu.CloseItem()}
		}})
	}
	return items
}

// Resolve the QR separately from the clipboard action so the classic
// column can display it directly without a nested page.
func (a *homeApp) inviteContent(id string) ([]menu.Item, menu.Item) {
	secret := a.Store().InvitationSecret(id)
	if secret == nil {
		return nil, menu.Item{}
	}
	items := a.inviteActions(func() string {
		if p := a.Store().InvitationSecret(id); p != nil {
			return a.passInvitation(false, p)
		}
		return ""
	})
	qr, _ := a.inviteQRItem(secret)
	return items, qr
}

// Only the share row hands off to the system. Both actions wait for the
// same photo and resolve the same invitation when pressed.
func (a *homeApp) inviteActions(link func() string) []menu.Item {
	copyLink := menu.Item{Key: "copy", Text: lang.T(lang.InviteCopy), Icon: "copy-link",
		Flash: lang.T(lang.HomeCopied), Wait: a.readyFace, Busy: a.invFace.busy(),
		Do: func() {
			if l := link(); l != "" {
				menu.Copy(l)
			}
		},
	}
	// Screens without a share sheet use Do as a clipboard fallback.
	share := copyLink
	share.Key, share.Icon, share.Text, share.Link = "share", "share", lang.T(lang.HomeShareLink), link
	return []menu.Item{share, copyLink}
}

// inviteQRItem is the QR of an active link's pass (nil: none, no QR).
func (a *homeApp) inviteQRItem(pass []byte) (menu.Item, bool) {
	if pass == nil {
		return menu.Item{}, false
	}
	link := a.passInvitation(true, pass)
	if link == "" {
		return menu.Item{}, false
	}
	return qrItem(inviteQRPrefix + qrTag(link)), true
}

// Expiry changes the available actions even when the book hasn't changed.
// Cached menu columns need a refresh at the first outstanding deadline.
type inviteExpiry struct {
	mu    sync.Mutex
	end   time.Time
	timer *time.Timer
}

func (a *homeApp) displayedInvitations() []contacts.InvitationInfo {
	w := &a.invExpiry
	w.mu.Lock()
	defer w.mu.Unlock()
	links := a.Store().Invitations()
	var end time.Time
	for _, in := range links {
		if in.Active && !in.Expires.IsZero() && (end.IsZero() || in.Expires.Before(end)) {
			end = in.Expires
		}
	}
	if !end.Equal(w.end) {
		if w.timer != nil {
			w.timer.Stop()
			w.timer = nil
		}
		w.end = end
		if !end.IsZero() {
			w.timer = time.AfterFunc(time.Until(end), menu.Refresh)
		}
	}
	return links
}

// Only the newest link can be shared here. Older links require an
// explicit choice, even when the newest link has expired.
func (a *homeApp) inviteMenu() []menu.Item {
	st := a.Store()
	nobody := a.noOneCalls()
	links := a.displayedInvitations()
	var items []menu.Item
	if nobody {
		items = append(items, menu.Item{Key: "nobody", Text: lang.T(lang.InviteNobody)})
	} else if len(links) == 0 {
		// Some views can share before their Enter callback arrives.
		items = a.inviteActions(func() string {
			if len(st.Invitations()) == 0 {
				if p := st.NewInvitation(); p != nil {
					return a.passInvitation(false, p)
				}
			}
			return ""
		})
	} else {
		in := links[0]
		if !in.Active {
			items = append(items, menu.Item{Key: "state", Text: inviteRow(in, time.Now())})
		} else {
			if len(links) > 1 || in.Name != "" || in.Limit > 0 || !in.Expires.IsZero() {
				items = append(items, menu.Item{Key: "current", Role: menu.RoleSection, Text: inviteSummary(in)})
			}
			items = append(items, a.inviteShareItems(in.ID)...)
		}
	}
	if !nobody {
		items = append(items, menu.Item{Key: "+", Icon: "add-link", Text: lang.T(lang.InviteNew), Apart: true, Direct: true,
			Open: a.newInviteMenu, Enter: a.newInviteDraft})
	}
	if len(links) > 0 {
		items = append(items, menu.Item{Key: "links", Icon: "links", Text: lang.T(lang.InviteLinks), Direct: true, Open: a.inviteList})
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

func (a *homeApp) inviteList() []menu.Item {
	var items []menu.Item
	now := time.Now()
	for _, in := range a.Store().Invitations() {
		id := in.ID
		items = append(items, menu.Item{Key: inviteKey(id), Text: inviteRow(in, now), Direct: true,
			Open: func() []menu.Item { return a.inviteLinkMenu(id) }})
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

func inviteKey(id string) string { return "l:" + id }

// inviteTitle tells a link from the others: its name, or when it was made.
func inviteTitle(in contacts.InvitationInfo) string {
	if in.Name != "" {
		return in.Name
	}
	return lang.T(lang.InviteCreated, inviteTime(in.Created))
}

// Show the restrictions before the user sends the current link.
func inviteSummary(in contacts.InvitationInfo) string {
	parts := []string{inviteTitle(in)}
	if in.Limit > 0 || in.Count > 0 {
		parts = append(parts, inviteUsage(in))
	}
	if !in.Expires.IsZero() {
		parts = append(parts, lang.T(lang.InviteUntil, inviteTime(in.Expires)))
	}
	return strings.Join(parts, " · ")
}

func inviteTime(t time.Time) string {
	if lang.Language() == "ru" {
		return t.Local().Format("02.01.2006 в 15:04")
	}
	return t.Local().Format("2006-01-02 15:04")
}

func inviteStatus(in contacts.InvitationInfo, now time.Time) string {
	if k := inviteState(in, now); k != lang.InviteActive {
		if in.Count > 0 {
			return inviteUsage(in) + " · " + lang.T(k)
		}
		return lang.T(k)
	}
	status := inviteUsage(in)
	if !in.Expires.IsZero() {
		status += " · " + lang.T(lang.InviteUntil, inviteTime(in.Expires))
	}
	return status
}

func inviteRow(in contacts.InvitationInfo, now time.Time) string {
	return inviteTitle(in) + " · " + inviteStatus(in, now)
}

// inviteState is what a link is now: disabled, expired, used up, active,
// or not active for no reason of its own (no one may call us).
func inviteState(in contacts.InvitationInfo, now time.Time) lang.Key {
	switch {
	case in.Disabled:
		return lang.InviteDisabled
	case !in.Expires.IsZero() && !now.Before(in.Expires):
		return lang.InviteExpired
	case in.Limit > 0 && in.Count >= in.Limit:
		return lang.InviteUsedUp
	case in.Active:
		return lang.InviteActive
	}
	return lang.InvitePaused
}

// inviteLinkMenu: a link's own column. Active: «Поделиться ссылкой» and its
// QR. Then what it is, how many it brought (of how many), till when, when
// made, and «Деактивировать» while it may still invite (a first press asks
// again). A link gone: only the ways back.
func (a *homeApp) inviteLinkMenu(id string) []menu.Item {
	st := a.Store()
	var in contacts.InvitationInfo
	found := false
	for _, x := range st.Invitations() {
		if x.ID == id {
			in, found = x, true
			break
		}
	}
	if !found {
		return []menu.Item{menu.BackItem(), menu.CloseItem()}
	}
	items := a.inviteShareItems(id)
	if in.Active {
		items = append(items, a.editInviteItem(in))
	}
	state := inviteState(in, time.Now())
	count := inviteUsage(in)
	term := lang.T(lang.InviteForever)
	if !in.Expires.IsZero() {
		term = lang.T(lang.InviteUntil, inviteTime(in.Expires))
	}
	if in.Name != "" {
		items = append(items, menu.Item{Key: "name", Text: in.Name})
	}
	items = append(items,
		menu.Item{Key: "state", Text: lang.T(state)},
		menu.Item{Key: "count", Text: count},
		menu.Item{Key: "term", Text: term},
		menu.Item{Key: "created", Text: lang.T(lang.InviteCreated, inviteTime(in.Created))},
	)
	if state == lang.InviteActive || state == lang.InvitePaused {
		items = append(items, a.disableInvite(id))
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// Use the saved name when updating limits on an existing invitation.
func (a *homeApp) editInviteItem(in contacts.InvitationInfo) menu.Item {
	return menu.Item{Key: "edit", Text: lang.T(lang.InviteEdit), Direct: true,
		Open: func() []menu.Item {
			d := &inviteDraft{id: in.ID, name: in.Name, limit: in.Limit, lifetime: in.Lifetime, used: in.Count}
			actions := a.inviteShareItems(in.ID)
			for i := range actions {
				it := &actions[i]
				switch it.Key {
				case "share":
					it.Act = menu.ActShare
				case "copy":
					it.Act = menu.ActCopy
				case "show-qr":
					it.Act = menu.ActQR
				default:
					continue
				}
				it.Name, it.Text, it.Bottom = it.Text, "", true
			}
			return a.inviteForm(d, append(actions, a.deleteInviteItem(in.ID))...)
		}}
}

func (a *homeApp) deleteInviteItem(id string) menu.Item {
	return deleteItem(func() {
		if err := a.Store().DeleteInvitation(id); err != nil {
			menu.Get().Flash("del", lang.T(lang.InviteFailed))
			return
		}
		menu.Get().GoTo(a.callPath("invite"))
	})
}

func (a *homeApp) saveInviteEdit(d *inviteDraft, key string) {
	if d.id == "" {
		return
	}
	name, limit, lifetime := d.get()
	if err := a.Store().UpdateInvitation(d.id, name, limit, lifetime); err != nil {
		menu.Get().Flash(key, lang.T(lang.InviteFailed))
	}
}

func (a *homeApp) disableInvite(id string) menu.Item {
	return menu.Item{Key: "disable", Text: lang.T(lang.InviteDisable), Apart: true, Danger: true,
		Confirm: lang.T(lang.InviteDisableSure), Do: func() {
			if err := a.Store().DisableInvitation(id); err != nil {
				menu.Get().Flash("disable", lang.T(lang.InviteFailed))
				return
			}
			menu.Refresh() // no share, no QR, what it is now
		}}
}

// inviteDraft is the link being made (+): its name, how many it may bring
// (0: no limit), how long it lasts (0: for good).
type inviteDraft struct {
	mu       sync.Mutex
	id       string
	name     string
	limit    int
	used     int
	lifetime time.Duration
	classic  bool
}

func (a *homeApp) inviteDraft() *inviteDraft { return &a.invForm }

// newInviteDraft: + entered, the form as it is at first (no limits).
func (a *homeApp) newInviteDraft() {
	d := a.inviteDraft()
	d.mu.Lock()
	d.name, d.limit, d.lifetime = "", 0, 0
	d.mu.Unlock()
}

func (d *inviteDraft) get() (string, int, time.Duration) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.name, d.limit, d.lifetime
}

// The terms a link may be made for, and the numbers of people offered.
var (
	inviteTerms = []struct {
		d time.Duration
		k lang.Key
	}{
		{0, lang.InviteNoLimit},
		{time.Hour, lang.InviteHour},
		{24 * time.Hour, lang.InviteDay},
		{48 * time.Hour, lang.InviteTwoDays},
		{7 * 24 * time.Hour, lang.InviteWeek},
		{30 * 24 * time.Hour, lang.InviteMonth},
	}
	invitePeople = []int{0, 1, 2, 5, 10, 25, 50, 100}
)

// Bounds the core keeps a link to.
const (
	inviteMaxLimit = 100000
	inviteMaxName  = 64
)

func inviteTermName(d time.Duration) string {
	for _, t := range inviteTerms {
		if t.d == d {
			return lang.T(t.k)
		}
	}
	return d.String()
}

func invitePeopleName(n int) string {
	if n == 0 {
		return lang.T(lang.InviteNoLimit)
	}
	return strconv.Itoa(n)
}

// newInviteMenu: the link to make: its name (not needed), its term and how
// many people it may bring (no limits at first), and «Создать».
func (a *homeApp) newInviteMenu() []menu.Item {
	d := a.inviteDraft()
	name, _, _ := d.get()
	field := menu.Item{Key: "inv:name", Field: &menu.Field{Value: name, Placeholder: lang.T(lang.InviteName), Live: true, Set: func(v string) {
		if utf8.RuneCountInString(v) > inviteMaxName {
			v = string([]rune(v)[:inviteMaxName])
		}
		d.mu.Lock()
		d.name = v
		d.mu.Unlock()
	}}}
	create := menu.Item{Key: "inv:create", Text: lang.T(lang.InviteCreate), Act: menu.ActSave, Apart: true, Do: func() { a.createInvite(d) }}
	return append([]menu.Item{field}, a.inviteForm(d, create)...)
}

func (a *homeApp) inviteForm(d *inviteDraft, actions ...menu.Item) []menu.Item {
	_, limit, lifetime := d.get()
	items := []menu.Item{
		{Key: "inv:term", Text: lang.T(lang.InviteTerm) + " " + inviteTermName(lifetime), Name: lang.T(lang.InviteTerm), Inline: true,
			Open: func() []menu.Item { return a.inviteTermMenu(d) }},
		{Key: "inv:people", Text: lang.T(lang.InvitePeople) + " " + invitePeopleName(limit), Name: lang.T(lang.InvitePeople), Inline: d.id != "" && !d.classic,
			Open: func() []menu.Item { return a.invitePeopleMenu(d) }},
	}
	items = append(items, actions...)
	return append(items, menu.BackItem(), menu.CloseItem())
}

// inviteTermMenu: the terms, the one chosen ticked.
func (a *homeApp) inviteTermMenu(d *inviteDraft) []menu.Item {
	_, _, at := d.get()
	var items []menu.Item
	for _, t := range inviteTerms {
		if d.id == "" && !d.classic && t.k == lang.InviteTwoDays {
			continue
		}
		t := t
		items = append(items, menu.Item{Key: "t:" + t.d.String(), Text: lang.T(t.k), Tick: t.d == at, Start: t.d == at, Do: func() {
			d.mu.Lock()
			d.lifetime = t.d
			d.mu.Unlock()
			a.saveInviteEdit(d, "inv:term")
			menu.Refresh()
		}})
	}
	return append(items, menu.BackItem(), menu.CloseItem())
}

// invitePeopleMenu: how many people the link may bring, the one chosen
// ticked, and a number of one's own (0 to inviteMaxLimit, 0: no limit).
func (a *homeApp) invitePeopleMenu(d *inviteDraft) []menu.Item {
	_, at, _ := d.get()
	var items []menu.Item
	own := true
	limits := invitePeople
	if d.id != "" && !d.classic && !slices.Contains(limits, at) {
		limits = append(slices.Clone(limits), at)
		slices.Sort(limits)
	}
	for _, n := range limits {
		if d.id != "" && n != 0 && n <= d.used {
			continue
		}
		n := n
		if n == at {
			own = false
		}
		items = append(items, menu.Item{Key: "n:" + strconv.Itoa(n), Text: invitePeopleName(n), Tick: n == at, Start: n == at, Do: func() {
			d.mu.Lock()
			d.limit = n
			d.mu.Unlock()
			a.saveInviteEdit(d, "inv:people")
			menu.Refresh()
		}})
	}
	if d.id != "" && !d.classic {
		return append(items, menu.BackItem(), menu.CloseItem())
	}
	value := ""
	if own {
		value = strconv.Itoa(at)
	}
	custom := own && a.classicLook()
	items = append(items, menu.Item{Key: "n:own", Apart: true, Start: custom, Tick: custom, Field: &menu.Field{Value: value, Placeholder: lang.T(lang.InvitePeopleOwn), Set: func(v string) {
		v = strings.TrimSpace(v)
		if v == "" {
			if !custom {
				return
			}
			v = "0" // clearing a custom value restores the default
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > inviteMaxLimit {
			go menu.Get().Blink("n:own") // the menu's lock may be held here
			return
		}
		d.mu.Lock()
		d.limit = n
		d.mu.Unlock()
		a.saveInviteEdit(d, "n:own")
		go menu.Refresh() // the tick (the menu's lock may be held here)
	}}})
	return append(items, menu.BackItem(), menu.CloseItem())
}

// createInvite makes the link drafted and opens it, from the list.
func (a *homeApp) createInvite(d *inviteDraft) {
	if a.noOneCalls() {
		menu.Get().Flash("inv:create", lang.T(lang.InviteNobody))
		return
	}
	name, limit, lifetime := d.get()
	id, err := a.Store().CreateInvitation(name, limit, lifetime)
	if err != nil {
		menu.Get().Flash("inv:create", lang.T(lang.InviteFailed))
		return
	}
	a.newInviteDraft()
	path := a.callPath("invite")
	if !a.classicLook() {
		path = append(path, "links")
	}
	menu.Get().GoTo(append(path, inviteKey(id)))
}

// InviteCard carries only display data and the stable menu key.
type InviteCard struct {
	Key     string `json:"key"`
	Title   string `json:"title"`
	Status  string `json:"status"`
	Usage   string `json:"usage"`
	Expires int64  `json:"expires"`
	Active  bool   `json:"active"`
	Name    string `json:"name"`
	Copied  bool   `json:"copied"`
}

func InviteCards() []InviteCard {
	a, err := theMenu()
	if err != nil || a.noOneCalls() {
		return nil
	}
	st := a.Store()
	links := st.Invitations()
	names := st.InvitationNames()
	now := time.Now()
	cards := make([]InviteCard, 0, len(links))
	for _, in := range links {
		state := inviteState(in, now)
		card := InviteCard{Name: in.Name, Key: inviteKey(in.ID), Title: inviteTitle(in), Active: state == lang.InviteActive, Status: lang.T(state)}
		if in.Limit > 1 || in.Count > 0 {
			card.Usage = inviteUsage(in)
		}
		switch {
		case in.Limit == 1 && in.Count == 1 && state == lang.InviteUsedUp:
			card.Usage = ""
			if name := names[in.ID]; name != "" {
				card.Status = lang.T(lang.InviteJoined, name)
			} else {
				card.Status = inviteUsage(in)
			}
		case in.Limit == 1 && in.Count == 1 && names[in.ID] != "":
			card.Usage = lang.T(lang.InviteJoined, names[in.ID])
		case card.Active && !in.Expires.IsZero():
			card.Expires = in.Expires.Unix()
			card.Status = lang.T(lang.InviteUntil, inviteTime(in.Expires))
		case card.Active:
			card.Status = lang.T(lang.InviteForever)
		}
		cards = append(cards, card)
	}
	return cards
}

const (
	defaultInviteLifetime = 48 * time.Hour
	defaultInviteLimit    = 1
)

// ChangeInvitation operates on one row. The one-tap invitation is for one
// person. Existing custom links retain their original lifetime and limit.
func ChangeInvitation(key string, create bool) bool {
	a, err := theMenu()
	if err != nil {
		return false
	}
	if create {
		_, err = a.Store().CreateInvitation("", defaultInviteLimit, defaultInviteLifetime)
	} else {
		id, ok := strings.CutPrefix(key, "l:")
		if !ok || id == "" {
			return false
		}
		err = a.Store().DeleteInvitation(id)
	}
	if err == nil {
		menu.Refresh()
	}
	return err == nil
}

func InvitationQR(key string) string {
	a, err := theMenu()
	id, ok := strings.CutPrefix(key, "l:")
	if err != nil || !ok {
		return ""
	}
	if qr, ok := a.inviteQRItem(a.Store().InvitationSecret(id)); ok {
		return qr.Avatar.Tag
	}
	return ""
}

func inviteUsage(in contacts.InvitationInfo) string {
	if in.Limit > 0 {
		return lang.T(lang.InviteCountOf, in.Count, in.Limit)
	}
	if in.Count == 0 {
		return lang.T(lang.InviteEmpty)
	}
	return lang.T(lang.InviteCount, in.Count)
}
