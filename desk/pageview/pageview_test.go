package pageview

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/contacts"
	"github.com/svanichkin/saycore/core"
)

type events struct {
	changed, asked atomic.Int32
	shared         chan string
}
type clipboard chan string

func (c clipboard) Copy(text string) { c <- text }
func (c clipboard) CopyFile(string)  {}

func (e *events) Changed()          { e.changed.Add(1) }
func (e *events) Sound(string)      {}
func (e *events) Show(bool)         {}
func (e *events) Share(link string) { e.shared <- link }
func (e *events) ChooseFile(string) {}
func (e *events) Ask(string)        { e.asked.Add(1) }

// start makes the menu in a system look, the bridge over it.
func start(t *testing.T, calls ...contacts.Call) *events {
	t.Helper()
	core.LoadPrefs("", false, false)
	menus.SetLook(func() (bool, bool) { return false, true }, func(bool) {})
	t.Cleanup(func() { menus.SetLook(nil, nil); Stop() })
	dir := t.TempDir()
	for _, c := range calls {
		if _, err := contacts.WriteCall(filepath.Join(dir, "history"), c); err != nil {
			t.Fatal(err)
		}
	}
	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: welcomedConf(t), Contacts: dir, Port: 7777}); err != nil {
		t.Fatal(err)
	}
	if err := menus.StartMenu(); err != nil {
		t.Fatal(err)
	}
	e := &events{shared: make(chan string, 2)}
	Start(e)
	return e
}

