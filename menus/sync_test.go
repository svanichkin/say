package menus

import (
	"bytes"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/mine"
	"image/png"
	"runtime"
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
	img, err := png.Decode(bytes.NewReader(qrPNG(examplePair)))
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
	classic := a.syncMenu()
	checkSyncLabels(t, classic)
	if got := keysOf(classic); got != "self cards appearance voice + < x" || !item(t, classic, "cards").Apart {
		t.Fatalf("classic sync menu: %s", got)
	}
	if add := item(t, classic, "+"); !add.Bottom || add.Act != menu.ActAdd || add.Open == nil {
		t.Fatal("missing add-device action in the classic footer")
	}
	a.SetHooks(screenHooks{Look: func() (bool, bool) { return false, true }})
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
	phone := mine.Device{Host: "201::2", System: "iOS", Name: "phone", Alias: "Pocket", Key: "phone", JoinedAt: t0.UnixMilli()}
	c, err := mine.NewCircle(t.Context(), mine.NewKey(), t.TempDir()+"/devices", "test", nil, func() {})
	if err != nil {
		t.Fatal(err)
	}
	clip := new(pairClipboard)
	menu.SetClipboard(clip)
	defer menu.SetClipboard(nil)
	devices := []mine.Device{mac, phone}
	for _, self := range devices {
		rows := deviceRows(c, devices, self.Host, self.Name, false)
		if len(rows) != 2 || rows[0].Text != self.Name || rows[1].Open == nil {
			t.Fatal(rows)
		}
		peer := mac
		if self.Key == mac.Key {
			peer = phone
		}
		if rows[1].Text != peer.Name {
			t.Fatal("expected only name", rows[1].Text)
		}
		if it := itemOf(rows[1]); it.Icon != "" || it.Direct || !it.Opens || it.Does || rows[0].Open != nil || rows[0].Icon != "" {
			t.Fatal("only the linked device should have a disclosure button")
		}
		details := rows[1].Open()
		for _, row := range details {
			if row.State != "" || row.Key == "settings-title" || row.Key == "sync-title" {
				t.Fatalf("unexpected sync setting on device page: %s", row.Key)
			}
		}
		if remove := item(t, details, "remove"); remove.Do == nil || !remove.Danger || remove.Confirm == "" || remove.Bottom || remove.Text != lang.T(lang.HomeDelete) {
			t.Fatal("missing device removal with confirmation")
		}
		classic := deviceRows(c, devices, self.Host, self.Name, true)[1].Open()
		if got := keysOf(classic); got != "device-name system linked address remove < x" {
			t.Fatalf("classic device rows: %s", got)
		}
		for _, row := range classic[:4] {
			if row.Apart || row.Role == menu.RoleSection || row.Field != nil || row.Do == nil || row.Icon != "copy" || row.Text != item(t, details, row.Key).Text {
				t.Fatalf("expected one selectable value for %s", row.Key)
			}
			row.Do()
			if clip.link != row.Text {
				t.Fatalf("wrong value copied for %s", row.Key)
			}
		}
		remove := item(t, classic, "remove")
		if !remove.Bottom || remove.Text != "" || remove.Act != menu.ActDelete ||
			!remove.Danger || remove.Confirm != lang.T(lang.HomeDeleteForever) || remove.Do == nil {
			t.Fatal("expected the classic trash button before back and close")
		}
		label := item(t, details, "device-name")
		if label.Text != peer.Name || label.Field != nil || label.Do != nil || label.Open != nil {
			t.Fatal("linked device label must be read-only and supplied by the peer")
		}
		if item(t, details, "address").Text != peer.Host || item(t, details, "linked").Text != "31.12.2026 12:55" || item(t, details, "system").Text != strings.TrimSpace(peer.System+" "+peer.Version) {
			t.Fatal("wrong device information")
		}
	}
	phone.Name = ""
	if deviceTitle(phone) != "iPhone" {
		t.Fatal("legacy device fallback")
	}
}

type pairFeedback struct {
	menu.Screen
	key, message string
}

