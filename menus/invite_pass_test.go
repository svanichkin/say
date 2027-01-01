package menus

import (
	"bytes"
	"encoding/base64"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/svanichkin/saycore/contacts"
)

// The invitation's pass: the menu drawn, again and again, makes none; the
// person opening «Пригласить друга» (Enter) with no link at all makes one,
// and the link and its QR carry it; handed over, it stays the one shown.
func TestInvitePass(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	for range 3 {
		a.Root()
		a.inviteMenu()
	}
	if a.Store().Invitation() != nil || len(a.Store().Invitations()) != 0 || strings.Contains(a.inviteLink(), "~") {
		t.Fatal("a pass made by drawing the menu")
	}
	a.inviteItem().Enter()
	pass := a.Store().Invitation()
	if pass == nil || len(a.Store().Invitations()) != 1 {
		t.Fatal("no pass made on opening the invitation")
	}
	if in := a.Store().Invitations()[0]; in.Limit != 0 || !in.Expires.IsZero() || !in.Active {
		t.Fatalf("the first link is not without limits: %+v", in)
	}
	text := contacts.PassText(pass)
	link := a.inviteLink()
	if !strings.Contains(link, text) {
		t.Fatalf("%q: not the pass", link)
	}
	qr := a.invitation(true)
	if d, err := url.PathUnescape(qr); err != nil || d != link {
		t.Fatalf("the QR's link %q, not %q", qr, link)
	}
	if got := inviteQR(t, a.inviteMenu()); a.qrPicture(got.Avatar.Tag) == nil {
		t.Fatal("no QR of the pass")
	}
	a.inviteItem().Enter() // opened again: the same, none made
	if !bytes.Equal(a.Store().Invitation(), pass) || len(a.Store().Invitations()) != 1 {
		t.Fatal("another pass on opening it again")
	}
	for range 2 {
		shared := item(t, a.inviteMenu(), "share").Link()
		if shared != link {
			t.Fatalf("handed over %q, not the one shown %q", shared, link)
		}
		d, p, err := contacts.ParseInvite(shared)
		if err != nil || d.Host != "200::1" || !bytes.Equal(p, pass) {
			t.Fatalf("the link read: %+v %x %v", d, p, err)
		}
	}
	if a.inviteLink() != link || len(a.Store().Invitations()) != 1 {
		t.Fatalf("sharing made another: %q", a.inviteLink())
	}
}

// Whoever may call, a link handed over carries a pass: no address alone.
// Only our contacts may: no QR before a pass is made, handing it over makes
// one, and it stays. No one may: nothing made, nothing to share, no +.
func TestInvitePassPrivacy(t *testing.T) {
	for _, mode := range []string{contacts.ModeAll, contacts.ModeContacts} {
		a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
		a.Store().SetPrivacy(contacts.PrivCalls, contacts.Rule{Mode: mode})
		for _, it := range a.inviteMenu() {
			if it.Key == "show-qr" {
				t.Fatalf("%s: a QR without a pass", mode)
			}
		}
		l := item(t, a.inviteMenu(), "share").Link()
		if _, p, err := contacts.ParseInvite(l); err != nil || p == nil || !bytes.Equal(p, a.Store().Invitation()) || strings.Contains(l, "~") {
			t.Fatalf("%s: handed over without a pass: %q", mode, l)
		}
		inviteQR(t, a.inviteMenu())
		if again := item(t, a.inviteMenu(), "share").Link(); again != l || len(a.Store().Invitations()) != 1 {
			t.Fatalf("%s: another on sharing again: %q", mode, again)
		}
	}

	b := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	b.Store().SetPrivacy(contacts.PrivCalls, contacts.Rule{Mode: contacts.ModeNobody})
	b.inviteItem().Enter()
	if b.Store().Invitation() != nil || len(b.Store().Invitations()) != 0 {
		t.Fatal("a pass while no one may call")
	}
	for _, it := range b.inviteMenu() {
		if it.Key == "share" || it.Key == "show-qr" || it.Key == "copy" || it.Key == "+" {
			t.Fatalf("%q while no one may call", it.Key)
		}
	}
	item(t, b.inviteMenu(), "nobody")
}

// An invitation opened (its say: link, its page's, pasted): the address
// to call, its pass kept for the call; the pass not in the field.
func TestOpenInvite(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	pass := bytes.Repeat([]byte{9}, 16)
	them := contacts.Device{Host: "202::5", Port: 7777}
	addr := strings.TrimPrefix(them.BrailleLink(), "say://")
	for _, link := range []string{
		"say:" + addr + contacts.PassText(pass),
		passLink("Ann", them, pass, nil),
	} {
		a.Store().PassTaken("202::5")
		d, known, err := a.OpenLink(link)
		if err != nil || known || d.Host != "202::5" {
			t.Fatalf("%v %v %v", d, known, err)
		}
		if !bytes.Equal(a.Store().PassFor("202::5"), pass) || strings.Contains(a.dialedNow(), contacts.PassText(pass)) {
			t.Fatalf("the pass: %x, the field %q", a.Store().PassFor("202::5"), a.dialedNow())
		}
	}
	if WithoutPass("say:"+addr+contacts.PassText(pass)) != "say:"+addr+"~…" {
		t.Fatal("the pass in the log")
	}
}