func shown(t *testing.T, w int) screen {
	t.Helper()
	var s screen
	if err := json.Unmarshal([]byte(Screen(w)), &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func keysOf[T any](xs []T, key func(T) string) string {
	var out []string
	for _, x := range xs {
		out = append(out, key(x))
	}
	return strings.Join(out, " ")
}

// The tabs, each its sign by what it is; the Call tab's parts: the address
// to call (its page the call's, the field's words with it), the history
// and the invitation, with its link, QR and creation form.
func TestCallTab(t *testing.T) {
	e := start(t)
	s := shown(t, 800)
	if got := keysOf(s.Tabs, func(t tab) string { return t.Key + ":" + t.Icon }); got != "contacts:people call:phone settings:settings" {
		t.Fatalf("tabs %s", got)
	}
	Tab("call")
	s = shown(t, 800)
	if got := keysOf(s.Parts, func(p part) string { return p.Key + ":" + p.Icon }); got != "dial:phone history:clock invite:mail" {
		t.Fatalf("the Call tab's parts %s", got)
	}
	if len(s.Pages) != 1 || s.Pages[0].Kind != "dial" || s.Pages[0].Field == nil || s.Pages[0].Field.Placeholder == "" {
		t.Fatalf("the address's page %+v", s.Pages)
	}
	app, err := api.TheApp()
	if err != nil {
		t.Fatal(err)
	}
	app.Store().SetSelf("200::1")
	Part("invite")
	s = shown(t, 800)
	pg := s.Pages[len(s.Pages)-1]
	if pg.Invitation == nil {
		t.Fatal("expected invitation page")
	}
	if len(pg.Invitation.Links) != 0 && (runtime.GOOS == "darwin" || runtime.GOOS == "ios") {
		t.Fatal("automatic invitation")
	}
	if Invitation(pg.Place, "", "add") != "ok" {
		t.Fatal("plus failed")
	}
	s = shown(t, 800)
	pg = s.Pages[len(s.Pages)-1]
	first := pg.Invitation.Links[0].Key
	if len(s.Pages) != 1 || pg.Invitation.Links[0].Expires == 0 || app.Store().Invitations()[0].Limit != 1 {
		t.Fatal("expected one-time invitation in place")
	}
	if Invitation(pg.Place, "", "add") != "ok" {
		t.Fatal("second invitation")
	}
	s = shown(t, 800)
	cards := s.Pages[0].Invitation
	if cards == nil || len(cards.Links) < 2 || cards.Links[1].Key != first {
		t.Fatalf("invitation order: %+v", cards)
	}
	c := make(clipboard, 2)
	menus.SetClipboard(c)
	defer menus.SetClipboard(nil)
	pass := contacts.PassText(app.Store().InvitationSecret(strings.TrimPrefix(first, "l:")))
	for _, action := range []string{"share", "copy"} {
		Invitation(pg.Place, first, action)
		var got string
		select {
		case got = <-e.shared:
			if action != "share" {
				t.Fatal("copy opened sheet")
			}
		case got = <-c:
			if action != "copy" {
				t.Fatal("share copied")
			}
		case <-time.After(2 * time.Second):
			t.Fatal(action)
		}
		if pass == "" || !strings.Contains(got, pass) {
			t.Fatal("wrong invitation", action)
		}
	}
	tag := menus.InvitationQR(first)
	if Invitation(pg.Place, first, "show-qr") != "ok" {
		t.Fatal("open QR")
	}
	s = shown(t, 800)
	if len(s.Pages) != 2 || s.Pages[0].Place != pg.Place || s.Pages[0].Invitation == nil || s.Pages[1].Title != lang.T(lang.SyncShowQR) || len(s.Pages[1].Lines) == 0 {
		t.Fatalf("expected QR directly over invitations: %+v", s.Pages)
	}
	qr := s.Pages[1].Lines[0]
	if qr.Kind != "picture" || qr.Item.Avatar == nil || qr.Item.Avatar.Tag != tag || len(menus.Photo(menus.MenuQR, tag)) == 0 {
		t.Fatalf("wrong QR: %+v", qr)
	}
	Back()
	s = shown(t, 800)
	if len(s.Pages) != 1 || s.Pages[0].Place != pg.Place || s.Pages[0].Invitation == nil {
		t.Fatal("back did not return to invitations")
	}
	Part("dial")
	s = shown(t, 800)
	if s.Part != "dial" || Invitation(pg.Place, first, "delete") != "" {
		t.Fatal("stale action after navigation")
	}
	Part("invite")
	s = shown(t, 800)
	if Invitation(s.Pages[0].Place, first, "delete") != "ok" {
		t.Fatal("delete failed")
	}
	links := app.Store().Invitations()
	if !links[0].Active || app.Store().InvitationSecret(strings.TrimPrefix(first, "l:")) != nil {
		t.Fatal("wrong invitation deleted")
	}
	if e.changed.Load() == 0 {
		t.Fatal("never told to draw again")
	}
}

func contactFromHistory(t *testing.T) (*events, screen) {
	t.Helper()
	e := start(t, contacts.Call{Peer: "201::5", Answered: true, At: time.Now()})
	s := shown(t, 800)
	if s.Tab != "contacts" || s.Part != "me" || s.Plus {
		t.Fatalf("contacts: tab %q part %q plus %v", s.Tab, s.Part, s.Plus)
	}
	Tab("call")
	shown(t, 800)
	Part("history")
	pg := shown(t, 800).Pages[0]
	for i, l := range pg.Lines {
		if l.Item.About {
			Further(pg.Place, i)
			return e, shown(t, 800)
		}
	}
	t.Fatal("missing answered call")
	return nil, screen{}
}

// The contact form opens over the history. Back returns to the calls.
func TestStack(t *testing.T) {
	_, s := contactFromHistory(t)
	if len(s.Pages) != 2 || s.Pages[0].Place == s.Pages[1].Place {
		t.Fatalf("the form over the part: %d pages", len(s.Pages))
	}
	if got := keysOf(s.Pages[1].Lines, func(l line) string { return l.Kind }); !strings.Contains(got, "field") {
		t.Fatalf("the form's lines %s", got)
	}
	Back()
	if s = shown(t, 800); len(s.Pages) != 1 {
		t.Fatalf("back: %d pages", len(s.Pages))
	}
}

// A form with something typed in it, not given yet (Typing): back asks
// first and stays; yes leaves it. Typed in no more (SetField), back asks
// nothing.
func TestTypingAsks(t *testing.T) {
	e, s := contactFromHistory(t)
	var path string
	for _, l := range s.Pages[1].Lines {
		if l.Kind == "field" && l.Item.Field != nil && l.Item.Key == "label" {
			b, _ := json.Marshal(append(append([]string{}, l.Keys...), l.Item.Key))
			path = string(b)
			break
		}
	}
	if path == "" {
		t.Fatal("the form has no field to fill")
	}
	Typing(path, "phone")
	Back()
	if e.asked.Load() != 1 || len(shown(t, 800).Pages) != 2 {
		t.Fatalf("back with a label typed: asked %d", e.asked.Load())
	}
	Answer(true)
	if s = shown(t, 800); len(s.Pages) != 1 {
		t.Fatalf("given up: %d pages", len(s.Pages))
	}
}

// One column: a tab's parts shown first, a part chosen over them, back to
// them.
func TestAlone(t *testing.T) {
	start(t)
	shown(t, 800)
	Tab("settings")
	s := shown(t, 400)
	if !s.Alone {
		t.Fatal("400 points wide: not one column")
	}
	Tab("call")
	if s = shown(t, 400); !s.List {
		t.Fatal("another tab in one column: its page, not its parts")
	}
	Part("invite")
	if s = shown(t, 400); s.List || s.Part != "invite" {
		t.Fatalf("a part chosen: list %v, part %q", s.List, s.Part)
	}
	Back()
	if s = shown(t, 400); !s.List {
		t.Fatal("back: not the parts")
	}
}

// A line told by a place no longer shown does nothing.
func TestStale(t *testing.T) {
	start(t)
	shown(t, 800)
	Press("nowhere", 0)
	Set("nowhere", 3, "x", true)
	Choose("nowhere", 0, 1)
}

// The other look's place: the page shown, and shown again from it.
func TestAtGoTo(t *testing.T) {
	start(t)
	shown(t, 800)
	Tab("call")
	shown(t, 800) // the look draws between what is done (the way knows its tab by it)
	Part("invite")
	shown(t, 800)
	at := At()
	if at != `["call","invite"]` {
		t.Fatalf("at %s", at)
	}
	Tab("settings")
	shown(t, 800)
	GoTo(at)
	if s := shown(t, 800); s.Tab != "call" || s.Part != "invite" {
		t.Fatalf("back at %s: tab %q part %q", at, s.Tab, s.Part)
	}
}

// welcomedConf is a configuration's path whose contacts' settings have the
// first start's steps done.
func welcomedConf(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "c-contacts.json"), []byte(`{"welcomed":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(d, "c.json")
}

// The first start's steps: pages of their own in place of the tabs; a
// line pressed goes on to the next step; done, the tabs.
func TestWall(t *testing.T) {
	core.LoadPrefs("", false, false)
	menus.SetLook(func() (bool, bool) { return false, true }, func(bool) {})
	t.Cleanup(func() { menus.SetLook(nil, nil); Stop() })
	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: filepath.Join(t.TempDir(), "c.json"), Contacts: t.TempDir(), Port: 7777}); err != nil {
		t.Fatal(err)
	}
	if err := menus.StartMenu(); err != nil {
		t.Fatal(err)
	}
	Start(&events{})
	s := shown(t, 800)
	if len(s.Wall) != 1 || len(s.Tabs) != 0 {
		t.Fatalf("the steps: %d pages, tabs %v", len(s.Wall), s.Tabs)
	}
	at := -1
	for i, l := range s.Wall[0].Lines {
		if l.Item.Key == "w:start" {
			at = i
		}
	}
	if at < 0 || s.Wall[0].Kind != "hello" || s.Wall[0].Lines[0].Text != "Say: Private Video Call & Chat" {
		t.Fatalf("hello: %+v", s.Wall[0].Lines)
	}
	Press(s.Wall[0].Place, at)
	if next := shown(t, 800); len(next.Wall) != 1 || next.Wall[0].Kind != "lines" || next.Wall[0].Lines[0].Kind != "title" {
		t.Fatalf("not gone on: %+v", next.Wall)
	}
	// One page: the form, the contacts' storage (where there is a book: off,
	// the folder) and the privacy's four modes under their names, each
	// section's note under it; Done.
	var keys []string
	heads, feet := 0, 0
	for _, l := range shown(t, 800).Wall[0].Lines {
		keys = append(keys, l.Item.Key)
		if l.Head != "" {
			heads++
		}
		if l.Foot != "" {
			feet++
		}
		if l.Item.Key == "w:storage" && (l.Kind != "choice" || len(l.Choices) != 3 || l.Ticked != 0) {
			t.Fatalf("the contacts' storage: %+v", l)
		}
		if strings.HasPrefix(l.Item.Key, "priv:") && len(l.Choices) != 3 {
			t.Fatalf("a privacy's mode: %+v", l)
		}
	}
	book := 0
	if contacts.OSBookAvailable() {
		book = 1
	}
	if got := strings.Join(keys, " "); !strings.HasSuffix(got, "priv:photo priv:about priv:birthday priv:calls w:done") || heads != 1+book || feet != 1+book || book == 1 && !strings.Contains(got, "w:storage priv:") {
		t.Fatalf("the page: %s (heads %d, notes %d)", got, heads, feet)
	}
	Back() // nothing to go back to: the step stays
	if len(shown(t, 800).Wall) != 1 {
		t.Fatal("the steps left")
	}
}

func TestSyncPlus(t *testing.T) {
	start(t)
	shown(t, 800)
	Tab("settings")
	shown(t, 800)
	Part("sync")
	s := shown(t, 800)
	pg := s.Pages[len(s.Pages)-1]
	for i, l := range pg.Lines {
		if l.Item.Act != menus.ActAdd {
			continue
		}
		if l.Kind != "bar" || l.Item.Text != "" {
			t.Fatal("not a toolbar plus")
		}
		Press(pg.Place, i)
		s = shown(t, 800)
		if len(s.Pages) != 2 || s.Pages[1].Title == "" || At() != `["settings","sync","+"]` {
			t.Fatalf("plus opened %s: %+v", At(), s.Pages)
		}
		Back()
		shown(t, 800)
		if At() != `["settings","sync"]` {
			t.Fatal("back", At())
		}
		return
	}
	t.Fatal("missing +")
}

// A remote edit updates the stored card directly, without previewing or
// changing the local default. A phone can stay on the list throughout.
func TestContactListSyncedStyle(t *testing.T) {
	e := start(t)
	app, err := api.TheApp()
	if err != nil {
		t.Fatal(err)
	}
	store := app.Store()
	add := func(name, host string) string {
		uid, err := store.Update("", func(p *contacts.Person) {
			p.Given = name
			p.Devices = []contacts.Device{{Host: host, Port: 7777}}
		})
		if err != nil {
			t.Fatal(err)
		}
		return uid
	}
	bob := add("Bob", "201::2")
	ann := add("Ann", "201::3")
	row := func(uid string) part {
		t.Helper()
		for _, p := range shown(t, 390).Parts {
			if p.Key == "p:"+uid {
				return p
			}
		}
		t.Fatal("missing contact", uid)
		return part{}
	}
	edit := func(style string) {
		t.Helper()
		n := e.changed.Load()
		if _, err := store.Update(bob, func(p *contacts.Person) { p.SetLook([]byte(style)) }); err != nil {
			t.Fatal(err)
		}
		for deadline := time.Now().Add(3 * time.Second); e.changed.Load() == n; time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("no refresh after style edit")
			}
		}
	}
	before := row(bob)
	other := row(ann)
	edit(`{"form":"star"}`)
	star := row(bob)
	if star.Style == "" || star.Style == before.Style || star.Key != before.Key || *star.Item.Avatar != *before.Item.Avatar {
		t.Fatal("style-only update did not reach list independently of photo")
	}
	edit(`{"form":"heart"}`)
	if heart := row(bob); heart.Style == star.Style || heart.Style == "" {
		t.Fatal("second style unchanged")
	}
	if row(ann).Style != other.Style {
		t.Fatal("unrelated row changed")
	}
	edit("")
	if row(bob).Style != before.Style {
		t.Fatal("reset did not restore inherited style")
	}
}

func TestDisabledInvitationCard(t *testing.T) {
	start(t)
	app, err := api.TheApp()
	if err != nil {
		t.Fatal(err)
	}
	st := app.Store()
	st.SetSelf("200::1")
	id, err := st.CreateInvitation("", 1, time.Hour)
	if err != nil || st.DisableInvitation(id) != nil {
		t.Fatal("disable")
	}
	shown(t, 800)
	Tab("call")
	shown(t, 800)
	Part("invite")
	s := shown(t, 800)
	pg := s.Pages[len(s.Pages)-1]
	card := pg.Invitation
	if card == nil || len(card.Links) != 1 || card.Links[0].Active || card.Links[0].Status != lang.T(lang.InviteDisabled) {
		t.Fatalf("disabled: %+v", card)
	}
	key := card.Links[0].Key
	for _, a := range []string{"copy", "share", "show-qr"} {
		if Invitation(pg.Place, key, a) != "" {
			t.Fatal(a)
		}
	}
	if Invitation(pg.Place, key, "delete") != "ok" {
		t.Fatal("remove disabled")
	}
	s = shown(t, 800)
	if s.Pages[0].Invitation == nil || len(s.Pages[0].Invitation.Links) != 0 || len(st.Invitations()) != 0 {
		t.Fatal("expected empty list")
	}
	if Invitation(s.Pages[0].Place, "", "add") != "ok" {
		t.Fatal("plus after removal")
	}
	s = shown(t, 800)
	in := st.Invitations()[0]
	if in.Limit != 1 || in.Expires.Sub(in.Created) != 48*time.Hour {
		t.Fatal("wrong invitation defaults")
	}
	issued := st.InvitationSecret(in.ID)
	_, accept := st.AdmitCall("201::1", func(secret []byte) bool { return bytes.Equal(secret, issued) })
	if accept == nil || !accept() {
		t.Fatal("not accepted")
	}
	st.ReceivedInvited("201::1", []byte("BEGIN:VCARD\nVERSION:3.0\nFN:Bob Smith\nN:Smith;Bob;;;\nURL:say:[201::1]\nEND:VCARD\n"))
	s = shown(t, 800)
	used := s.Pages[0].Invitation.Links[0]
	if used.Active || used.Expires != 0 || !strings.Contains(used.Status, "Bob") {
		t.Fatalf("used: %+v", used)
	}
	if Invitation(pg.Place, used.Key, "delete") != "ok" || len(st.Invitations()) != 0 {
		t.Fatal("delete used")
	}

	// Multi-use links keep their actions while they have capacity.
	legacy, err := st.CreateInvitation("", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	secret := st.InvitationSecret(legacy)
	_, accept = st.AdmitCall("201::2", func(p []byte) bool { return bytes.Equal(p, secret) })
	if accept == nil || !accept() {
		t.Fatal("legacy pass")
	}
	s = shown(t, 800)
	if !s.Pages[0].Invitation.Links[0].Active || st.InvitationSecret(legacy) == nil {
		t.Fatal("legacy invitation state")
	}
}

func TestEditInvitation(t *testing.T) {
	e := start(t)
	shown(t, 800)
	Tab("call")
	shown(t, 800)
	Part("invite")
	app, _ := api.TheApp()
	app.Store().SetSelf("200::1")
	place := shown(t, 800).Pages[0].Place
	if Invitation(place, "", "add") != "ok" {
		t.Fatal("add")
	}
	key := shown(t, 800).Pages[0].Invitation.Links[0].Key
	open := func() page {
		if Invitation(place, key, "edit") != "ok" {
			t.Fatal("edit")
		}
		s := shown(t, 800)
		if len(s.Pages) != 2 || s.Pages[1].Title != lang.T(lang.InviteEdit) {
			t.Fatalf("pages %d title %s", len(s.Pages), s.Pages[len(s.Pages)-1].Title)
		}
		return s.Pages[1]
	}
	p := open()
	if got := keysOf(p.Lines, func(l line) string { return l.Item.Key }); got != "inv:term inv:people share copy show-qr del" {
		t.Fatal(got)
	}
	if p.Lines[0].Kind != "choice" || p.Lines[1].Kind != "choice" || p.Lines[1].Further != p.Lines[0].Further {
		t.Fatalf("editor rows: %s", keysOf(p.Lines, func(l line) string { return l.Kind }))
	}
	if len(p.Lines[0].Choices) < 4 || p.Lines[0].Choices[p.Lines[0].Ticked].Text != lang.T(lang.InviteTwoDays) || p.Lines[1].Choices[p.Lines[1].Ticked].Key != "n:1" {
		t.Fatal("wrong defaults")
	}
	for i, act := range []string{menus.ActShare, menus.ActCopy, menus.ActQR} {
		button := p.Lines[i+2]
		if button.Kind != "bar" || button.Item.Act != act || button.Item.Text != "" || button.Item.Name == "" {
			t.Fatalf("missing toolbar action %s", act)
		}
	}
	del := p.Lines[5]
	if del.Kind != "bar" || del.Item.Act != menus.ActDelete || !del.Item.Danger || del.Item.Confirm == "" || del.Item.Text != "" {
		t.Fatal("missing toolbar delete")
	}
	Choose(p.Place, 0, 1)
	Choose(p.Place, 1, 2)
	links := app.Store().Invitations()
	if len(links) != 1 || links[0].Name != "" || links[0].Lifetime != time.Hour || links[0].Limit != 2 || len(shown(t, 800).Pages) != 2 {
		t.Fatalf("autosave: %+v", links)
	}
	Back()
	if pg := shown(t, 800).Pages; len(pg) != 1 || pg[0].Invitation.Links[0].Key != key {
		t.Fatal("back to list")
	}
	p = open()
	if p.Lines[0].Ticked != 1 || p.Lines[1].Ticked != 2 {
		t.Fatal("reopen")
	}
	clip := make(clipboard, 2)
	menus.SetClipboard(clip)
	defer menus.SetClipboard(nil)
	pass := contacts.PassText(app.Store().InvitationSecret(strings.TrimPrefix(key, "l:")))
	Press(p.Place, 2)
	var shared string
	select {
	case shared = <-e.shared:
		if pass == "" || !strings.Contains(shared, pass) {
			t.Fatal("wrong invitation shared")
		}
	case <-clip:
		t.Fatal("share copied")
	case <-time.After(2 * time.Second):
		t.Fatal("no share sheet")
	}
	Press(p.Place, 3)
	select {
	case copied := <-clip:
		if copied != shared {
			t.Fatal("copy and share differ")
		}
	case <-e.shared:
		t.Fatal("copy opened sheet")
	case <-time.After(2 * time.Second):
		t.Fatal("no copy")
	}
	Press(p.Place, 4)
	if pages := shown(t, 800).Pages; len(pages) != 3 || pages[2].Title != lang.T(lang.SyncShowQR) {
		t.Fatal("QR from editor")
	}
	Back()
	if pages := shown(t, 800).Pages; len(pages) != 2 || pages[1].Place != p.Place {
		t.Fatal("return from QR")
	}
	Confirm(p.Place, 5)
	if len(app.Store().Invitations()) != 0 || len(shown(t, 800).Pages) != 1 {
		t.Fatal("delete from editor")
	}
}

func TestInvitationUsageThroughExpiry(t *testing.T) {
	start(t)
	app, err := api.TheApp()
	if err != nil {
		t.Fatal(err)
	}
	st := app.Store()
	st.SetSelf("200::1")
	shown(t, 800)
	Tab("call")
	shown(t, 800)
	Part("invite")
	shown(t, 800)
	id, err := st.CreateInvitation("Group", 3, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	secret := st.InvitationSecret(id)
	end := st.Invitations()[0].Expires
	check := func(n int, active bool) {
		t.Helper()
		pg := shown(t, 800).Pages[0]
		row := pg.Invitation.Links[0]
		if row.Active != active || row.Usage != lang.T(lang.InviteCountOf, n, 3) || row.Name != "Group" {
			t.Fatalf("wrong usage: %+v", row)
		}
		if active {
			if row.Expires != end.Unix() {
				t.Fatal("countdown lost")
			}
			return
		}
		if row.Status != lang.T(lang.InviteExpired) || row.Expires != 0 {
			t.Fatalf("expired: %+v", row)
		}
		for _, action := range []string{"copy", "share", "show-qr"} {
			if Invitation(pg.Place, row.Key, action) != "" {
				t.Fatal(action)
			}
		}
	}
	check(0, true)
	for i, host := range []string{"201::1", "201::2"} {
		_, accept := st.AdmitCall(host, func(p []byte) bool { return bytes.Equal(p, secret) })
		if accept == nil || !accept() {
			t.Fatal(host)
		}
		check(i+1, true)
	}
	time.Sleep(time.Until(end) + 10*time.Millisecond)
	check(2, false)
}
