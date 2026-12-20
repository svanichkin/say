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

// The address field chosen shows the chat's blinking cursor, no
// placeholder; on and off in turn.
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
	if on := at(now); !strings.Contains(on, "▏") || strings.Contains(on, lang.T(lang.HomeDial)) {
		t.Fatalf("the empty field chosen: the cursor, no placeholder: %q", on)
	}
	if off := at(now.Add(-cursorBlinkPeriod)); strings.Contains(off, "▏") {
		t.Fatalf("the cursor off: %q", off)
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
