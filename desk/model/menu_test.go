package model

import (
	"github.com/svanichkin/say/menus"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/core"
)

func keysOf(c Column) string {
	var ks []string
	for _, it := range c.Items {
		ks = append(ks, it.Key)
	}
	return strings.Join(ks, " ")
}

func top(m *Menu) Column { cs := m.Columns(); return cs[len(cs)-1] }

func at(t *testing.T, m *Menu, key string) {
	t.Helper()
	c := top(m)
	for i, it := range c.Items {
		if it.Key == key {
			m.Choose(i)
			return
		}
	}
	t.Fatalf("no %q in %s", key, keysOf(c))
}

// The menu through api: the first column with the window's own items
// before x; down into the settings and the network, a switch turned, back
// up; x on the first column closes the window.
func TestMenu(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bob.vcf"), []byte("BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\nitem1.URL:say:[201::1]\nitem1.X-ABLabel:home\nEND:VCARD\n"), 0o644)
	core.LoadPrefs("", false, false)
	startMenu(t, dir)
	closed, quit := false, false
	m := NewMenu([]Own{{Key: "quit", Text: "Quit", Do: func() { quit = true }}})
	m.Close = func() { closed = true }
	if got := keysOf(top(m)); !strings.HasSuffix(got, "settings quit x") {
		t.Fatalf("the first column: %s", got)
	}
	at(t, m, "settings")
	m.Enter()
	at(t, m, "privacy")
	m.Enter()
	if got := keysOf(top(m)); !strings.HasSuffix(got, "lan p2p services < x") {
		t.Fatalf("the privacy: %s", got)
	}
	lan := core.LAN()
	at(t, m, "lan")
	m.Enter()
	if core.LAN() == lan {
		t.Fatal("Local network not turned")
	}
	if it := top(m).Items[top(m).Cur]; it.Key != "lan" || (it.State == menus.SwitchOn) != core.LAN() {
		t.Fatalf("after the turn: %+v", it)
	}
	m.Back()
	m.Back()
	if n := len(m.Columns()); n != 1 {
		t.Fatalf("%d columns after two backs", n)
	}
	at(t, m, "quit")
	m.Enter()
	if !quit {
		t.Fatal("Quit not done")
	}
	at(t, m, "x")
	m.Enter()
	if !closed {
		t.Fatal("x on the first column did not close")
	}
}

// A person's devices, and Edit, its − asking twice (its Confirm read
// after the first press); a field typed in and set as it is left.
// A view with tabs and a tab's parts side by side (Open): another part in
// place of the one open, a tab's first column, the same one again.
func TestOpenPart(t *testing.T) {
	core.LoadPrefs("", false, false)
	startMenu(t, t.TempDir())
	m := NewMenu(nil)
	shows := func(want ...string) {
		t.Helper()
		if got := top(m).Keys; strings.Join(got, "/") != strings.Join(want, "/") {
			t.Fatalf("shown: %v, want %v", got, want)
		}
	}
	for _, keys := range [][]string{{"settings", "device"}, {"settings", "interface"}, {"settings", "interface"}, {"settings"}, {"contacts"}} {
		if !m.Open(keys, true) {
			t.Fatalf("%v not opened", keys)
		}
		shows(keys...)
	}
	if m.Open([]string{"dial"}, true) { // a field: chosen, no column
		t.Fatal("the address to call opened a column")
	}
	shows()
	if c := top(m); c.Items[c.Cur].Key != "dial" {
		t.Fatalf("chosen: %s", c.Items[c.Cur].Key)
	}
}

