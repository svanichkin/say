package ui

import (
	"github.com/svanichkin/say/menus"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/svanichkin/say/keys"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/saycore/api"
)

var sgr = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

// lineAt is the text drawn on a row of a screen (1-based), the escapes
// dropped and the cursor moves followed.
func rowsOf(screen string, rows, cols int) []string {
	grid := make([][]rune, rows+1)
	for i := range grid {
		grid[i] = []rune(strings.Repeat(" ", cols+1))
	}
	row, col := 1, 1
	move := regexp.MustCompile(`^\x1b\[(\d+);(\d+)H`)
	for len(screen) > 0 {
		if m := move.FindStringSubmatch(screen); m != nil {
			row, col = atoi(m[1]), atoi(m[2])
			screen = screen[len(m[0]):]
			continue
		}
		if loc := sgr.FindStringIndex(screen); loc != nil && loc[0] == 0 {
			screen = screen[loc[1]:]
			continue
		}
		r := []rune(screen)[0]
		screen = screen[len(string(r)):]
		if row >= 1 && row <= rows && col >= 1 && col <= cols {
			grid[row][col] = r
		}
		col++
	}
	out := make([]string, rows+1)
	for i := range grid {
		out[i] = strings.TrimRight(string(grid[i][1:]), " ")
	}
	return out
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

// find is the row (0-based, as rowsOf's) and the cell where sub is drawn
// first; -1 none.
func find(screen []string, sub string) (row, cell int) {
	for r, line := range screen {
		if c := cellIndex(line, sub); c >= 0 {
			return r, c
		}
	}
	return -1, -1
}

// startMenu makes the core's menu anew (through api: a card of Bob's in
// its folder) and shows it here; stop puts it away.
func startMenu(t *testing.T) (quit *bool) {
	t.Helper()
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "bob.vcf"), []byte("BEGIN:VCARD\nVERSION:3.0\nUID:BOB\nN:Smith;Bob;;;\nFN:Bob Smith\nitem1.URL:say:[201::1]\nitem1.X-ABLabel:home\nEND:VCARD\n"), 0o644)
	if err := api.Configure(&api.Settings{AudioCodec: "opus", Menu: welcomedConf(t), Contacts: dir, Port: 7777}); err != nil {
		t.Fatal(err)
	}
	if err := menus.StartMenu(); err != nil {
		t.Fatal(err)
	}
	quit = new(bool)
	StartHome(func() { *quit = true })
	ShowHome(true)
	t.Cleanup(func() { ShowHome(false); StopHome() })
	return quit
}

// The chosen line is on its colour on the middle row, what it opens shown
// to its right; the arrows move the list under it; Enter opens a column in
// the middle with the one before to its left; a field is typed in as soon
// as it is chosen; Esc goes back; x in the first column quits.
func TestHomeMenu(t *testing.T) {
	quit := startMenu(t)
	cols, rows := 100, 21
	mid := (termBorder + 1 + rows - termBorder) / 2
	screen := rowsOf(homeANSI(cols, rows), rows, cols)
	if _, bob := find(screen, "Bob Smith"); !strings.Contains(screen[mid], " Contacts ") || bob < cellIndex(screen[mid], "Contacts") {
		t.Fatalf("Contacts not chosen on the middle row %d, Bob not to its right: %q", mid, screen[mid])
	}
	homeKey(keys.Down) // the address to call: typed in at once
	for _, r := range "201::5" {
		homeKey(r)
	}
	screen = rowsOf(homeANSI(cols, rows), rows, cols)
	if !strings.Contains(screen[mid], "201::5▏") || !strings.Contains(screen[mid-1], "Contacts") {
		t.Fatalf("the field being typed in: %q, above it %q", screen[mid], screen[mid-1])
	}
	homeKey(keys.Up)
	homeKey('\r')
	screen = rowsOf(homeANSI(cols, rows), rows, cols)
	if _, bob := find(screen, "Bob Smith"); bob < 0 || cellIndex(screen[mid], "Contacts") < 0 || cellIndex(screen[mid], "Contacts") > bob {
		t.Fatalf("the contacts' column, the first to its left: %q", screen[mid])
	}
	homeKey(keys.Esc)
	for range 5 { // Contacts, the address, History, Invite, Settings, x
		homeKey(keys.Down)
	}
	homeKey('\r')
	if !*quit {
		t.Fatal("x in the first column did not quit")
	}
}

