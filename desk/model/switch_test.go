package model

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/core"
)

// The looks' switch, the same on every platform: a computer's (desk) and
// a phone's (menuview) take the menu from one look's window to the
// other's through Switch, at the place the first showed.

const bobCard = "BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nFN:Bob\nN:;Bob;;;\nitem1.URL:say://[201::1]:7777\nEND:VCARD\n"

// startLooks makes the menu anew with Bob in the book and the look's
// choice in Interface (as the programs set it).
func startLooks(t *testing.T) {
	t.Helper()
	core.LoadPrefs("", false, false)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bob.vcf"), []byte(bobCard), 0o644); err != nil {
		t.Fatal(err)
	}
	classic := true
	menus.SetLook(func() (bool, bool) { return classic, true }, func(on bool) { classic = on })
	startMenu(t, dir)
}

// classicView is Say's window (its menu: m) as the switch sees it.
func classicView(m *Menu) View {
	return View{
		Snapshot: func() *Navigation { nav := m.Navigation(); return &nav },
		Prepare:  func() error { return nil },
		Show:     func() {},
		Restore:  func(nav Navigation) { m.Restore(nav) },
		Release:  func() {},
	}
}

// systemView is a computer's system look (its lists: w) as the switch
// sees it (Windows', Linux'; a Mac's and a phone's lists say where they
// are as a page, PageAt).
func systemView(w *Way) View {
	return View{
		Snapshot: func() *Navigation { nav := w.Navigation(); return &nav },
		Prepare:  func() error { return nil },
		Show:     func() {},
		Restore:  func(nav Navigation) { w.Restore(nav) },
		Release:  func() {},
	}
}

// pageView is a Mac's or a phone's native lists as the switch sees them:
// they show pages (PageAt) and tell the page shown.
func pageView(page *[]string) View {
	return View{
		Snapshot: func() *Navigation { return &Navigation{Path: *page} },
		Prepare:  func() error { return nil },
		Show:     func() {},
		Restore:  func(nav Navigation) { *page = PageAt(nav) },
		Release:  func() {},
	}
}

func path(m *Menu) string { return strings.Join(top(m).Keys, "/") }

func chosen(m *Menu) string {
	c := top(m)
	if c.Cur < 0 || c.Cur >= len(c.Items) {
		return ""
	}
	return c.Items[c.Cur].Key
}

// The look chosen on Interface's page goes on at its choice: the native
// lists on that page, Say's window at the choice's own column; from that
// column, the lists at the page again. Other places are kept as they are.
func TestSwitchLookPlace(t *testing.T) {
	startLooks(t)
	m := NewMenu(nil)
	defer m.Stop()
	page := []string{"settings", "interface"}
	if err := Switch(pageView(&page), classicView(m)); err != nil {
		t.Fatal(err)
	}
	if got := path(m); got != "settings/interface/skin" {
		t.Fatalf("the lists on Interface's page: Say's window at %s, not the look's choice", got)
	}
	if err := Switch(classicView(m), pageView(&page)); err != nil {
		t.Fatal(err)
	}
	if strings.Join(page, "/") != "settings/interface" {
		t.Fatalf("Say's window at the look's choice: the lists at %v, not Interface's page", page)
	}
	page = []string{"settings", "device"}
	if err := Switch(pageView(&page), classicView(m)); err != nil {
		t.Fatal(err)
	}
	if got := path(m); got != "settings/device" {
		t.Fatalf("the lists on Device's page: Say's window at %s", got)
	}
	edit := Navigation{Path: []string{"settings", "interface"}, Selected: "x", Editing: true}
	if got := LookLeft(edit); !reflect.DeepEqual(got, edit) {
		t.Fatalf("an edit moved: %+v", got)
	}
}

// Say's window → the system's lists → Say's window again: each place as
// it was (the column, the item chosen in it). A part chosen, not opened, in
// a tab's column comes back opened: the system's lists show it at the
// right all the same (a Mac's too: PageAt).
func TestSwitchRoundTrip(t *testing.T) {
	startLooks(t)
	m := NewMenu(nil)
	defer m.Stop()
	sys := NewMenu(nil)
	defer sys.Stop()
	w := NewWay(sys)
	places := []Navigation{
		{Path: []string{"contacts", "p:BOB"}},
		{Path: []string{"settings", "device"}},
		{Path: menus.LookPlace()},
	}
	for _, nav := range places {
		if !m.Restore(nav) {
			t.Fatalf("%+v: not a place", nav)
		}
		want := m.Navigation()
		if err := Switch(classicView(m), systemView(w)); err != nil {
			t.Fatal(err)
		}
		m.Go(nil) // Say's window elsewhere meanwhile
		if err := Switch(systemView(w), classicView(m)); err != nil {
			t.Fatal(err)
		}
		if got := m.Navigation(); !reflect.DeepEqual(got, want) {
			t.Fatalf("%+v: back at %+v, want %+v", nav, got, want)
		}
	}
	// Interface's page shown by the lists: back at the look's choice
	// (LookLeft), the way a look chosen there goes on.
	for _, nav := range []Navigation{
		{Path: []string{"settings"}, Selected: "interface"},
		{Path: []string{"settings", "interface"}, Selected: "sounds"},
	} {
		m.Restore(nav)
		if err := Switch(classicView(m), systemView(w)); err != nil {
			t.Fatal(err)
		}
		if err := Switch(systemView(w), classicView(m)); err != nil {
			t.Fatal(err)
		}
		if got := path(m); got != strings.Join(menus.LookPlace(), "/") {
			t.Fatalf("%+v: back at %s, not the look's choice", nav, got)
		}
	}
	m.Restore(Navigation{Path: []string{"contacts"}, Selected: "p:BOB"})
	if err := Switch(classicView(m), systemView(w)); err != nil {
		t.Fatal(err)
	}
	if err := Switch(systemView(w), classicView(m)); err != nil {
		t.Fatal(err)
	}
	if got := path(m); got != "contacts/p:BOB" {
		t.Fatalf("a part chosen: back at %s, not opened", got)
	}
}

