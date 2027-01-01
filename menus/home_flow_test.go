package menus

import (
	"context"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/ghost"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/contacts"
	"golang.org/x/sys/unix"
)

func writeCard(t *testing.T, path, card string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(card), 0o644); err != nil {
		t.Fatal(err)
	}
}

// eventually waits for cond (the book read again aside).
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second) // the work for the relay takes seconds on a busy machine
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("never: %s", what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Our card is the card with this Say's address: made with + (names only;
// the address goes on it labelled with the device's kind), first in the
// contacts, its label chosen in the settings.
func TestMyCard(t *testing.T) {
	dir := t.TempDir()
	a := newHome(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7000)
	// An empty folder: our card made at start (the computer's name), no + for
	// another.
	if me := a.Store().Snapshot().Me; me == nil || me.Nick == "" {
		t.Fatalf("an empty folder: no card made: %+v", me)
	}
	if got := keysOf(a.pickMeMenu()); strings.Contains(got, "+") {
		t.Fatalf("an empty folder's cards: %s", got)
	}
	form := a.createMeMenu()
	if len(form) != 7 { // the picture, names and the nickname, then < and x
		t.Fatalf("the new card's form has %d lines", len(form))
	}
	form[1].Field.Set("Sergey")
	if got := keysOf(a.pickMeMenu()); !strings.Contains(got, "+") {
		t.Fatalf("the form open is gone from the cards: %s", got)
	}
	a.newDraft("me")() // left
	if got := keysOf(a.pickMeMenu()); strings.Contains(got, "+") {
		t.Fatalf("+ beside our card chosen: %s", got)
	}
	sn := a.Store().Snapshot()
	if sn.Me == nil || len(sn.Me.Devices) != 1 || sn.Me.Devices[0] != (contacts.Device{Label: sn.Kind, Host: "200::1", Port: 7000}) {
		t.Fatalf("our card: %+v", sn.Me)
	}
	if got := a.contactsMenu()[0].Text; got != "Sergey" {
		t.Fatalf("the contacts' first line is %q", got)
	}
	ticked := ""
	for _, c := range a.pickMeMenu() {
		if c.Tick {
			ticked = c.Text
		}
	}
	if ticked != "Sergey" {
		t.Fatalf("our card in the list: %q", ticked)
	}
	if got := keysOf(a.settingsMenu()); got != "profile contacts privacy device sync interface look voices diag < x" {
		t.Fatalf("the settings: %s", got)
	}
	cs := a.contactsSettingsMenu()
	if i := len(cs) - 5; cs[i].Text != tilde(dir) || cs[i+1].Key != "historydir" || cs[i+1].Field.Value != tilde(filepath.Join(dir, "history")) || cs[i+2].Key != "display" {
		t.Fatalf("the contacts' settings: %s", keysOf(cs))
	}

	// This device's label: one field, typed in; erased, the kind again.
	label := a.thisDeviceMenu()
	if label[0].Field == nil || label[0].Field.Value != sn.Kind || label[0].Field.Placeholder != sn.Kind {
		t.Fatalf("the label column: %+v", label[0])
	}
	label[0].Field.Set("ноутбук-2")
	if me := a.Store().Snapshot().Me; me.Devices[0].Label != "ноутбук-2" {
		t.Fatalf("after naming it: %+v", me.Devices)
	}
	a.thisDeviceMenu()[0].Field.Set("")
	if me := a.Store().Snapshot().Me; me.Devices[0].Label != sn.Kind {
		t.Fatalf("after erasing it: %+v", me.Devices)
	}
}

// Our card is the one whose file is marked "me", whatever its name (a
// rename keeps the mark); this Say's address is put on it; choosing
// another moves the mark and the address there.
func TestMeByMark(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("no extended attributes")
	}
	dir := t.TempDir()
	geek := filepath.Join(dir, "Я.vcf")
	writeCard(t, geek, "BEGIN:VCARD\nVERSION:3.0\nUID:ME-4\nFN:mr.Geek\nNICKNAME:mr.Geek\nEND:VCARD\n")
	writeCard(t, filepath.Join(dir, "other.vcf"), "BEGIN:VCARD\nVERSION:3.0\nUID:ME-5\nFN:Сергей\nEND:VCARD\n")
	name := "user.me" // on every system
	if err := unix.Setxattr(geek, name, []byte("ME-4"), 0); err != nil {
		t.Skip("the file system takes no attributes:", err)
	}
	os.Rename(geek, filepath.Join(dir, "mr.Geek.vcf")) // another program renames it
	a := newHome(filepath.Join(t.TempDir(), "c.json"), dir, "200::9", 7000)
	sn := a.Store().Snapshot()
	if sn.Me == nil || sn.Me.UID != "ME-4" || !sn.Me.Has("200::9") || sn.Me.Devices[0].Label != sn.Kind {
		t.Fatalf("our card: %+v", sn.Me)
	}
	if menu := a.contactsMenu(); menu[0].Text != "mr.Geek" || len(menu) != 3 { // me, <, x: not twice
		t.Fatalf("the contacts: %q and %d more", menu[0].Text, len(menu)-1)
	}
	if err := a.Store().TakeAsMe("ME-5"); err != nil {
		t.Fatal(err)
	}
	sn = a.Store().Snapshot()
	if sn.Me == nil || sn.Me.UID != "ME-5" || !sn.Me.Has("200::9") {
		t.Fatalf("our card after choosing: %+v", sn.Me)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "mr.Geek.vcf"))
	if strings.Contains(string(data), "200::9") {
		t.Fatalf("the address stayed on the old card:\n%s", data)
	}
	if _, err := unix.Getxattr(filepath.Join(dir, "mr.Geek.vcf"), name, make([]byte, 64)); err == nil {
		t.Fatal("the old card's file is still marked")
	}
}

