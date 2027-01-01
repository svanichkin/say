package menus

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/contacts"
)

func inviteQR(t *testing.T, col []menu.Item) menu.Item {
	t.Helper()
	return item(t, item(t, col, "show-qr").Open(), "qr")
}

// noItem fails if col has key.
func noItem(t *testing.T, col []menu.Item, key string) {
	t.Helper()
	for _, it := range col {
		if it.ID() == key {
			t.Fatalf("%q in %s", key, keysOf(col))
		}
	}
}

// The links made, the newest first: each its name or when it was made, how
// many it brought of how many.
func TestInviteLinksList(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	a.inviteItem().Enter()
	first := a.Store().Invitations()[0]
	id, err := a.Store().CreateInvitation("Masha", 5, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	main := a.inviteMenu()
	if got := keysOf(main); !strings.HasPrefix(got, "current share copy show-qr + links") || item(t, main, "current").Text != "Masha · "+lang.T(lang.InviteCountOf, 0, 5)+" · "+lang.T(lang.InviteUntil, inviteTime(a.Store().Invitations()[0].Expires)) {
		t.Fatalf("invitation actions: %s", got)
	}
	col := item(t, main, "links").Open()
	if got := keysOf(col); !strings.HasPrefix(got, inviteKey(id)+" "+inviteKey(first.ID)) {
		t.Fatalf("the list: %s", got)
	}
	if row := item(t, col, inviteKey(id)).Text; !strings.HasPrefix(row, "Masha · "+lang.T(lang.InviteCountOf, 0, 5)) {
		t.Fatalf("a named link: %q", row)
	}
	if row := item(t, col, inviteKey(first.ID)).Text; row != lang.T(lang.InviteCreated, inviteTime(first.Created))+" · "+lang.T(lang.InviteEmpty) {
		t.Fatalf("a link without a name: %q", row)
	}
	if plus := item(t, main, "+"); plus.Text != lang.T(lang.InviteNew) || plus.Bottom || plus.Open == nil {
		t.Fatalf("+: %+v", plus)
	}
	for range 3 { // drawn again: nothing made
		a.inviteMenu()
		a.inviteLinkMenu(id)
	}
	if n := len(a.Store().Invitations()); n != 2 {
		t.Fatalf("%d links after drawing", n)
	}
}

// + opens the form at no limits; a name, a term, a number of people chosen
// (one's own typed), «Создать» makes the link, the form at no limits again.
func TestInviteCreateForm(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	plus := item(t, a.inviteMenu(), "+")
	plus.Enter()
	form := plus.Open()
	noLimit := lang.T(lang.InviteNoLimit)
	if !strings.HasSuffix(item(t, form, "inv:term").Text, noLimit) || !strings.HasSuffix(item(t, form, "inv:people").Text, noLimit) {
		t.Fatalf("not at no limits: %s", keysOf(form))
	}
	if len(a.Store().Invitations()) != 0 {
		t.Fatal("a link made by opening the form")
	}
	item(t, form, "inv:name").Field.Set("  Party  ")
	item(t, item(t, form, "inv:term").Open(), "t:"+(24*time.Hour).String()).Do()
	people := item(t, plus.Open(), "inv:people")
	item(t, people.Open(), "n:5").Do()
	if !item(t, people.Open(), "n:5").Tick {
		t.Fatal("5 not ticked")
	}
	own := item(t, people.Open(), "n:own").Field
	for _, bad := range []string{"abc", "-1", "100001"} {
		own.Set(bad)
	}
	if !strings.HasSuffix(item(t, plus.Open(), "inv:people").Text, " 5") {
		t.Fatal("a wrong number taken")
	}
	own.Set("37")
	col := people.Open()
	if item(t, col, "n:own").Field.Value != "37" || item(t, col, "n:5").Tick {
		t.Fatal("one's own number not kept")
	}
	form = plus.Open()
	if !strings.HasSuffix(item(t, form, "inv:people").Text, " 37") || !strings.HasSuffix(item(t, form, "inv:term").Text, lang.T(lang.InviteDay)) {
		t.Fatalf("the form: %q %q", item(t, form, "inv:people").Text, item(t, form, "inv:term").Text)
	}
	item(t, form, "inv:create").Do()
	links := a.Store().Invitations()
	if len(links) != 1 {
		t.Fatalf("%d links made", len(links))
	}
	in := links[0]
	if in.Name != "Party" || in.Limit != 37 || !in.Active || in.Expires.Sub(in.Created) < 24*time.Hour-time.Minute || in.Expires.Sub(in.Created) > 24*time.Hour+time.Minute {
		t.Fatalf("made: %+v", in)
	}
	form = plus.Open()
	if item(t, form, "inv:name").Field.Value != "" || !strings.HasSuffix(item(t, form, "inv:people").Text, noLimit) || !strings.HasSuffix(item(t, form, "inv:term").Text, noLimit) {
		t.Fatal("the form not at no limits again")
	}
	item(t, form, "inv:create").Do() // as it is: no limits
	if in := a.Store().Invitations()[0]; in.Name != "" || in.Limit != 0 || !in.Expires.IsZero() || !in.Active {
		t.Fatalf("made by default: %+v", in)
	}
}

// A link's own column: sharing it and its QR (any active link's, not only
// the newest), what it is, its count and term; deactivated: no sharing, no
// QR, what it is now, no «Деактивировать».
func TestInviteLinkDetails(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	id, err := a.Store().CreateInvitation("Old", 3, 7*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Store().CreateInvitation("New", 0, 0); err != nil {
		t.Fatal(err)
	}
	col := a.inviteLinkMenu(id)
	pass := a.Store().InvitationSecret(id)
	if l := item(t, col, "share").Link(); !strings.Contains(l, contacts.PassText(pass)) {
		t.Fatalf("shared %q, not its pass", l)
	}
	tag := inviteQR(t, col).Avatar.Tag
	if qr := a.qrPicture(tag); len(qr) == 0 || !bytes.Equal(qr, qrPNG(a.passInvitation(true, pass))) {
		t.Fatal("no QR of an older active link")
	}
	if item(t, col, "state").Text != lang.T(lang.InviteActive) || item(t, col, "count").Text != lang.T(lang.InviteCountOf, 0, 3) {
		t.Fatalf("the lines: %s", keysOf(col))
	}
	in := a.Store().Invitations()[1]
	if item(t, col, "term").Text != lang.T(lang.InviteUntil, inviteTime(in.Expires)) {
		t.Fatalf("the term: %q", item(t, col, "term").Text)
	}
	dis := item(t, col, "disable")
	if !dis.Danger || dis.Confirm == "" {
		t.Fatalf("«Деактивировать» asks nothing again: %+v", dis)
	}
	dis.Do()
	col = a.inviteLinkMenu(id)
	noItem(t, col, "share")
	noItem(t, col, "show-qr")
	noItem(t, col, "copy")
	noItem(t, col, "disable")
	if item(t, col, "state").Text != lang.T(lang.InviteDisabled) || a.qrPicture(tag) != nil || a.Store().InvitationSecret(id) != nil {
		t.Fatal("a deactivated link still invites")
	}
	if row := item(t, a.inviteList(), inviteKey(id)).Text; !strings.HasSuffix(row, lang.T(lang.InviteDisabled)) {
		t.Fatalf("its row: %q", row)
	}
	if !strings.Contains(item(t, a.inviteMenu(), "share").Link(), contacts.PassText(a.Store().Invitation())) {
		t.Fatal("the newest active link not on top")
	}
}

// No one may call: the links made are listed and managed (deactivated),
// none shared, none made.
func TestInviteLinksNobody(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	id, err := a.Store().CreateInvitation("Masha", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	a.Store().SetPrivacy(contacts.PrivCalls, contacts.Rule{Mode: contacts.ModeNobody})
	col := a.inviteMenu()
	noItem(t, col, "share")
	noItem(t, col, "show-qr")
	noItem(t, col, "copy")
	noItem(t, col, "+")
	if row := item(t, item(t, col, "links").Open(), inviteKey(id)).Text; !strings.HasSuffix(row, lang.T(lang.InvitePaused)) {
		t.Fatalf("its row: %q", row)
	}
	det := a.inviteLinkMenu(id)
	noItem(t, det, "share")
	noItem(t, det, "show-qr")
	noItem(t, det, "copy")
	item(t, det, "disable").Do()
	if in := a.Store().Invitations()[0]; !in.Disabled {
		t.Fatalf("not deactivated: %+v", in)
	}
	a.createInvite(a.inviteDraft())
	if n := len(a.Store().Invitations()); n != 1 {
		t.Fatalf("%d links: made while no one may call", n)
	}
}

// What a link is: disabled before all, then expired, used up, active, or
// not active for no reason of its own.
func TestInviteState(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		in   contacts.InvitationInfo
		want lang.Key
	}{
		{contacts.InvitationInfo{Active: true}, lang.InviteActive},
		{contacts.InvitationInfo{Active: true, Limit: 3, Count: 2, Expires: now.Add(time.Hour)}, lang.InviteActive},
		{contacts.InvitationInfo{Disabled: true, Expires: now.Add(-time.Hour), Limit: 1, Count: 1}, lang.InviteDisabled},
		{contacts.InvitationInfo{Expires: now.Add(-time.Second), Limit: 1, Count: 1}, lang.InviteExpired},
		{contacts.InvitationInfo{Limit: 2, Count: 2}, lang.InviteUsedUp},
		{contacts.InvitationInfo{}, lang.InvitePaused},
	} {
		if got := inviteState(c.in, now); got != c.want {
			t.Errorf("%+v: %s, want %s", c.in, got, c.want)
		}
	}
}

type inviteNavigation struct {
	menu.Screen
	path []string
}

func (n *inviteNavigation) GoTo(path []string) { n.path = path }

func TestClassicInvitations(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	nav := &inviteNavigation{Screen: menu.Get()}
	defer menu.Add(nav)()
	root := item(t, a.Root(), "invite")
	if root.Enter != nil || keysOf(root.Open()) != "+ < x" || len(a.Store().Invitations()) != 0 {
		t.Fatal("opening the classic list created a link or extra rows")
	}
	add := item(t, root.Open(), "+")
	if add.Act != menu.ActAdd || add.Text != "" || !add.Bottom || add.Apart {
		t.Fatal("expected footer plus")
	}
	if keysOf(add.Open()) != "inv:term inv:people < x" || len(a.Store().Invitations()) != 0 {
		t.Fatal("preview changed the list")
	}
	add.Enter()
	created := a.Store().Invitations()
	if len(created) != 1 || created[0].Limit != 1 || created[0].Lifetime != 48*time.Hour || keysOf(root.Open()) != inviteKey(created[0].ID)+" + < x" {
		t.Fatal("missing new invitation in list")
	}
	form := add.Open()
	item(t, item(t, form, "inv:term").Open(), "t:1h0m0s").Do()
	item(t, item(t, form, "inv:people").Open(), "n:5").Do()
	if got := a.Store().Invitations(); len(got) != 1 || got[0].ID != created[0].ID || got[0].Limit != 5 || got[0].Lifetime != time.Hour {
		t.Fatal("options did not update the same link")
	}
	add.Leave()
	add.Leave()
	links := a.Store().Invitations()
	if len(links) != 1 || links[0].Limit != 5 || links[0].Lifetime != time.Hour || len(nav.path) != 0 {
		t.Fatalf("leave: %+v, path %v", links, nav.path)
	}
	id := links[0].ID
	other, err := a.Store().CreateInvitation("", 1, 48*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	list := root.Open()
	if keysOf(list) != inviteKey(other)+" "+inviteKey(id)+" + < x" {
		t.Fatal(keysOf(list))
	}
	row := item(t, list, inviteKey(other))
	if row.Direct || row.Apart || row.Text != lang.T(lang.InviteExpires, a.Store().Invitations()[0].Expires.Local().Format("02.01 15:04")) {
		t.Fatal(row.Text)
	}
	actions := row.Open()
	if keysOf(actions) != "share copy del < x" {
		t.Fatal(keysOf(actions))
	}
	for key, act := range map[string]string{"copy": menu.ActCopy, "del": menu.ActDelete} {
		it := item(t, actions, key)
		if it.Text != "" || !it.Bottom || it.Act != act || it.Do == nil || it.Icon != "" || it.Apart {
			t.Fatal(key)
		}
	}
	tag := item(t, actions, "copy").QRTag
	if tag != inviteQRPrefix+qrTag(a.passInvitation(true, a.Store().InvitationSecret(other))) {
		t.Fatal("wrong link")
	}
	del := item(t, actions, "del")
	if del.Confirm == "" || !del.Danger {
		t.Fatal("missing confirmation")
	}
	del.Do()
	if a.Store().InvitationSecret(other) != nil || a.qrPicture(tag) != nil || item(t, actions, "share").Link() != "" {
		t.Fatal("deleted invitation can still be shared")
	}
	if strings.Join(nav.path, "/") != "invite" || keysOf(root.Open()) != inviteKey(id)+" + < x" {
		t.Fatal(nav.path)
	}
	a.Store().SetPrivacy(contacts.PrivCalls, contacts.Rule{Mode: contacts.ModeNobody})
	noItem(t, root.Open(), "+")
	if got := keysOf(item(t, root.Open(), inviteKey(id)).Open()); got != "count del < x" {
		t.Fatal(got)
	}
	if err := a.Store().DisableInvitation(id); err != nil {
		t.Fatal(err)
	}
	if got := keysOf(item(t, root.Open(), inviteKey(id)).Open()); got != "count del < x" {
		t.Fatal(got)
	}
}

func TestEditInvitationCustomLimit(t *testing.T) {
	a := newHome(filepath.Join(t.TempDir(), "c.json"), t.TempDir(), "200::1", 7777)
	id, err := a.Store().CreateInvitation("Friends", 37, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	in := a.Store().Invitations()[0]
	in.Count = 2
	form := a.editInviteItem(in).Open()
	noItem(t, form, "inv:name")
	limits := item(t, form, "inv:people")
	kind, choices, more := inlineOf(limits)
	if kind != "choice" || len(more) != 0 || !item(t, choices, "n:37").Tick {
		t.Fatal("custom limit missing from picker")
	}
	for _, key := range []string{"n:1", "n:2", "n:own"} {
		noItem(t, choices, key)
	}
	item(t, choices, "n:0").Do()
	if got := a.Store().Invitations()[0]; got.ID != id || got.Limit != 0 || got.Name != "Friends" || !got.Expires.Equal(in.Expires) {
		t.Fatal("unexpected change to invitation")
	}
}