func TestMenuForm(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bob.vcf"), []byte("BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\nitem1.URL:say:[201::1]\nitem1.X-ABLabel:home\nEND:VCARD\n"), 0o644)
	startMenu(t, dir)
	m := NewMenu(nil)
	at(t, m, "contacts")
	m.Enter()
	at(t, m, "p:BOB")
	m.Enter()
	at(t, m, "del") // − under Bob's devices
	m.Enter()
	if text, _ := m.Shown(len(m.Columns())-1, top(m).Items[top(m).Cur]); text == Trash {
		t.Fatal("− pressed once does not read its Confirm")
	}
	m.Up() // moving off takes the first press back
	if text, _ := m.Shown(len(m.Columns()), menus.Item{Act: menus.ActDelete, Does: true, Confirm: "sure"}); text != Trash {
		t.Fatalf("in a column not open, shown beside, it reads %q", text)
	}
	at(t, m, "del")
	if text, _ := m.Shown(len(m.Columns())-1, top(m).Items[top(m).Cur]); text != Trash {
		t.Fatalf("after moving off it reads %q", text)
	}
	at(t, m, "middle")
	for _, r := range "Rob" {
		m.Type(r)
	}
	m.Down() // leaving the field sets it
	js, _ := menus.Menu(`["contacts","p:BOB"]`)
	if !strings.Contains(js, `"value":"Rob"`) {
		t.Fatalf("the name typed: %s", js)
	}
}

// The contacts folder's path: entered, the folders are shown down to ours
// at once (the first press); x in them goes back to the path, not to the
// first column.
func TestFolderPathDescends(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "people", "contacts")
	os.MkdirAll(dir, 0o755)
	core.LoadPrefs("", false, false)
	startMenu(t, dir)
	m := NewMenu(nil)
	at(t, m, "settings")
	m.Enter()
	at(t, m, "contacts")
	m.Enter()
	if !strings.Contains(keysOf(top(m)), "dir") {
		t.Skip("no folder's path here (the system's book in use)")
	}
	at(t, m, "dir")
	m.Enter()
	n := len(m.Columns())
	if n < 6 { // first, settings, contacts, the root, and the folders down to ours
		t.Fatalf("entered the path: %d columns", n)
	}
	at(t, m, "x")
	m.Enter()
	if !strings.Contains(keysOf(top(m)), "dir") {
		t.Fatalf("x went to %s, not back to the path", keysOf(top(m)))
	}
}

// A column opened under the pointer keeps its Start item chosen until the
// pointer goes onto another item.
func TestPointKeepsStart(t *testing.T) {
	m := &Menu{cols: []Column{{Keys: []string{"a"}, Items: []menus.Item{{Key: "x", Does: true}, {Key: "y", Does: true}, {Key: "z", Does: true}}, Cur: 0}}}
	m.Point(1) // the pointer as the column came: on y
	if m.cols[0].Cur != 0 {
		t.Fatalf("chosen %d as the column came, want 0", m.cols[0].Cur)
	}
	m.Point(1)
	if m.cols[0].Cur != 0 {
		t.Fatalf("chosen %d on the same item, want 0", m.cols[0].Cur)
	}
	m.Point(2)
	if m.cols[0].Cur != 2 {
		t.Fatalf("chosen %d, want 2", m.cols[0].Cur)
	}
}

// startMenu makes the menu anew, its cards in dir.
func startMenu(t *testing.T, dir string) {
	t.Helper()
	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: welcomedConf(t), Contacts: dir, Port: 7777}); err != nil {
		t.Fatal(err)
	}
	if err := menus.StartMenu(); err != nil {
		t.Fatal(err)
	}
}

func TestMenuNeed(t *testing.T) {
	startLooks(t)
	m := NewMenu(nil)
	defer m.Stop()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cols = append(m.cols, Column{Keys: []string{"draft"}, Items: []menus.Item{{Key: "given", Field: &menus.Field{Need: "name"}}}})
	if m.mayLeaveLocked() || len(m.blink) == 0 {
		t.Fatal("first attempt should mark missing name")
	}
	if !m.mayLeaveLocked() {
		t.Fatal("second attempt should leave")
	}
}

