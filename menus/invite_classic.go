package menus

import (
	"strings"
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
		rows = append(rows, menu.Item{Key: "+", Act: menu.ActAdd, Bottom: true, Open: a.classicInviteForm, Enter: a.newInviteDraft, Leave: a.saveClassicInvite})
	} else if len(rows) == 0 {
		rows = append(rows, menu.Item{Key: "nobody", Text: lang.T(lang.InvitePaused)})
	}
	return append(rows, menu.BackItem(), menu.CloseItem())
}

// The list owns the only +. Previewing the form
// never commits it. Only leaving the form itself consumes its draft.
func (a *homeApp) classicInviteForm() []menu.Item {
	return a.inviteForm(a.inviteDraft())
}

func (a *homeApp) saveClassicInvite() {
	d := a.inviteDraft()
	d.mu.Lock()
	name, limit, lifetime, configured := strings.TrimSpace(d.name), d.limit, d.lifetime, d.configured
	d.name, d.limit, d.lifetime, d.configured = "", 0, 0, false
	d.mu.Unlock()
	if name == "" && !configured {
		return
	}
	if _, err := a.Store().CreateInvitation(name, limit, lifetime); err != nil {
		menu.Get().Flash("+", lang.T(lang.InviteFailed))
	}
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
	return append(rows, deleteItem(func() {
		if err := a.Store().DeleteInvitation(in.ID); err != nil {
			menu.Get().Flash("del", lang.T(lang.InviteFailed))
			return
		}
		menu.Get().GoTo(a.callPath("invite"))
	}), menu.BackItem(), menu.CloseItem())
}
