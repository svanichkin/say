package ui_test

import (
	"bytes"
	"testing"

	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/internal/uitest"
	"github.com/svanichkin/say/ui"
)

func TestTerminalFixtures(t *testing.T) {
	uitest.Run(t, []string{"ansi", "kitty"}, func(t *testing.T, mode string, record func(string, []byte)) {
		ui.FixtureTerminal(mode == "kitty")
		uitest.Walk(t, 100, 32, func(name string, g *cells.Grid) {
			grid, stream := ui.FixtureOutput(t, g)
			if name == "chat" && !bytes.Contains(stream, []byte("界")) {
				t.Fatal("chat not visible")
			}
			record(name+".grid", grid)
			record(name+".stream", stream)
		})
	})
}
