package menus

import (
	"bytes"
	"fmt"
	"net/url"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/skip2/go-qrcode"
	"github.com/svanichkin/saycore/contacts"
)

// Whatever the name and the secret hold (the link's own marks too), the link
// and its escaped form give the same addresses, ports, secret and name.
func TestInviteLinkRoundTrip(t *testing.T) {
	here := contacts.Device{Host: "201:325b:31e1:3135:9918:303a:f9e5:ebb", Port: 1}
	usual := contacts.Device{Host: "200::2", Port: contacts.DefaultPort}
	last := contacts.Device{Host: "200::3", Port: 65535}
	twice := contacts.Device{Host: "200::3", Port: 7060} // one host, another port
	mixed := []byte{0xFF, 0, '~', ',', '.', '%', '#', '/', 0xFF, 1, 2, 3, 4, 5, 6, 0xFF}
	for _, name := range []string{"", "Ann", "Сергей Ваничкин", "Bell, Ann", "🙂 ~ ⣿ #%2C/"} {
		for _, pass := range [][]byte{make([]byte, 16), bytes.Repeat([]byte{0xFF}, 16), mixed} {
			for _, first := range []contacts.Device{here, usual} {
				want := []contacts.Device{first}
				for _, d := range []contacts.Device{here, usual, last, twice} {
					if d != first {
						want = append(want, d)
					}
				}
				for _, face := range [][]byte{nil, {0, 44, 255}} {
					link := passLink(name, first, pass, face, here, usual, last, twice, last)
					frag := strings.TrimPrefix(link, InvitePage+"#")
					for _, l := range []string{link, InvitePage + "#" + url.PathEscape(frag), "say:" + frag} {
						ds, p, err := contacts.ParseInviteTargets(l)
						if err != nil || !bytes.Equal(p, pass) || !slices.Equal(ds, want) {
							t.Fatalf("%q %x: %+v %x %v, want %+v", name, pass, ds, p, err, want)
						}
					}
					text, ok := strings.CutPrefix(frag, strings.TrimPrefix(first.BrailleLink(), "say://")+contacts.PassText(pass))
					if text, _, _ = strings.Cut(text, ","); !ok || text != brailleText(name) {
						t.Fatalf("%q: the name %q", name, text)
					}
				}
			}
		}
	}
}

// However many devices: the QR names them all with their ports and the same
// secret, or there is none to show; never a blank one, never a part of them.
// The link has them all either way.
func TestInviteQRManyDevices(t *testing.T) {
	for _, c := range []struct {
		others int
		qr     bool
	}{{3, true}, {12, true}, {14, true}, {40, false}} {
		a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7005)
		want := []contacts.Device{{Host: "200::1", Port: 7005}}
		for i := range c.others {
			want = append(want, contacts.Device{Host: fmt.Sprintf("200::%x", i+2), Port: 7100 + i})
		}
		if _, err := a.Store().CreateMe("", func(p *contacts.Person) {
			p.Given, p.Devices = strings.Repeat("Я", 24), want // the longest name a QR has
		}); err != nil {
			t.Fatal(err)
		}
		a.inviteItem().Enter()
		in := a.Store().Invitations()[0]
		pass := a.Store().InvitationSecret(in.ID)
		check := func(link string) {
			t.Helper()
			ds, p, err := contacts.ParseInviteTargets(link)
			if err != nil || !bytes.Equal(p, pass) || !slices.Equal(ds, want) {
				t.Fatalf("%d others: %+v %x %v", c.others, ds, p, err)
			}
		}
		native, classic := a.inviteLinkMenu(in.ID), a.classicInviteActions(in)
		check(item(t, native, "share").Link())
		check(item(t, classic, "share").Link())
		tag := item(t, classic, "copy").QRTag
		if !c.qr {
			noItem(t, native, "show-qr")
			if tag != "" || a.passInvitation(true, pass) != "" {
				t.Fatalf("%d others: a QR that cannot be drawn", c.others)
			}
			continue
		}
		check(a.passInvitation(true, pass))
		if shown := inviteQR(t, native).Avatar.Tag; shown != tag || len(a.qrPicture(tag)) == 0 {
			t.Fatalf("%d others: a blank QR, or another in the classic look", c.others)
		}
	}
}

// A 50-row framed terminal leaves 36 rows above the invitation actions.
func TestTerminalQRDevices(t *testing.T) {
	pass := bytes.Repeat([]byte{0xff}, 16)
	var ds []contacts.Device
	for i := 1; i <= 4; i++ {
		ds = append(ds, contacts.Device{Host: fmt.Sprintf("200::%d", i), Port: 7000 + i})
		link := passLink(strings.Repeat("Я", 24), ds[0], pass, nil, ds[1:]...)
		escaped := InvitePage + "#" + url.PathEscape(strings.TrimPrefix(link, InvitePage+"#"))
		modules := terminalModules(escaped, 72)
		if len(modules) == 0 || len(modules) > 72 {
			t.Fatalf("%d devices: %d modules", i, len(modules))
		}
		found := false
		for _, raw := range []string{link, passLink("", ds[0], pass, nil, ds[1:]...)} {
			for _, level := range []qrcode.RecoveryLevel{qrcode.Medium, qrcode.Low} {
				code, err := qrcode.New(raw, level)
				if err == nil && reflect.DeepEqual(code.Bitmap(), modules) {
					found = true
				}
			}
		}
		if !found {
			t.Fatalf("%d devices: unexpected QR content", i)
		}
	}
}
