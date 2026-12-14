package ui

import (
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/internal/actions"
	"github.com/svanichkin/say/lang"
	"strings"
	"testing"
	"time"

	"github.com/svanichkin/say/keys"
)

func drawnItems() []statusItemAt {
	statusItems.Lock()
	defer statusItems.Unlock()
	return append([]statusItemAt(nil), statusItems.at...)
}

// While a call is dialled the status has x under a line: a click on it,
// or Enter, cancels the dial; with nothing dialled there is none.
func TestDialCancelX(t *testing.T) {
	cancelled := make(chan struct{}, 4)
	hangUp = func() { cancelled <- struct{}{} }
	ShotDialing(true)
	defer func() { hangUp = func() { actions.Current().HangUp() }; ShotDialing(false) }()
	setTermHUD(true)
	defer setTermHUD(false)
	cols, rows := 100, 20
	statusANSI(cols, rows, "DIALING\n[200::1]:7000")
	at := drawnItems()
	if len(at) != 1 || at[0].to <= at[0].from {
		t.Fatal("no x while dialling")
	}
	if !statusClick((at[0].from+at[0].to)/2, at[0].row) {
		t.Fatal("the x's place is not where it is drawn")
	}
	<-cancelled
	if statusClick(at[0].from, at[0].row-1) {
		t.Fatal("a click above the x cancels")
	}
	chatKey('\r')
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("Enter did not cancel the dial")
	}
	ShotDialing(false)
	statusANSI(cols, rows, "WAITING")
	if len(drawnItems()) != 0 {
		t.Fatal("an x with nothing dialled")
	}
}

// A call ringing has ✓ and x under a line, ✓ chosen: ↓ chooses x, Enter
// does the chosen one, Esc declines, a click does the one clicked; the
// answer is given once, and the screen it replaced comes back.
// answers takes the answers given to the call ringing in place of
// api.Answer, for the test's time.
func answers(t *testing.T, got func(yes, ghost bool)) {
	answerCall = got
	t.Cleanup(func() { answerCall = model.Answer })
}

func TestRinging(t *testing.T) {
	setTermHUD(true)
	defer setTermHUD(false)
	cols, rows := 100, 24
	SetStatusMessage("WAITING")
	defer SetStatusMessage("")
	type answer struct{ yes, ghost bool }
	for _, tc := range []struct {
		name string
		keys []rune
		want answer
	}{
		{"enter", []rune{'\r'}, answer{true, false}},
		{"down enter", []rune{keys.Down, '\r'}, answer{true, true}},
		{"down down enter", []rune{keys.Down, keys.Down, '\r'}, answer{false, false}},
		{"esc", []rune{keys.Esc}, answer{false, false}},
	} {
		got := make(chan answer, 2)
		answers(t, func(yes, ghost bool) { got <- answer{yes, ghost} })
		Ringing("Alice", "200::1", false, false)
		if HomeShown() {
			t.Fatal("home shown while ringing")
		}
		screen := statusANSI(cols, rows, currentStatusMessage())
		if !strings.Contains(screen, "Alice") || !strings.Contains(screen, "✓") {
			t.Fatalf("%s: the ringing screen lacks who or ✓", tc.name)
		}
		if at := drawnItems(); len(at) != 3 || at[1].row <= at[0].row || at[2].row <= at[1].row {
			t.Fatalf("%s: items %v", tc.name, at)
		}
		for _, r := range tc.keys {
			chatKey(r)
		}
		chatKey('\r') // a second answer is not given
		if a := <-got; a != tc.want || len(got) != 0 {
			t.Fatalf("%s: answered %+v, want %+v once", tc.name, a, tc.want)
		}
		RingingOver()
		if currentStatusMessage() != "WAITING" {
			t.Fatalf("%s: status %q after ringing", tc.name, currentStatusMessage())
		}
	}
	got := make(chan bool, 1)
	answers(t, func(yes, _ bool) { got <- yes })
	Ringing("Bob", "200::2", false, false)
	statusANSI(cols, rows, currentStatusMessage())
	at := drawnItems()
	statusClick(at[2].from, at[2].row)
	if <-got {
		t.Fatal("a click on x answered")
	}
	RingingOver()
}

// A call from someone in ghost mode: its heading says so, and answering in
// ghost mode too is chosen first, by that name.
func TestRingingGhost(t *testing.T) {
	lang.SetLanguages("ru")
	defer lang.SetLanguages("en")
	got := make(chan [2]bool, 1)
	answers(t, func(yes, ghost bool) { got <- [2]bool{yes, ghost} })
	Ringing("ghost", "200::9", true, true)
	defer RingingOver()
	if !strings.HasPrefix(currentStatusMessage(), lang.T(lang.IncomingGhost)) {
		t.Fatalf("heading %q", currentStatusMessage())
	}
	acts, sel := statusActions()
	if len(acts) != 3 || sel != 1 || acts[1].text != lang.T(lang.AnswerGhostToo) {
		t.Fatalf("items %+v, chosen %d", acts, sel)
	}
	chatKey('\r')
	if a := <-got; a != [2]bool{true, true} {
		t.Fatalf("answered %v, want in ghost mode", a)
	}
}
