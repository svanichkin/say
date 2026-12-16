package menus

import (
	"strings"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/contacts"
)

// InvitePage is the page an invitation opens (docs/invite in the repository,
// on GitHub Pages): who invites, a download of Say for the device it is
// opened on, a call to the one who invites.
const InvitePage = "https://svanichkin.github.io/say/invite/"

// InviteLink is the page with what it shows after the #, which no server
// sees, in Braille patterns: this device's address as its Braille link has
// it (say:// left out: the page opens say://<it>), then "-" and our name,
// a pattern a byte of its UTF-8 (none: no "-"). Nothing escaped: the link
// is given away as text, read as it is. "" without an address.
func InviteLink(name string, d contacts.Device) string {
	addr := strings.TrimPrefix(d.BrailleLink(), "say://")
	if addr == "" {
		return ""
	}
	link := InvitePage + "#" + addr
	if name = strings.TrimSpace(name); name != "" {
		link += "-" + brailleText(name)
	}
	return link
}

// brailleText is s a Braille pattern a byte (U+2800 + the byte).
func brailleText(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		b.WriteRune(rune(0x2800 + int(s[i])))
	}
	return b.String()
}

// inviteLink is the invitation from this device: our card's name, this
// device's address (its port as the card has it).
func (a *homeApp) inviteLink() string {
	sn := a.Store().Snapshot()
	if sn.Self == "" {
		return ""
	}
	d, name := contacts.Device{Host: sn.Self, Port: contacts.DefaultPort}, ""
	if sn.Me != nil {
		name = sn.Me.Name()
		for _, md := range sn.Me.Devices {
			if md.Host == sn.Self {
				d = md
			}
		}
	}
	return InviteLink(name, d)
}

// inviteItem, under the Call tab's field: «Пригласить друга», opening
// «Поделиться адресом».
func (a *homeApp) inviteItem() menu.Item {
	return menu.Item{Key: "invite", Text: lang.T(lang.HomeInvite), Open: a.inviteMenu}
}

// inviteMenu: «Поделиться адресом», the system's sharing giving the
// invitation away (a link, as text); a screen without it copies the link,
// its row as an address's with its copy button (Icon "copy").
func (a *homeApp) inviteMenu() []menu.Item {
	share := menu.Item{Key: "share", Text: lang.T(lang.HomeShareAddress), Icon: "copy", Flash: lang.T(lang.HomeCopied), Link: a.inviteLink}
	share.Do = func() {
		if l := a.inviteLink(); l != "" {
			menu.Copy(l)
		}
	}
	return []menu.Item{share, menu.BackItem(), menu.CloseItem()}
}
