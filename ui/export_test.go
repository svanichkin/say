package ui

import (
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/svanichkin/say/cells"
)

func FixtureTerminal(graphics bool) {
	SetColorMode("truecolor")
	setTermHUD(true)
	setGraphics(graphics)
}

// FixtureOutput captures a clean terminal after asynchronous layers settle.
// Keep cursor/colour decoding independent of the source grid.
func FixtureOutput(t *testing.T, g *cells.Grid) ([]byte, []byte) {
	t.Helper()
	var out termOut
	data, _ := out.frame(g)
	v := newVterm(g.Cols, g.Rows)
	v.apply(data)
	var grid strings.Builder
	for i, c := range v.cells {
		fmt.Fprintf(&grid, "%U %v %v\n", c.r, c.fg, c.bg)
		if c.r == '界' && (i+2 >= len(v.cells) || v.cells[i+2].r != '!') {
			t.Fatal("wide chat character lost its second cell")
		}
	}
	if gfxHUD {
		gfxOutput(g.Cols, g.Rows, true)
		synctest.Wait()
		images := gfxOutput(g.Cols, g.Rows, true)
		if !strings.Contains(images, "\x1b_G") {
			t.Fatal("graphics missing")
		}
		data += images
	}
	return []byte(grid.String()), []byte(data)
}