func TestInvitationOnlyShowsPublicPhoto(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	s := a.Store()
	if _, err := s.CreateMe("", func(p *contacts.Person) { p.Given = "Alex"; p.SetPhoto([]byte{1, 2, 3}) }); err != nil {
		t.Fatal(err)
	}
	me := s.Snapshot().Me
	if a.faceOf(me).tag == "" {
		t.Fatal("no public photo")
	}
	for _, r := range []contacts.Rule{{Mode: contacts.ModeNobody}, {Mode: contacts.ModeContacts}, {Never: []string{contacts.Addressed("200::2")}}} {
		if err := s.SetPrivacy(contacts.PrivPhoto, r); err != nil {
			t.Fatal(err)
		}
		if a.faceOf(me).tag != "" {
			t.Fatal("non-public photo in an invitation")
		}
	}
}

// The link and its QR give the same addresses, each with its port, and the
// same one pass; a pass that cannot be written makes no open link.
func TestInviteTargets(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7005)
	a.inviteItem().Enter()
	check := func(want ...contacts.Device) {
		t.Helper()
		pass := a.Store().Invitation()
		for _, link := range []string{item(t, a.inviteMenu(), "share").Link(), a.invitation(true)} {
			ds, p, err := contacts.ParseInviteTargets(link)
			if err != nil || pass == nil || !bytes.Equal(p, pass) || !slices.Equal(ds, want) {
				t.Fatalf("%q: %+v %x %v, want %+v", link, ds, p, err, want)
			}
		}
		if len(a.Store().Invitations()) != 1 {
			t.Fatal("another invitation made")
		}
	}
	here := contacts.Device{Host: "200::1", Port: 7005}
	check(here) // the port it listens on
	uid := ""
	if me := a.Store().Snapshot().Me; me != nil {
		uid = me.UID
	}
	if _, err := a.Store().CreateMe(uid, func(p *contacts.Person) {
		p.Given = strings.Repeat("Я", 40) // left out of the QR, the addresses not
		p.Devices = []contacts.Device{{Host: "200::2", Port: contacts.DefaultPort}, here, {Host: "200::3", Port: 7060}}
	}); err != nil {
		t.Fatal(err)
	}
	check(here, contacts.Device{Host: "200::2", Port: contacts.DefaultPort}, contacts.Device{Host: "200::3", Port: 7060})
	if passLink("Ann", here, []byte{1, 2, 3}, nil) != "" || a.passInvitation(true, []byte{1, 2, 3}) != "" {
		t.Fatal("an open link in place of an invitation")
	}
}

func TestInviteAllDevices(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	here := contacts.Device{Host: "200::1", Port: 7001}
	phone := contacts.Device{Host: "200::2", Port: contacts.DefaultPort, Label: "private phone"}
	tablet := contacts.Device{Host: "200::3", Port: 7060}
	_, err := a.Store().CreateMe("", func(p *contacts.Person) {
		p.Given = "Ann"
		p.Devices = []contacts.Device{phone, here, tablet}
	})
	if err != nil {
		t.Fatal(err)
	}
	a.inviteItem().Enter()
	pass := a.Store().Invitation()
	shared := item(t, a.inviteMenu(), "share").Link()
	want := passLink("Ann", here, pass, nil, phone, tablet)
	if shared != want || strings.Contains(shared, phone.Label) || passLink("Ann", here, pass, nil, phone, here, tablet, phone) != want {
		t.Fatal("expected all addresses exactly once, issuer first and no labels")
	}
	b := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::4", 7777)
	addr := func(d contacts.Device) string { return strings.TrimPrefix(d.BrailleLink(), "say://") }
	deep := "say:" + addr(here) + "~" + base64.RawURLEncoding.EncodeToString(pass) + "," + addr(phone) + "," + addr(tablet)
	for _, link := range []string{shared, a.invitation(true), passLink("Ann", here, pass, []byte{1, 2}, phone, tablet), deep, "say:" + url.PathEscape(deep[4:])} {
		ds, err := b.takeInvite(link)
		if err != nil || len(ds) != 3 || ds[0].Shown() != here.Shown() || ds[1].Shown() != phone.Shown() || ds[2].Shown() != tablet.Shown() {
			t.Fatalf("addresses: %+v %v", ds, err)
		}
		if !bytes.Equal(b.Store().PassFor(here.Host), pass) || !bytes.Equal(b.Store().PassFor(phone.Host), pass) || !bytes.Equal(b.Store().PassFor(tablet.Host), pass) {
			t.Fatal("missing pass for an invitation target")
		}
	}
	if _, handled, err := b.OpenLink(shared); err != nil || !handled {
		t.Fatal(err)
	}
	rows := item(t, b.Root(), "typed").Open()
	if len(rows) != 5 || rows[1].Text != phone.Shown() || rows[2].Text != tablet.Shown() || rows[1].Open()[0].Key != "plain" {
		t.Fatal(keysOf(rows))
	}
	if len(qrPNG(a.invitation(true))) == 0 {
		t.Fatal("missing multi-device QR")
	}
}