// A card changed on disk by another program is read again: the system
// tells of it.
func TestFolderChangedOnDisk(t *testing.T) {
	dir := t.TempDir()
	a := newHome(filepath.Join(t.TempDir(), "c.json"), dir, "200::5", 7777)
	writeCard(t, filepath.Join(dir, "bob.vcf"), "BEGIN:VCARD\nVERSION:3.0\nFN:Bob\nitem1.URL:say:[201::1]\nEND:VCARD\n")
	eventually(t, "Bob read", func() bool { return len(a.Store().Snapshot().People) == 1 })
}

// The list names people as chosen: the choice ticked, each shown as our
// own name looks in it.
func TestDisplay(t *testing.T) {
	dir := t.TempDir()
	a := newHome(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7777)
	form := a.createMeMenu()
	form[1].Field.Set("Сергей")
	form[2].Field.Set("Ваничкин")
	form[3].Field.Set("Сергеевич")
	form[4].Field.Set("alien")
	show := a.displayMenu()
	got := []string{show[0].Text, show[1].Text, show[2].Text, show[3].Text}
	want := []string{"alien", "Сергей Ваничкин", "Ваничкин Сергей", "С.С.Ваничкин"}
	for i := range want {
		if got[i] != want[i] || show[i].Tick != (i == 1) {
			t.Fatalf("the choices %q (ticked: the second), want %q", got, want)
		}
	}
	show[3].Do()
	if a.contactsMenu()[0].Text != "С.С.Ваничкин" || a.Store().Snapshot().Display != contacts.ShowShort {
		t.Fatalf("after choosing: %q", a.contactsMenu()[0].Text)
	}
}