// A click on an item in the middle does it, one on the column to the right
// opens it at that item, one to the left goes back.
func TestHomeClicks(t *testing.T) {
	startMenu(t)
	cols, rows := 100, 21
	mid := (termBorder + 1 + rows - termBorder) / 2
	screen := rowsOf(homeANSI(cols, rows), rows, cols)
	r, c := find(screen, "Bob Smith")
	homeClick(c+1, r) // to the right: the contacts opened at Bob
	screen = rowsOf(homeANSI(cols, rows), rows, cols)
	if at := cellIndex(screen[mid], "Bob Smith"); at < 0 || at < cellIndex(screen[mid], "Contacts") {
		t.Fatalf("the click did not open the contacts at Bob: %q", screen[mid])
	}
	homeClick(cellIndex(screen[mid], "Contacts")+1, mid) // to the left: back
	homeANSI(cols, rows)
	if n := len(homeModel().Columns()); n != 1 {
		t.Fatalf("a click on the column to the left left %d columns", n)
	}
}

// Where the menu is, and the menu taken there (the look changed).
func TestHomeAt(t *testing.T) {
	startMenu(t)
	if at := HomeAt(); len(at) != 0 {
		t.Fatalf("at first: %v", at)
	}
	HomeGo("settings", "voices")
	if at := HomeAt(); !slices.Equal(at, []string{"settings", "voices"}) {
		t.Fatalf("taken to ghost mode's settings: %v", at)
	}
	homeKey(keys.Esc)
	if at := HomeAt(); !slices.Equal(at, []string{"settings"}) {
		t.Fatalf("back from there: %v", at)
	}
}

// A finger's tap in a menu is on the chosen item, wherever it is: a field's
// brings the keyboard up, with it up Enter; another's does it.
func TestTapMenu(t *testing.T) {
	startMenu(t)
	if !MenuTakesKeys() {
		t.Fatal("the home menu does not take the keys")
	}
	homeKey(keys.Down) // the address to call
	if !TapMenu(false) || len(homeModel().Columns()) != 1 {
		t.Fatal("a tap with a field chosen: no keyboard")
	}
	homeKey(keys.Up)
	if TapMenu(false) || len(homeModel().Columns()) != 2 {
		t.Fatal("a tap with Contacts chosen did not open them")
	}
}

// An empty field's placeholder is grey, what is filled in as the items.
func TestPlaceholderIsGrey(t *testing.T) {
	var layout homeLayout
	setTermHUD(true)
	defer setTermHUD(false)
	tint := [3]int{200, 40, 40}
	if _, got := layout.homeLine(menus.Item{Field: &menus.Field{Placeholder: "Name"}}, false, true, tint); got != homeFg(homeGrey) {
		t.Fatalf("a placeholder's ink: %+v", got)
	}
	_, item := layout.homeLine(menus.Item{Text: "Contacts"}, false, true, tint)
	if _, got := layout.homeLine(menus.Item{Field: &menus.Field{Value: "Bob", Placeholder: "Name"}}, false, true, tint); got != item {
		t.Fatalf("a field filled in: %+v, want an item's %+v", got, item)
	}
}

// cellIndex is where sub starts in a screen row, in cells (the frames'
// lines and the arrows are a cell each, more bytes); -1 if not there.
func cellIndex(row, sub string) int {
	at := strings.Index(row, sub)
	if at < 0 {
		return -1
	}
	return utf8.RuneCountInString(row[:at])
}

// The hint stays visible through both blink phases until actual input.
func TestHomeFieldCursor(t *testing.T) {
	startMenu(t)
	homeKey(keys.Down)
	cols, rows := 80, 12
	at := func(now time.Time) string { // the whole screen, a line
		chatState.Lock()
		chatState.typedAt = now
		chatState.Unlock()
		return strings.Join(rowsOf(homeANSI(cols, rows), rows, cols), "\n")
	}
	if !homeFieldChosen() {
		t.Fatal("a field chosen, no blink")
	}
	now := time.Now()
	hint := lang.T(lang.HomeDial)
	if on := at(now); !strings.Contains(on, "▏"+hint) {
		t.Fatalf("empty field lost its hint: %q", on)
	}
	if off := at(now.Add(-cursorBlinkPeriod)); strings.Contains(off, "▏") || !strings.Contains(off, hint) {
		t.Fatalf("hint blinked with cursor: %q", off)
	}
	homeKey('2')
	if typed := at(time.Now()); strings.Contains(typed, hint) || !strings.Contains(typed, "2▏") {
		t.Fatalf("first character did not replace the hint: %q", typed)
	}
	homeKey(0x7f)
	if cleared := at(time.Now()); !strings.Contains(cleared, "▏"+hint) {
		t.Fatalf("hint missing after clearing: %q", cleared)
	}
}

