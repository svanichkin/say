package menus

import (
	"time"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/contacts"
)

// Opening the list or previewing a row never issues an invitation.
func (a *homeApp) classicInvites() []menu.Item {
	st := a.Store()
	names, now := st.InvitationNames(), time.Now()
	var rows []menu.Item
	for _, in := range a.displayedInvitations() {
		rows = append(rows, menu.Item{Key: inviteKey(in.ID), Text: classicInviteTitle(in, names[in.ID], now),
			Open: func() []menu.Item { return a.classicInviteActions(in) }})
	}
	if !a.noOneCalls() {
		rows = append(rows, menu.Item{Key: "+", Act: menu.ActAdd, Bottom: true, Open: a.classicInviteForm, Enter: a.startClassicInvite, Leave: a.endClassicInvite})
	} else if len(rows) == 0 {
		rows = append(rows, menu.Item{Key: "nobody", Text: lang.T(lang.InvitePaused)})
	}
	return append(rows, menu.BackItem(), menu.CloseItem())
}

// Open also builds hover previews. Only Enter issues a link.
func (a *homeApp) classicInviteForm() []menu.Item {
	a.mu.Lock()
	d := a.classicEdit
	a.mu.Unlock()
	if d == nil {
		d = &inviteDraft{classic: true, limit: defaultInviteLimit, lifetime: defaultInviteLifetime}
	}
	return a.inviteForm(d)
}

func (a *homeApp) startClassicInvite() {
	id, err := a.Store().CreateInvitation("", defaultInviteLimit, defaultInviteLifetime)
	if err != nil {
		menu.Get().GoTo(a.callPath("invite"))
		menu.Get().Flash("+", lang.T(lang.InviteFailed))
		return
	}
	a.mu.Lock()
	a.classicEdit = &inviteDraft{id: id, classic: true, limit: defaultInviteLimit, lifetime: defaultInviteLifetime}
	a.mu.Unlock()
	menu.Refresh()
}

func (a *homeApp) endClassicInvite() {
	a.mu.Lock()
	a.classicEdit = nil
	a.mu.Unlock()
}

func classicInviteTitle(in contacts.InvitationInfo, name string, now time.Time) string {
	state := inviteState(in, now)
	if in.Limit == 1 && in.Count == 1 && name != "" {
		joined := lang.T(lang.InviteJoined, name)
		if state != lang.InviteUsedUp {
			return joined + " · " + lang.T(state)
		}
		return joined
	}
	if state != lang.InviteActive {
		if in.Name != "" {
			return in.Name + " · " + lang.T(state)
		}
		return lang.T(state)
	}
	if in.Name != "" {
		return in.Name
	}
	if in.Expires.IsZero() {
		return lang.T(lang.InviteForever)
	}
	return lang.T(lang.InviteExpires, in.Expires.Local().Format("02.01 15:04"))
}

func (a *homeApp) classicInviteActions(in contacts.InvitationInfo) []menu.Item {
	var rows, footer []menu.Item
	actions, qr := a.inviteContent(in.ID)
	for _, it := range actions {
		switch it.Key {
		case "copy":
			it.Text, it.Icon, it.Act, it.Bottom = "", "", menu.ActCopy, true
			if qr.Avatar != nil {
				it.QRTag = qr.Avatar.Tag
			}
			footer = append(footer, it)
		default:
			// The model hides sharing on screens without a system share sheet.
			rows = append(rows, it)
		}
	}
	if in.Limit > 1 || in.Count > 0 {
		rows = append(rows, menu.Item{Key: "count", Text: inviteUsage(in)})
	}
	if in.Active && in.Name != "" && !in.Expires.IsZero() {
		rows = append(rows, menu.Item{Key: "term", Text: lang.T(lang.InviteExpires, in.Expires.Local().Format("02.01 15:04"))})
	}
	rows = append(rows, footer...)
	return append(rows, a.deleteInviteItem(in.ID), menu.BackItem(), menu.CloseItem())
}