func (f *pairFeedback) Flash(key, text string) { f.key, f.message = key, text }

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
	noItem(t, a.pairingOptions(c, false), "scan")
	if got := keysOf(options()); got != "qr-title scan invite code-title enter-code copy-code < x" {
		t.Fatal("classic pairing order", got)
	}
	copyAction := item(t, options(), "copy-code")
	if !copyAction.Bottom || copyAction.Act != menu.ActCopy || copyAction.Text != "" || copyAction.Icon != "" || copyAction.Do == nil || copyAction.Link != nil {
		t.Fatal("expected a single footer copy sign")
	}
	clip := new(pairClipboard)
	menu.SetClipboard(clip)
	defer menu.SetClipboard(nil)
	copyAction.Do()
	if link := c.Status().Link; link == "" || mine.InvitationFromCode(clip.link) != link {
		t.Fatal("footer did not copy the pairing code")
	}
	c.CancelInvite()
	clip.link = ""
	if runtime.GOOS == "darwin" {
		scan := item(t, options(), "scan")
		if !scan.Camera || !scan.Whole || scan.Field != nil || scan.Open != nil || c.Status().Link != "" {
			t.Fatal("expected an inline classic scanner without starting an invitation")
		}
	}
	preview := item(t, options(), "invite")
	if preview.Hover == nil || preview.Unhover == nil || !preview.HoverQR || preview.Open != nil || preview.Enter != nil || preview.QRTag != "" {
		t.Fatal("expected idle classic preview without error")
	}
	preview.Hover()
	shown := c.Status().Link
	if shown == "" || item(t, options(), "invite").QRTag != qrTag(shown) {
		t.Fatal("missing inline QR")
	}
	preview.Hover()
	if c.Status().Link != shown {
		t.Fatal("repeated hover changed the code")
	}
	preview.Unhover()
	if c.Status().Link != "" {
		t.Fatal("unused preview left active")
	}
	c.Invite()
	copied := c.Status().Link
	preview.Hover()
	preview.Unhover()
	if c.Status().Link != copied {
		t.Fatal("preview invalidated existing code")
	}
	c.CancelInvite()
	a.SetHooks(screenHooks{Look: func() (bool, bool) { return false, true }})
	if got := keysOf(options()); got != "qr-title scan invite code-title copy-code enter-code < x" {
		t.Fatalf("native pairing: %s", got)
	}
	scan := item(t, options(), "scan")
	if scan.Direct || scan.Icon != "scan-qr" || scan.Open == nil || scan.Field != nil {
		t.Fatal("scanner should open a page")
	}
	camera := item(t, scan.Open(), "pair-camera")
	if camera.Field.Submit == nil || camera.Field.Choose != "" || c.Status().Link != "" {
		t.Fatal("preview started invitation")
	}
	open := func(key string) menu.Item {
		page := item(t, options(), key)
		if page.Direct || page.Icon != "" || page.Open == nil || page.Enter == nil || page.Leave == nil {
			t.Fatal("not a pairing page", key)
		}
		if back := item(t, page.Open(), "<"); !back.Back || back.Text != "" || c.Status().Link != "" {
			t.Fatal("preview created a code or unexpected back action", key)
		}
		page.Enter()
		if link := c.Status().Link; link == "" || item(t, options(), key).Open == nil {
			t.Fatal("lost pairing choices", key)
		}
		return page
	}
	if it := itemOf(item(t, options(), "invite")); it.Hovers || !it.Opens {
		t.Fatal("pairing QR should open only on explicit selection")
	}
	qrPage := open("invite")
	qr := c.Status().Link
	if item(t, qrPage.Open(), "qr").Avatar.Tag != qrTag(qr) {
		t.Fatal("wrong QR")
	}
	qrPage.Leave()
	if c.Status().Link != "" {
		t.Fatal("QR still active after Back")
	}
	code := item(t, options(), "copy-code")
	if code.Open != nil || code.Do == nil || code.Link == nil || code.Icon != "copy" || code.Flash != lang.T(lang.HomeCopied) || c.Status().Link != "" {
		t.Fatal("expected inline copy without creating an invitation on render")
	}
	clip.link = "untouched"
	shared := code.Link()
	if shared == "" || mine.InvitationFromCode(shared) != c.Status().Link || clip.link != "untouched" {
		t.Fatal("sharing should hand off only the code and leave the clipboard alone")
	}
	if item(t, options(), "copy-code").Link() != shared {
		t.Fatal("sharing again invalidated the code")
	}
	code.Do()
	if clip.link != shared {
		t.Fatal("clipboard fallback changed the shared code")
	}
	link := c.Status().Link
	if link == "" || qr == link || mine.InvitationFromCode(clip.link) != link {
		t.Fatal("invalid copied code")
	}
	clip.link = ""
	item(t, options(), "copy-code").Do()
	if c.Status().Link != link || mine.InvitationFromCode(clip.link) != link {
		t.Fatal("copying again invalidated the code")
	}
	c.CancelInvite()
	feedback := &pairFeedback{Screen: menu.Get()}
	remove := menu.Add(feedback)
	defer remove()
	menu.Use(feedback)
	entry := item(t, options(), "enter-code")
	if f := itemOf(entry).Field; entry.Name != "" || !f.Typed || !f.Preview || !f.Submit {
		t.Fatal("expected automatic code validation")
	}
	for i := range clip.link {
		entry.Field.Preview(clip.link[:i])
	}
	if feedback.key != "" || c.Status().Joining {
		t.Fatal("partial code triggered validation")
	}
	noItem(t, options(), "join")
	entry.Field.Preview(clip.link[:len(clip.link)-1] + "!")
	if feedback.key != "enter-code" || feedback.message != lang.T(lang.SyncInvalidCode) || c.Status().Joining {
		t.Fatal("invalid code did not explain how to correct it")
	}
	noItem(t, options(), "join")
	entry.Field.Preview(strings.ReplaceAll(clip.link, " ", "-"))
	if item(t, options(), "join").Do == nil || c.Status().Joining {
		t.Fatal("missing confirmation")
	}
	item(t, options(), "cancel").Do()
	item(t, options(), "enter-code").Field.Preview(strings.ReplaceAll(clip.link, " ", ""))
	if item(t, options(), "join").Do == nil || c.Status().Joining {
		t.Fatal("pasting a compact code should open confirmation")
	}
	item(t, options(), "cancel").Do()
	camera.Field.Submit(examplePair)
	if item(t, options(), "join").Do == nil || c.Status().Joining {
		t.Fatal("missing QR confirmation")
	}
}