// A folder with no file marked "me" (another program rewrote ours): the one
// card with this Say's address is marked again, ours, not listed twice.
func TestMarkLostOneCardWithOurAddress(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("no extended attributes")
	}
	dir := t.TempDir()
	writeCard(t, filepath.Join(dir, "mr.Geek.vcf"), "BEGIN:VCARD\nVERSION:3.0\nUID:ME-6\nFN:mr.Geek\nitem1.URL:say:[200::6]:7000\nitem1.X-ABLabel:ноутбук\nEND:VCARD\n")
	a := newHome(filepath.Join(t.TempDir(), "c.json"), dir, "", 7000)
	a.SetSelf("200::6") // the node's address comes later
	sn := a.Store().Snapshot()
	if sn.Me == nil || sn.Me.UID != "ME-6" || len(sn.People) != 0 {
		t.Fatalf("our card %+v, people %d", sn.Me, len(sn.People))
	}
	name := "user.me" // on every system
	if _, err := unix.Getxattr(filepath.Join(dir, "mr.Geek.vcf"), name, make([]byte, 64)); err != nil {
		t.Fatal("not marked again:", err)
	}
}

func keysOf(items []menu.Item) string {
	var ks []string
	for _, it := range items {
		ks = append(ks, it.Key)
	}
	return strings.Join(ks, " ")
}

