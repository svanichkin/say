package menus

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/svanichkin/saycore/contacts"
)

// The invitation: the device's Braille address, "-", the name a pattern a
// byte; nothing escaped, the label not given away; the address part opens
// as a say: link to the device itself.
func TestInviteLink(t *testing.T) {
	for _, d := range []contacts.Device{
		{Label: "ноутбук", Host: "201:325b:31e1:3135:9918:303a:f9e5:ebb", Port: contacts.DefaultPort},
		{Label: "ноутбук", Host: "201:abcd::1", Port: 7778},
	} {
		l := InviteLink(" Сергей Ваничкин ", d)
		page, frag, ok := strings.Cut(l, "#")
		if !ok || page != InvitePage {
			t.Fatalf("%q: not the page with a #", l)
		}
		if strings.ContainsAny(frag, "%+ ") || strings.Contains(l, "ноутбук") {
			t.Errorf("%q: escaped, or the label given away", frag)
		}
		addr, name, ok := strings.Cut(frag, "-")
		if !ok {
			t.Fatalf("%q: no name", frag)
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
	if InviteLink("x", contacts.Device{}) != "" {
		t.Error("a link without an address")
	}
	if l := InviteLink("", contacts.Device{Host: "201::1", Port: contacts.DefaultPort}); strings.Contains(l, "-") {
		t.Errorf("%q: a name without one", l)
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
