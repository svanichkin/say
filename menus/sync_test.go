package menus

import (
	"bytes"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/mine"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/skip2/go-qrcode"
)

const examplePair = "say://pair/201:abcd:1234:5678:abcd:abcd:abcd:1234#ABCDEFGHIJKLMNOPQRSTUVWXYZ"

func TestPairingScanFilter(t *testing.T) {
	if !PairingCode(examplePair) {
		t.Fatal("valid invitation ignored")
	}
	for _, s := range []string{"", "https://example.org", "say://[201::1]", "say://pair/201::1", examplePair + "?test", strings.Replace(examplePair, "201:", "fe80:", 1), strings.TrimSuffix(examplePair, "Z")} {
		if PairingCode(s) {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestPairingImage(t *testing.T) {
	code, err := qrcode.New(examplePair, qrcode.Medium)
	if err != nil {
		t.Fatal(err)
	}
	bits := code.Bitmap()
	img, err := png.Decode(bytes.NewReader(pairingPNG(examplePair)))
	if err != nil {
		t.Fatal(err)
	}
	n := len(bits) * 8
	if img.Bounds().Dx() != n || img.Bounds().Dy() != n {
		t.Fatalf("wrong dimensions %v", img.Bounds())
	}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			want := uint32(65535)
			if bits[y/8][x/8] {
				want = 0
			}
			if r != want || g != want || b != want || a != 65535 {
				t.Fatalf("unexpected pixel at %d,%d", x, y)
			}
		}
	}
}

func TestSyncMenuGroups(t *testing.T) {
	a := newHome(t.TempDir()+"/config.json", t.TempDir(), "200::1", 7777)
	items := a.syncMenu()
	checkSyncLabels(t, items)
	for i, key := range []string{"devices", "self", "+", "sync-title", "cards", "appearance", "voice", "<", "x"} {
		if items[i].Key != key {
			t.Fatal(i, items[i].Key)
		}
	}
	if strings.Contains(items[1].Text, "200::1") {
		t.Fatal("address on local device row")
	}
	plus := item(t, items, "+")
	if plus.Act != menu.ActAdd || plus.Open == nil || plus.Name == "" || plus.Open()[0].Key != "offline" {
		t.Fatal("missing add-device menu")
	}
	item(t, items, "voice").Do()
	next := a.syncMenu()
	if items[6].State == next[6].State || items[5].State != next[5].State || items[4].State != next[4].State {
		t.Fatal("switches not independent")
	}
}

func checkSyncLabels(t *testing.T, items []menu.Item) {
	t.Helper()
	var switches []string
	for _, it := range items {
		if strings.Contains(it.Text, "iCloud") || strings.Contains(it.Text, "YggSync") {
			t.Fatal(it.Text)
		}
		if it.State != "" {
			switches = append(switches, it.Key)
		}
	}
	if strings.Join(switches, ",") != "cards,appearance,voice" {
		t.Fatal(switches)
	}
}

func TestLinkedDeviceDetails(t *testing.T) {
	t0 := time.Date(2026, 12, 31, 12, 55, 0, 0, time.Local)
	mac := mine.Device{Host: "201::1", System: "macOS", Name: "Studio", Version: "15.5", Key: "mac", JoinedAt: t0.Add(-time.Hour).UnixMilli()}
	phone := mine.Device{Host: "201::2", System: "iOS", Alias: "Pocket", Key: "phone", JoinedAt: t0.UnixMilli()}
	c, err := mine.NewCircle(t.Context(), mine.NewKey(), t.TempDir()+"/devices", "test", nil, func() {})
	if err != nil {
		t.Fatal(err)
	}
	devices := []mine.Device{mac, phone}
	for _, self := range devices {
		rows := deviceRows(c, devices, self.Host, deviceTitle(self))
		if len(rows) != 3 || rows[1].Text != deviceTitle(self) || rows[2].Open == nil {
			t.Fatal(rows)
		}
		peer := mac
		if self.Key == mac.Key {
			peer = phone
		}
		if rows[2].Text != deviceTitle(peer) {
			t.Fatal("expected only name", rows[2].Text)
		}
		if it := itemOf(rows[2]); !it.Direct || !it.Opens || it.Does || rows[1].Open != nil {
			t.Fatal("only the linked device should open directly")
		}
		details := rows[2].Open()
		checkSyncLabels(t, details)
		if item(t, details, "address").Text != peer.Host || item(t, details, "linked").Text != "31.12.2026 12:55" || item(t, details, "system").Text != strings.TrimSpace(peer.System+" "+peer.Version) {
			t.Fatal("wrong device information")
		}
	}
	phone.Alias = ""
	if deviceTitle(phone) != "iPhone" {
		t.Fatal("legacy device fallback")
	}
}

type pairClipboard struct{ link string }

func (p *pairClipboard) Copy(s string)   { p.link = s }
func (p *pairClipboard) CopyFile(string) {}

func TestAddDeviceChoices(t *testing.T) {
	a := newHome(t.TempDir()+"/config.json", t.TempDir(), "200::1", 7777)
	c, err := mine.NewCircle(t.Context(), mine.NewKey(), t.TempDir()+"/devices", "test", nil, func() {})
	if err != nil {
		t.Fatal(err)
	}
	options := func() []menu.Item { return a.pairingOptions(c, true) }
	for _, it := range a.pairingOptions(c, false) {
		if it.Key == "scan" {
			t.Fatal("unexpected scanner")
		}
	}
	var keys []string
	for _, it := range options() {
		keys = append(keys, it.Key)
	}
	if strings.Join(keys, " ") != "qr-title scan invite code-title show-code enter-code < x" {
		t.Fatal(keys)
	}
	if item(t, options(), "scan").Field.Choose != "pairing" || c.Status().Link != "" {
		t.Fatal("preview started invitation")
	}
	clip := new(pairClipboard)
	menu.SetClipboard(clip)
	defer menu.SetClipboard(nil)
	item(t, options(), "invite").Do()
	qr := c.Status().Link
	if item(t, options(), "qr").Avatar.Tag != qrTag(qr) {
		t.Fatal("wrong QR")
	}
	item(t, options(), "cancel-invite").Do()
	item(t, options(), "show-code").Do()
	link := c.Status().Link
	code := item(t, options(), "pair-code")
	code.Do()
	if qr == link || code.Text != clip.link || mine.InvitationFromCode(clip.link) != link {
		t.Fatal("invalid code")
	}
	item(t, options(), "cancel-invite").Do()
	item(t, options(), "enter-code").Field.Submit(clip.link)
	if item(t, options(), "join").Do == nil || c.Status().Joining {
		t.Fatal("missing confirmation")
	}
	item(t, options(), "cancel").Do()
	item(t, options(), "scan").Field.Submit(examplePair)
	if item(t, options(), "join").Do == nil || c.Status().Joining {
		t.Fatal("missing QR confirmation")
	}
}