// A person's column: their names and nickname (fields), then, apart, a
// voice call and a video call (chosen first: none made yet) to all their
// devices at once and the switch of ghost mode (x: off), then, apart, their
// devices by label,
// then − (the person out of Say); a device's: its label and address
// (fields), then, apart, the ways to call it and the switch, then − (the device off
// the card). Our own card has its − too.
func TestPersonAndDeviceMenus(t *testing.T) {
	dir := t.TempDir()
	writeCard(t, filepath.Join(dir, "bob.vcf"), "BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\n"+
		"item1.URL:say:[201::1]\nitem1.X-ABLabel:home\nitem2.URL:say:[201::2]:7001\nitem2.X-ABLabel:phone\nEND:VCARD\n")
	a := newHome(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7777)
	m := a.personMenu("BOB")
	if got := keysOf(m); got != "photo given family middle nick about ghost dev:0 dev:1 plain video del < x" || m[6].State != menu.Off || m[7].Text != "home" || !m[7].Apart || m[8].Apart || !m[11].Danger {
		t.Fatalf("Bob's column: %s", got)
	}
	for key, icon := range map[string]string{"plain": "phone", "video": "video"} {
		it := item(t, m, key)
		if !it.Bottom || it.Text != "" || it.Icon != icon || it.Start != (key == "video") || it.Apart {
			t.Fatal(key)
		}
	}
	called := make(chan []contacts.Device, 1)
	a.SetDial(func(ctx context.Context, ds []contacts.Device) error { called <- ds; return nil })
	item(t, m, "plain").Do() // a call to all his devices
	select {
	case ds := <-called:
		if len(ds) != 2 || ds[0].Host != "201::1" || ds[1].Host != "201::2" {
			t.Fatalf("called %+v", ds)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("not called")
	}
	eventually(t, "the call over", func() bool { return !a.Calling() })
	m[1].Field.Set("Robert")
	phone := item(t, m, "dev:1").Open()
	if got := keysOf(phone); got != "label addr ghost copy plain video del < x" || phone[1].Field != nil || phone[1].Text != "[201::2]:7001" {
		t.Fatal(got)
	}
	var copied copier
	menu.SetClipboard(&copied)
	defer menu.SetClipboard(nil)
	for _, it := range phone[3:6] {
		if !it.Bottom || it.Text != "" || it.Apart || it.Do == nil {
			t.Fatal(it.Key)
		}
	}
	if phone[3].Do(); copied != "say://[201::2]:7001" || phone[3].Act != menu.ActCopy || phone[3].Flash == "" || phone[4].Icon != "phone" || phone[5].Icon != "video" {
		t.Fatal("classic device actions", copied)
	}
	// The system interface retains both labelled link rows.
	a.SetHooks(screenHooks{Look: func() (bool, bool) { return false, true }})
	m = a.personMenu("BOB")
	if got := keysOf(m); got != "photo given family middle nick about plain video ghost dev:0 dev:1 del < x" || m[6].Bottom || m[6].Text == "" {
		t.Fatal(got)
	}
	phone = item(t, m, "dev:1").Open()
	if got := keysOf(phone); got != "label link braille plain video ghost del < x" || !phone[3].Apart {
		t.Fatal(got)
	}
	for _, it := range phone[1:3] {
		if it.View != "read" || it.Field != nil || it.Icon != "copy" {
			t.Fatalf("read-only link: %+v", it)
		}
	}
	if phone[1].Do(); copied != "say://[201::2]:7001" || phone[1].Flash == "" || phone[1].Text != "[201::2]:7001" {
		t.Fatal(copied)
	}
	if phone[2].Do(); copied != copier(contacts.Device{Host: "201::2", Port: 7001}.BrailleLink()) {
		t.Fatal(copied)
	}
	phone[0].Field.Set("mobile")
	p := a.Store().Snapshot().ByUID("BOB")
	if p.Given != "Robert" || p.Devices[1].Label != "mobile" {
		t.Fatalf("after editing: %q %+v", p.Given, p.Devices)
	}
	item(t, a.deviceMenu("BOB", "dev:0"), "del").Do() // 🗑: the home off the card
	if p := a.Store().Snapshot().ByUID("BOB"); len(p.Devices) != 1 || p.Devices[0].Label != "mobile" {
		t.Fatalf("after erasing: %+v", p.Devices)
	}
	item(t, a.deviceMenu("BOB", "dev:1"), "del").Do() // −: the last device off the card
	if p := a.Store().Snapshot().ByUID("BOB"); len(p.Devices) != 0 {
		t.Fatalf("after −: %+v", p.Devices)
	}
	a.createMeMenu()[1].Field.Set("mr.Geek")
	if me := a.Store().Snapshot().Me; me != nil {
		if got := keysOf(a.personMenu(me.UID)); !strings.HasSuffix(got, "share < x") {
			t.Fatalf("our own card: %s (no 🗑)", got)
		}
	}
}

// Our card is first among the contacts, the people set apart under it;
// in it this device's address is copied by Enter, and Share gives the
// card away (on a screen without sharing: copies it).
func TestMyCardFirst(t *testing.T) {
	dir := t.TempDir()
	writeCard(t, filepath.Join(dir, "bob.vcf"), "BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nFN:Bob\nitem1.URL:say:[201::1]\nEND:VCARD\n")
	a := newHome(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7001)
	col := a.contactsMenu()
	if col[0].Key != "me" || col[0].Apart || !strings.HasPrefix(col[1].Key, "p:BOB") || !col[1].Apart {
		t.Fatalf("contacts: %s, apart %v %v", keysOf(col), col[0].Apart, col[1].Apart)
	}
	sn := a.Store().Snapshot()
	if sn.Me == nil {
		t.Skip("no extended attributes: no card of ours in a folder")
	}
	card := a.personMenu(sn.Me.UID)
	var share *menu.Item
	for i := range card {
		if card[i].Key == "share" {
			share = &card[i]
		}
	}
	if share == nil || share.Share == nil || share.Do == nil || !share.Bottom {
		t.Fatalf("no share on our card: %s", keysOf(card))
	}
	if name, data := share.Share(); !strings.HasSuffix(name, ".vcf") || !strings.Contains(string(data), "say://[200::1]:7001") {
		t.Fatalf("shared %q:\n%s", name, data)
	}
	for i, d := range sn.Me.Devices {
		if d.Host == sn.Self {
			rows := a.deviceMenu(sn.Me.UID, a.devices.keys(sn.Me)[i])
			if got := keysOf(rows); got != "label copy < x" {
				t.Fatal(got)
			}
			var copied copier
			menu.SetClipboard(&copied)
			defer menu.SetClipboard(nil)
			action := item(t, rows, "copy")
			if !action.Bottom || action.Act != menu.ActCopy || action.Flash != lang.T(lang.HomeCopied) || action.Do == nil {
				t.Fatal("missing copy action for this device")
			}
			action.Do()
			if copied != "say://[200::1]:7001" {
				t.Fatalf("copied %q", copied)
			}
		}
	}
}

// Nobody is told to be there or not: no dot on a person, our card or a
// device; all of a person's devices are called but this one, while we are
// on the network; off it the calls are Off.
func TestDevicesCalled(t *testing.T) {
	dir := t.TempDir()
	writeCard(t, filepath.Join(dir, "bob.vcf"), "BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\n"+
		"item1.URL:say:[201::1]\nitem1.X-ABLabel:home\nitem2.URL:say:[201::2]\nitem2.X-ABLabel:phone\n"+
		"item3.URL:say:[200::1]\nitem3.X-ABLabel:laptop\nEND:VCARD\n")
	writeCard(t, filepath.Join(dir, "ann.vcf"), "BEGIN:VCARD\nVERSION:3.0\nUID:ANN\nFN:Ann\nitem1.URL:say:[201::3]\nEND:VCARD\n")
	a := newHome(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7777)
	// Bob's card has this device: it is ours (a call to the others, Share).
	// Only the other devices offer calls.
	callOff := func(i int) bool {
		c := a.deviceMenu("BOB", a.devices.keys(a.Store().Snapshot().Me)[i])
		return item(t, c, "plain").Off || item(t, c, "video").Off
	}
	if m := a.personMenu("BOB"); len(m) != 15 || !strings.HasSuffix(keysOf(m), "share plain video < x") || keysOf(a.deviceMenu("BOB", "dev:2")) != "label copy < x" {
		t.Fatalf("the card: %s", keysOf(a.personMenu("BOB")))
	}
	for _, peers := range []int{1, 0, 2} {
		a.SetPeers(peers)
		off := peers == 0
		if callOff(0) != off || callOff(1) != off || item(t, a.personMenu("BOB"), "plain").Off != off || item(t, a.personMenu("ANN"), "video").Off != off {
			t.Fatalf("%d peers: the calls Off: %v %v", peers, callOff(0), callOff(1))
		}
		n := 2
		if off {
			n = 0
		}
		if ds := a.Callable("BOB"); len(ds) != n {
			t.Fatalf("%d peers: a call to all goes to %+v", peers, ds)
		}
		for _, items := range [][]menu.Item{a.contactsMenu(), a.personMenu("BOB"), a.personMenu("ANN")} {
			for _, it := range items {
				if it.Online || it.Offline || it.Asking {
					t.Fatalf("a dot on %q", it.Key)
				}
			}
		}
	}
}

// − in a card's form takes the person out: a card Say made is deleted, one
// made elsewhere keeps all but its Say addresses; our own card has none.
func TestRemovePerson(t *testing.T) {
	dir := t.TempDir()
	writeCard(t, filepath.Join(dir, "bob.vcf"), "BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\nTEL:+100\n"+
		"item1.URL:say:[201::1]\nitem1.X-ABLabel:home\nEND:VCARD\n")
	a := newHome(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7777)
	ann, err := a.Store().Update("", func(p *contacts.Person) { // made by Say
		p.Given, p.Devices = "Ann", []contacts.Device{{Host: "201::7", Port: 7777}}
	})
	if err != nil {
		t.Fatal(err)
	}
	del := func(uid string) {
		for _, it := range a.personMenu(uid) {
			if it.Key == "del" {
				it.Do()
				return
			}
		}
		t.Fatalf("no − for %s", uid)
	}
	del("BOB")
	del(ann)
	sn := a.Store().Snapshot()
	if bob := sn.ByUID("BOB"); bob == nil || len(bob.Devices) != 0 {
		t.Fatalf("Bob: %+v", bob)
	}
	if sn.ByUID(ann) != nil {
		t.Fatal("Ann's card kept")
	}
	data, _ := os.ReadFile(filepath.Join(dir, "bob.vcf"))
	if !strings.Contains(string(data), "TEL") || strings.Contains(string(data), "201::1") {
		t.Fatalf("Bob's file: %s", data)
	}
}

// The ways to call: a video call chosen first with none made yet; the
// switch of ghost mode turned on, a voice call in ghost mode while it is
// dialled (our HELLO says ghost=1 and video=0); the way kept for the address
// and chosen first next time, the switch as it was left; turned off, a
// video call not in ghost mode.
func TestCallInGhostMode(t *testing.T) {
	if err := ghost.Load(filepath.Join(t.TempDir(), "g.json")); err != nil {
		t.Fatal(err)
	}
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	type way struct{ ghost, voice bool }
	dialled := make(chan way, 1)
	a.SetDial(func(ctx context.Context, _ []contacts.Device) error {
		voice, ghost := api.CallVoice(), api.CallSwitchOn(api.CallGhost)
		dialled <- way{ghost, voice}
		return nil
	})
	d := contacts.Device{Host: "201::8", Port: 7777}
	items := a.callModeMenu(d)
	if keysOf(items) != "plain video ghost < x" || items[0].Start || !items[1].Start || items[2].Start || items[2].State != menu.Off {
		t.Fatalf("not «Video call» first with no choice made yet, ghost mode off: %s", keysOf(items))
	}
	for _, c := range []struct {
		i    int
		want way
	}{{0, way{ghost: true, voice: true}}, {1, way{}}} {
		if on := a.callModeMenu(d)[2].State == menu.On; on != c.want.ghost {
			a.callModeMenu(d)[2].Do() // the switch turned
		}
		if m := a.callModeMenu(d)[2].State; (m == menu.On) != c.want.ghost {
			t.Fatalf("the switch shows %q", m)
		}
		a.callModeMenu(d)[c.i].Do()
		select {
		case got := <-dialled:
			if got != c.want {
				t.Fatalf("%s dialled as %+v", items[c.i].Key, got)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("not called")
		}
		eventually(t, "the call over", func() bool { return !api.CallVoice() && !api.CallSwitchOn(api.CallGhost) })
		if items := a.callModeMenu(d); !items[c.i].Start {
			t.Fatalf("%s not chosen first the next time", items[c.i].Key)
		}
	}
}

// copier is a clipboard: the text copied last.
type copier string

func (c *copier) Copy(text string)     { *c = copier(text) }
func (c *copier) CopyFile(path string) {}

func TestSelectionAfterRefresh(t *testing.T) {
	dir := t.TempDir()
	writeCard(t, filepath.Join(dir, "bob.vcf"), "BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\nitem1.URL:say:[201::1]\nitem1.X-ABLabel:phone\nitem2.URL:say:[201::2]\nitem2.X-ABLabel:phone\nEND:VCARD\n")
	a := newHome(filepath.Join(t.TempDir(), "c.json"), dir, "200::1", 7777)
	person := a.contactsMenu()[1]
	card := person.Open()
	firstDevice := func(rows []menu.Item) string {
		for _, row := range rows {
			if strings.HasPrefix(row.Key, "dev:") {
				return row.Key
			}
		}
		t.Fatal("no devices")
		return ""
	}
	phone := item(t, card, "dev:1")
	if _, err := a.Store().Update("BOB", func(p *contacts.Person) {
		p.Given = "Robert"
		p.Devices[0], p.Devices[1] = p.Devices[1], p.Devices[0]
	}); err != nil {
		t.Fatal(err)
	}
	renamed := a.contactsMenu()[1]
	if renamed.Key != person.Key || renamed.Text == person.Text {
		t.Fatalf("rename: %q -> %q, key %q -> %q", person.Text, renamed.Text, person.Key, renamed.Key)
	}
	if got := firstDevice(renamed.Open()); got != phone.Key {
		t.Fatalf("reordered key %q, want %q", got, phone.Key)
	}
	if got := phone.Open()[1]; got.Field != nil || got.Text != "201::2" {
		t.Fatalf("reordered device: %+v", got)
	}
	for _, it := range phone.Open() {
		if it.Key == "del" {
			it.Do()
		}
	}
	if got := keysOf(phone.Open()); got != "< x" {
		t.Fatalf("removed device redirected: %s", got)
	}
	if got := firstDevice(renamed.Open()); got != firstDevice(card) {
		t.Fatalf("survivor changed key: %q", got)
	}
}
