package menus

import (
	"bytes"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/svanichkin/saycore/contacts"
)

// The invitation: the device's Braille address, the name a pattern a byte,
// the face hidden after a smiley; nothing escaped, the label not given away; the address part opens
// as a say: link to the device itself.
func TestInviteLink(t *testing.T) {
	for _, d := range []contacts.Device{
		{Label: "ноутбук", Host: "201:325b:31e1:3135:9918:303a:f9e5:ebb", Port: contacts.DefaultPort},
		{Label: "ноутбук", Host: "201:abcd::1", Port: 7778},
	} {
		l := InviteLink(" Сергей Ваничкин ", d, []byte{0, 15, 16, 255})
		page, frag, ok := strings.Cut(l, "#")
		if !ok || page != InvitePage {
			t.Fatalf("%q: not the page with a #", l)
		}
		if strings.ContainsAny(frag, "%+ ") || strings.Contains(l, "ноутбук") {
			t.Errorf("%q: escaped, or the label given away", frag)
		}
		frag, face, ok := strings.Cut(frag, "🙂")
		if !ok || face != "\uFE00\uFE0F\U000E0100\U000E01EF" {
			t.Fatalf("the face %+q", face)
		}
		addr := strings.TrimPrefix(d.BrailleLink(), "say://")
		name, ok := strings.CutPrefix(frag, addr)
		if !ok {
			t.Fatalf("%q: not the address first", frag)
		}
		got, err := contacts.ParseDevice("say://" + addr)
		if err != nil || got.Host != d.Host || got.Port != d.Port {
			t.Errorf("%q: %+v %v, want %s port %d", addr, got, err, d.Host, d.Port)
		}
		var b []byte
		for _, r := range name {
			if r < 0x2800 || r > 0x28ff {
				t.Fatalf("%q: not Braille", name)
			}
			b = append(b, byte(r-0x2800))
		}
		if !utf8.Valid(b) || string(b) != "Сергей Ваничкин" {
			t.Errorf("name %q", b)
		}
	}
	if InviteLink("x", contacts.Device{}, nil) != "" {
		t.Error("a link without an address")
	}
	d := contacts.Device{Host: "201::1", Port: contacts.DefaultPort}
	if l := InviteLink("", d, nil); l != InvitePage+"#"+strings.TrimPrefix(d.BrailleLink(), "say://") {
		t.Errorf("%q: more than the address", l)
	}
}

// The Call tab: Say's own look keeps the address to call in the first
// column, the history and «Пригласить друга» under it; a system look makes them a tab of
// parts. Either way the invitation opens «Поделиться адресом», its link
// shared.
func TestCallTab(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7000)
	if got := keysOf(a.Root()); !strings.Contains(got, "dial history invite") || strings.Contains(got, callTab) || strings.HasPrefix(got, "history") {
		t.Fatalf("no look (a terminal's): %s", got)
	}
	classic := true
	a.SetHooks(screenHooks{Look: func() (bool, bool) { return classic, true }})
	if got := keysOf(a.Root()); !strings.Contains(got, "dial history invite") {
		t.Fatalf("Say's own look: %s", got)
	}
	classic = false
	root := a.Root()
	if got := keysOf(root); strings.Contains(got, "dial") || strings.Contains(got, "history") || !strings.Contains(got, callTab) {
		t.Fatalf("a system look: %s", got)
	}
	if got := keysOf(a.callMenu()); !strings.HasPrefix(got, "dial history invite") {
		t.Fatalf("the Call tab's parts: %s", got)
	}
	share := a.inviteMenu()[0]
	if share.Link == nil || !strings.HasPrefix(share.Link(), InvitePage+"#") || share.Do == nil {
		t.Fatalf("«Поделиться адресом»: %+v", share)
	}
	if p := a.callPath("dial"); strings.Join(p, "/") != callTab+"/dial" {
		t.Fatalf("the field's path in a system look: %v", p)
	}
}