// Each thing done has its sound: moving, opening, a switch, back, x, a
// delete pressed once and twice, letters typed jumping to an item.
func TestMenuSounds(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bob.vcf"), []byte("BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\nitem1.URL:say:[201::1]\nitem1.X-ABLabel:home\nEND:VCARD\n"), 0o644)
	core.LoadPrefs("", false, false)
	startMenu(t, dir)
	m := NewMenu(nil)
	defer m.Stop()
	var got []string
	m.Sound = func(name string) { got = append(got, name) }
	last := func() string {
		if len(got) == 0 {
			return ""
		}
		s := got[len(got)-1]
		got = nil
		return s
	}
	step := func(what string, do func(), want string) {
		t.Helper()
		do()
		if s := last(); s != want {
			t.Fatalf("%s: sound %q, want %q", what, s, want)
		}
	}
	step("down", m.Down, "move")
	step("up", m.Up, "move")
	at(t, m, "settings")
	last()
	step("settings", m.Enter, "open")
	at(t, m, "privacy")
	last()
	step("the privacy", m.Enter, "open")
	at(t, m, "lan")
	want := "on"
	if core.LAN() {
		want = "off"
	}
	step("the switch", m.Enter, want)
	m.Enter() // as it was
	last()
	step("back", m.Back, "back")
	at(t, m, "x")
	last()
	step("x", m.Enter, "close")
	at(t, m, "contacts")
	m.Enter()
	at(t, m, "p:BOB")
	m.Enter()
	at(t, m, "del")
	last()
	step("− once", m.Enter, "arm")
	step("− again", m.Enter, "delete")
}

// Letters typed outside a field jump to the item they begin: within a
// second a word, one letter again the next with it.
func TestMenuJump(t *testing.T) {
	m := &Menu{cols: []Column{{Items: []menus.Item{{Key: "a", Text: "Anna", Does: true}, {Key: "b", Text: "Bob", Does: true}, {Key: "c", Text: "Boris", Does: true}, {Key: "d", Text: "Carol", Does: true}}}}}
	m.jumpLocked('b')
	if m.cols[0].Cur != 1 {
		t.Fatalf("b: at %d", m.cols[0].Cur)
	}
	m.jumpLocked('o')
	m.jumpLocked('r')
	if m.cols[0].Cur != 2 {
		t.Fatalf("bor: at %d", m.cols[0].Cur)
	}
	m.typedAt = m.typedAt.Add(-2 * time.Second)
	m.jumpLocked('c')
	if m.cols[0].Cur != 3 {
		t.Fatalf("c after a pause: at %d", m.cols[0].Cur)
	}
}

// An item not to be chosen (a call off the network) blinks, and is not done.
func TestMenuOff(t *testing.T) {
	m := &Menu{flashes: map[string]flash{}, blink: map[string]time.Time{},
		cols: []Column{{Items: []menus.Item{{Key: "dev", Text: "home", Off: true, Does: true}}}}}
	m.Enter()
	if _, ok := m.blink[`["dev"]`]; !ok {
		t.Fatal("an item off did not blink")
	}
}

// Only what can be done is chosen: a line that only tells something, or
// cannot be done now, is passed by the arrows, the pointer and the letters,
// and a click on it does nothing.
func TestMenuPassesWhatDoesNothing(t *testing.T) {
	items := []menus.Item{
		{Key: "net", Text: "Network", Online: true},
		{Key: "a", Text: "a", Does: true},
		{Key: "off", Text: "off", Does: true, Off: true},
		{Key: "note", Text: "note"},
		{Key: "b", Text: "b", Opens: true},
		{Key: "end", Text: "end"},
	}
	m := &Menu{flashes: map[string]flash{}, blink: map[string]time.Time{}, cols: []Column{{Items: items, Cur: nearest(items, 0)}}}
	at := func(want int, after string) {
		t.Helper()
		if got := m.cols[0].Cur; got != want {
			t.Fatalf("%s: at %d, want %d", after, got, want)
		}
	}
	at(1, "at first")
	m.Up()
	at(1, "up")
	m.Down()
	at(4, "down")
	m.Down()
	at(4, "down at the end")
	m.Choose(3)
	m.Choose(2)
	at(4, "the pointer on what does nothing")
	m.mu.Lock()
	m.jumpLocked('n')
	m.mu.Unlock()
	at(4, "n typed")
	m.Click(0)
	if at(4, "a click on what does nothing"); len(m.cols) != 1 {
		t.Fatal("a click on what does nothing entered the item chosen")
	}
	m.Up()
	at(1, "up again")
	if got := nearest(items, 5); got != 4 {
		t.Fatalf("nearest to the end: %d", got)
	}
}