func TestEmptyDraftPlaceholder(t *testing.T) {
	layout := homeLayout{editing: true}
	it := menus.Item{Field: &menus.Field{Value: "1", Suffix: "%", Placeholder: "Введите код"}}
	text, _ := layout.homeLine(it, true, true, [3]int{})
	if !strings.HasSuffix(text, it.Field.Placeholder) || strings.Contains(text, "%") || layout.homeColumnWidth([]menus.Item{it}) < utf8.RuneCountInString(text) {
		t.Fatalf("cleared draft: %q", text)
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

func TestClassicInvitationEditor(t *testing.T) {
	startMenu(t)
	m := homeModel()
	if !m.Open([]string{"invite", "+"}, true) {
		t.Fatal("opening invitation form")
	}
	old := pixelMode
	pixelMode = true
	defer func() { pixelMode = old }()
	check := func(want string) {
		t.Helper()
		layout := readHomeLayout(m)
		col := layout.stack[len(layout.stack)-1]
		if col.items[0].Key != "inv:name" {
			t.Fatal("wrong field")
		}
		line, _ := layout.homeLine(col.items[0], col.cur == 0, true, [3]int{})
		if !strings.Contains(line, want) || (want != lang.T(lang.InviteName) && strings.Contains(line, lang.T(lang.InviteName))) {
			t.Fatalf("name row %q, want %q (selection %d)", line, want, col.cur)
		}
	}
	hint := lang.T(lang.InviteName)
	check(hint)
	m.Click(0)
	if it, ok := homeCurrent(m); !ok || it.Key != "inv:name" {
		t.Fatal("click left the name field")
	}
	homeKey('Я')
	check("Я")
	homeKey(keys.Down)
	check("Я")
	homeKey(keys.Up)
	check("Я")
	homePaste("на")
	check("Яна")
	m.Choose(1)
	check("Яна")
	m.Choose(0)
	for range 3 {
		homeKey(0x7f)
	}
	check(hint)
	homeKey('\r')
	check(hint)
	m.Choose(0)
	homePaste("Друзья")
	m.Choose(3)
	check("Друзья")
	layout := readHomeLayout(m)
	form := layout.stack[len(layout.stack)-1]
	if homeChoices(form.items) || len(form.items) != 5 || !form.items[3].Back || !form.items[4].Close {
		t.Fatal("new invitation must have only back and close below the line")
	}
	if len(menus.InviteCards()) != 0 {
		t.Fatal("draft saved before leaving")
	}
	m.Enter()
	if !slices.Equal(m.Navigation().Path, []string{"invite"}) {
		t.Fatal("did not return to list")
	}
	cards := menus.InviteCards()
	if len(cards) != 1 || cards[0].Title != "Друзья" {
		t.Fatalf("created invitations: %+v", cards)
	}
	m.Enter()
	check(hint)
	m.Back()
	if len(menus.InviteCards()) != 1 {
		t.Fatal("empty draft saved on back")
	}
	m.Enter()
	homePaste("Семья")
	m.Back()
	if cards := menus.InviteCards(); len(cards) != 2 || cards[0].Title != "Семья" {
		t.Fatal("last edit lost on back")
	}
	m.Enter()
	m.Choose(1)
	m.Enter()
	if it, ok := homeCurrent(m); !ok || it.Key != "t:0s" {
		t.Fatal("expected unlimited lifetime")
	}
	m.Enter()
	if len(m.Navigation().Path) == 3 {
		m.Back()
	}
	if len(menus.InviteCards()) != 2 {
		t.Fatal("leaving the picker saved the draft")
	}
	m.Choose(4)
	m.Enter()
	if len(menus.InviteCards()) != 3 {
		t.Fatal("explicit unlimited choice lost on close")
	}
}

func TestClassicInviteLimit(t *testing.T) {
	startMenu(t)
	m := homeModel()
	if !m.Open([]string{"invite", "+", "inv:people"}, true) {
		t.Fatal("opening limit picker")
	}
	old := pixelMode
	pixelMode = true
	defer func() { pixelMode = old }()
	layout := readHomeLayout(m)
	col := layout.stack[len(layout.stack)-1]
	i := slices.IndexFunc(col.items, func(it menus.Item) bool { return it.Key == "n:own" })
	if i < 0 {
		t.Fatal("missing custom limit")
	}
	width := layout.homeColumnWidth(col.items)
	m.Click(i)
	hint := lang.T(lang.InvitePeopleOwn)
	check := func(want string) {
		t.Helper()
		const cols, rows = 110, 31
		line := rowsOf(homeANSI(cols, rows), rows, cols)[(rows+1)/2]
		if !strings.Contains(line, want) {
			t.Fatalf("wanted %q on selected row: %q", want, line)
		}
	}
	check(hint)
	homePaste("100001")
	homeKey(keys.Up)
	homeKey(keys.Down)
	check(hint)
	homePaste("37")
	check("37")
	homeKey(keys.Up)
	layout = readHomeLayout(m)
	col = layout.stack[len(layout.stack)-1]
	if layout.homeColumnWidth(col.items) != width || !homeChoices(col.items) {
		t.Error("custom limit changed the layout")
	}
	m.Back()
	m.Enter()
	check("37")
	homeKey(0x7f)
	homeKey(0x7f)
	check(hint)
	homeKey(keys.Up)
	homeKey(keys.Down)
	check(hint)
}