// The invitation names us as the settings show names: the nickname where it
// is chosen, the name where the card has none.
func TestInviteName(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	uid, err := a.Store().CreateMe("", func(p *contacts.Person) { p.Given, p.Middle, p.Family, p.Nick = "Ann", "Lee", "Bell", "annie" })
	if err != nil {
		t.Fatal(err)
	}
	for style, want := range map[string]string{contacts.ShowNick: "annie", contacts.ShowGivenFamily: "Ann Bell", contacts.ShowFamilyGiven: "Bell Ann", contacts.ShowShort: "A.L.Bell"} {
		a.Store().SetDisplay(style)
		if l := a.inviteLink(); !strings.HasSuffix(l, brailleText(want)) {
			t.Errorf("%q: not %q in %s", style, want, l)
		}
	}
	a.Store().SetDisplay(contacts.ShowNick)
	if _, err := a.Store().CreateMe(uid, func(p *contacts.Person) { p.Nick = "" }); err != nil {
		t.Fatal(err)
	}
	if l := a.inviteLink(); !strings.HasSuffix(l, brailleText("Ann Bell")) {
		t.Errorf("no nickname: %s", l)
	}
}

func TestInviteQR(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	uid, err := a.Store().CreateMe("", func(p *contacts.Person) {
		p.Given = "Сергей"
		p.Devices = []contacts.Device{{Host: "200::1", Port: 7778}}
	})
	if err != nil {
		t.Fatal(err)
	}
	a.Store().SetDisplay(contacts.ShowGivenFamily)
	a.inviteItem().Enter()
	items := a.inviteMenu()
	qr := inviteQR(t, items)
	if !qr.Picture || qr.Avatar == nil || qr.Avatar.UID != MenuQR || items[0].Key != "share" {
		t.Fatal("missing invitation or QR")
	}
	link := a.invitation(true)
	decoded, err := url.PathUnescape(link)
	if err != nil || decoded != items[0].Link() || len(link) != utf8.RuneCountInString(link) || PairingCode(link) {
		t.Fatalf("unexpected QR link %q", link)
	}
	tag := qr.Avatar.Tag
	if !bytes.Equal(a.qrPicture(tag), qrPNG(link)) || len(a.qrPicture(tag)) == 0 || a.qrPicture(qrTag(link)) != nil {
		t.Fatal("wrong QR image or mixed up with pairing")
	}
	if _, err := a.Store().CreateMe(uid, func(p *contacts.Person) { p.Given = strings.Repeat("Я", 200) }); err != nil {
		t.Fatal(err)
	}
	if a.qrPicture(tag) != nil || len(a.invitation(true)) > 205+len(url.PathEscape(contacts.PassText(a.Store().Invitation()))) || len(a.qrPicture(inviteQR(t, a.inviteMenu()).Avatar.Tag)) == 0 {
		t.Fatal("stale or oversized QR")
	}
}

func TestInviteShareDoesNotSwitchOnDisable(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "conf.json"), t.TempDir(), "200::1", 7777)
	a.inviteItem().Enter()
	id, err := a.Store().CreateInvitation("Masha", 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	items := a.inviteMenu()
	give := item(t, items, "share").Link
	tag := inviteQR(t, items).Avatar.Tag
	if link := give(); !strings.Contains(link, contacts.PassText(a.Store().InvitationSecret(id))) {
		t.Fatal("wrong link selected")
	}
	if err := a.Store().DisableInvitation(id); err != nil {
		t.Fatal(err)
	}
	if give() != "" || len(a.qrPicture(tag)) != 0 {
		t.Fatal("stale action shared a different link")
	}
	for _, it := range a.inviteMenu() {
		if it.Key == "share" || it.Key == "show-qr" || it.Key == "copy" {
			t.Fatal("silently selected an older link")
		}
	}
	if len(a.Store().Invitations()) != 2 {
		t.Fatal("unexpected replacement")
	}
}