// A field being typed in goes over with what is typed, as it is.
func TestSwitchKeepsEdit(t *testing.T) {
	startLooks(t)
	m := NewMenu(nil)
	defer m.Stop()
	m.Go([]string{"contacts", "p:BOB"})
	at(t, m, "middle")
	m.Paste("Анна")
	want := m.Navigation()
	n := NewMenu(nil)
	defer n.Stop()
	if err := Switch(classicView(m), classicView(n)); err != nil {
		t.Fatal(err)
	}
	if got := n.Navigation(); !reflect.DeepEqual(got, want) {
		t.Fatalf("the edit: %+v, want %+v", got, want)
	}
}

// A say:// link: an address in the book, the person's card (from any
// place: the settings too), back from it, the contacts at that person;
// an address no one has, the Call tab with it in its field; not an
// address (label@ neither), nothing moves.
func TestLinkPlaces(t *testing.T) {
	startLooks(t)
	m := NewMenu(nil)
	defer m.Stop()
	m.Use() // the view the person acts in: the link's answers come to it
	m.Go([]string{"settings", "interface"})
	for _, link := range []string{"say://[201::1]:7777", "say:[201::1]"} {
		if addr, err := menus.OpenURL(link); err != nil || addr != "" {
			t.Fatalf("%s: %q %v", link, addr, err)
		}
		if got := path(m); got != "contacts/p:BOB" {
			t.Fatalf("%s: at %s, not Bob's card", link, got)
		}
		m.Go([]string{"settings"})
	}
	if _, err := menus.OpenURL("say://[201::1]:7777"); err != nil {
		t.Fatal(err)
	}
	m.Back()
	if path(m) != "contacts" || chosen(m) != "p:BOB" {
		t.Fatalf("back from the card: at %s on %q", path(m), chosen(m))
	}
	addr, err := menus.OpenURL("say://[202::5]:7001")
	if err != nil || addr != "[202::5]:7001" {
		t.Fatalf("an address no one has: %q %v", addr, err)
	}
	if len(m.Columns()) != 1 || chosen(m) != "dial" {
		t.Fatalf("an address no one has: at %s on %q, not the Call tab", path(m), chosen(m))
	}
	if f := top(m).Items[top(m).Cur].Field; f == nil || f.Value != "[202::5]:7001" {
		t.Fatalf("the Call tab's field: %+v", f)
	}
	before := m.Navigation()
	for _, bad := range []string{"say:nothing", "say://Phone@[201::1]:7777"} { // label@: no address
		if _, err := menus.OpenURL(bad); err == nil {
			t.Fatalf("%s taken", bad)
		}
	}
	if got := m.Navigation(); !reflect.DeepEqual(got, before) {
		t.Fatalf("not an address moved the menu: %+v", got)
	}
}

// Into an item and back: the column before at that item, each time;
// another place and back again: the same.
func TestBackKeepsPlace(t *testing.T) {
	startLooks(t)
	m := NewMenu(nil)
	defer m.Stop()
	for _, step := range [][]string{
		{"contacts", "p:BOB"},
		{"settings", "interface"},
		{"settings", "device"},
		{"settings", "interface", "skin"},
	} {
		m.Go(step[:len(step)-1])
		at(t, m, step[len(step)-1])
		m.Enter()
		if got := path(m); got != strings.Join(step, "/") {
			t.Fatalf("into %v: at %s", step, got)
		}
		m.Back()
		if path(m) != strings.Join(step[:len(step)-1], "/") || chosen(m) != step[len(step)-1] {
			t.Fatalf("back from %v: at %s on %q", step, path(m), chosen(m))
		}
	}
}

// A computer's system lists: a tab's part kept as the other tab is shown
// and back; Say's window told it, and back.
func TestTabsKeepPart(t *testing.T) {
	startLooks(t)
	m := NewMenu(nil)
	defer m.Stop()
	w := NewWay(m)
	for _, do := range []func(){ // each step drawn (Now), as the window does
		func() { w.ChooseTab("settings") },
		func() { w.ChoosePart("interface") },
		func() { w.ChooseTab("contacts") },
		func() { w.ChooseTab("settings") },
	} {
		do()
		w.Now(true)
	}
	if w.Part != "interface" {
		t.Fatalf("Settings again: at %q, not Interface", w.Part)
	}
	if nav := w.Navigation(); strings.Join(nav.Path, "/") != "settings/interface" {
		t.Fatalf("the place told: %+v", nav)
	}
}
