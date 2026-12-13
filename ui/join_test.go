package ui

import (
	"strings"
	"testing"

	"github.com/svanichkin/say/keys"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/saycore/api"
)

// Say starts with its node coming into the network, not the menu; Enter or a
// click goes to the menu, other keys do nothing; a call is over it.
func TestJoinBeforeTheMenu(t *testing.T) {
	startMenu(t)
	defer JoinOver()
	screen := func() string {
		g := screenCanvas(100, 24).g
		var b strings.Builder
		for r := 1; r <= g.Rows; r++ {
			b.WriteString(rowText(g, r) + "\n")
		}
		return b.String()
	}
	for name, leave := range map[string]func(){"Enter": func() { KeyInput('\r') }, "a click": func() { ClickAt(3, 3) }} {
		Join()
		if s := screen(); HomeShown() || MenuTakesKeys() || !strings.Contains(s, lang.T(lang.JackIn)) || !strings.Contains(s, lang.T(lang.Peers, 0)) {
			t.Fatalf("not the joining:\n%s", s)
		}
		KeyInput(keys.Down)
		KeyInput('a')
		if HomeShown() {
			t.Fatal("a key other than Enter left the joining")
		}
		leave()
		if !HomeShown() || strings.Contains(screen(), lang.T(lang.JackIn)) {
			t.Fatalf("%s did not bring the menu", name)
		}
	}
	Join()
	api.DemoCall(true)
	if _, on := joinShown(); on {
		t.Error("the joining is over a call")
	}
	api.DemoCall(false)
}
