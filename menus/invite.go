package menus

import (
	"strings"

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
	addr := strings.TrimPrefix(d.BrailleLink(), "say://")
	if addr == "" {
		return ""
	}
	link := InvitePage + "#" + addr + brailleText(strings.TrimSpace(name))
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

// inviteLink is the invitation from this device: our card's name as the
// settings show names (the nickname, where that is chosen), this device's
// address (its port as the card has it).
func (a *homeApp) inviteLink() string {
	sn := a.Store().Snapshot()
	if sn.Self == "" {
		return ""
	}
	d, name := contacts.Device{Host: sn.Self, Port: contacts.DefaultPort}, ""
	if sn.Me != nil {
		name = sn.Me.Display(sn.Display)
		for _, md := range sn.Me.Devices {
			if md.Host == sn.Self {
				d = md
			}
		}
	}
	return InviteLink(name, d, a.invFace.now(a.faceOf(sn.Me)))
}

// inviteItem, under the Call tab's field: «Пригласить друга», opening
// «Поделиться адресом».
func (a *homeApp) inviteItem() menu.Item {
	return menu.Item{Key: "invite", Text: lang.T(lang.HomeInvite), Open: a.inviteMenu}
}

// inviteMenu: «Поделиться адресом», the system's sharing giving the
// invitation away (a link, as text); a screen without it copies the link,
// its row as an address's with its copy button (Icon "copy"). Our face is
// made first, if it is not there yet (readyFace).
func (a *homeApp) inviteMenu() []menu.Item {
	share := menu.Item{Key: "share", Text: lang.T(lang.HomeShareAddress), Icon: "copy", Flash: lang.T(lang.HomeCopied), Link: a.inviteLink, Wait: a.readyFace, Busy: a.invFace.busy()}
	share.Do = func() {
		if l := a.inviteLink(); l != "" {
			menu.Copy(l)
		}
	}
	return []menu.Item{share, menu.BackItem(), menu.CloseItem()}
}