// A slider moves a step by the arrows, within its ends, and where its bar is
// clicked; nothing is typed in it; it reads its name, its bar and the number.
func TestSlider(t *testing.T) {
	value := 50
	menus.SetSettings(func() []menus.Own {
		return []menus.Own{{Key: "s", Text: "Round", Slide: &menus.Slide{Value: value, Max: 100, Step: 5, Suffix: "%", Set: func(v int) { value = v }}}}
	})
	defer menus.SetSettings(nil)
	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: welcomedConf(t), Contacts: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if err := menus.StartMenu(); err != nil {
		t.Fatal(err)
	}
	m := NewMenu(nil)
	m.Listen()
	defer m.Stop()
	m.Go([]string{"settings"})
	if m.Slide(1) {
		t.Fatal("an item that is no slider slid")
	}
	at := -1
	for i, it := range m.Columns()[1].Items {
		if it.Key == "s" {
			at = i
		}
	}
	m.Choose(at)
	read := func() string { return Reads(m.Columns()[1].Items[at]) }
	if got := read(); got != "Round ──────●──────  50%" {
		t.Errorf("it reads %q", got)
	}
	m.Slide(1)
	m.Type('7')
	m.Backspace() // not in a field typed in: back
	if value != 55 || len(m.Columns()) != 1 {
		t.Fatalf("→: %d; after Backspace %d columns", value, len(m.Columns()))
	}
	m.Go([]string{"settings"})
	m.SlideAt(at, 0)
	m.Slide(-1)
	if value != 0 || read() != "Round ●────────────   0%" {
		t.Errorf("at its beginning: %d, %q", value, read())
	}
	m.SlideAt(at, SlideCells-1)
	m.Slide(1)
	if value != 100 || read() != "Round ────────────● 100%" {
		t.Errorf("at its end: %d, %q", value, read())
	}
}

// Our camera is on only while the window shows the menu: closed or minimized
// on Appearance, it goes off; shown again, it is back.
func TestCameraWithWindow(t *testing.T) {
	was := watchSelf
	defer func() { watchSelf = was }()
	on := 0
	watchSelf = func(api.Picture) func() { on++; return func() { on-- } }
	startMenu(t, t.TempDir())
	m := NewMenu(nil)
	defer m.Stop()
	m.Open([]string{"settings", "look"}, false)
	m.Picture()
	for i, shown := range []bool{true, false, false, true, true} {
		m.SetVisible(shown)
		if (on == 1) != shown || on > 1 {
			t.Fatalf("step %d: shown %v, cameras on %d", i, shown, on)
		}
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

func TestClassicPairingHeadings(t *testing.T) {
	items := []menus.Item{
		{Key: "title", Role: menus.RoleTitle},
		{Key: "qr-title", Role: menus.RoleSection},
		{Key: "scan", Camera: true, Whole: true},
		{Key: "invite", Hovers: true, HoverQR: true},
		{Key: "code-title", Role: menus.RoleSection, Apart: true},
		{Key: "enter-code", Field: &menus.Field{}},
		{Key: "copy-code", Does: true, Act: menus.ActCopy, Bottom: true},
		{Key: "<", Back: true}, {Key: "x", Close: true},
	}
	if len(new(Menu).visibleItems(items)) != len(items) {
		t.Fatal("native menu lost its headings")
	}
	rows := (&Menu{classic: true}).visibleItems(items)
	if got := keysOf(Column{Items: rows}); got != "scan invite enter-code copy-code < x" || NavFrom(rows) != 3 || Reads(rows[3]) != Copy {
		t.Fatalf("classic pairing menu: %s", got)
	}
}
