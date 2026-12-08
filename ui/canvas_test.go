package ui

import (
	"strings"
	"time"

	"github.com/svanichkin/say/cells"
)

// What a terminal is sent of the screens drawn on a clean one: the tests
// read the screen as a terminal shows it.

func ansiOf(cv *canvas) string {
	var t termOut
	data, _ := t.frame(cv.g, time.Now())
	return data
}

// homeANSI is the home screen.
func homeANSI(cols, rows int) string {
	cv := newCanvas(cols, rows)
	renderHomeScreen(cv, cols, rows)
	return ansiOf(cv)
}

// chatANSI is the call's screen ("": it does not fit).
func chatANSI(cols, rows int) string {
	cv := newCanvas(cols, rows)
	if !renderChatScreen(cv, cols, rows) {
		return ""
	}
	return ansiOf(cv)
}

// statusANSI is the status screen showing msg.
func statusANSI(cols, rows int, msg string) string {
	cv := newCanvas(cols, rows)
	renderConnectionScreen(cv, cols, rows, msg)
	return ansiOf(cv)
}

// statusGrid is the status screen showing msg, as the window is given it.
func statusGrid(cols, rows int, msg string) *cells.Grid {
	cv := newCanvas(cols, rows)
	buildStatusScreen(cv, cols, rows, msg)
	return cv.g
}

// rowText is a row's text (1-based), blanks as spaces.
func rowText(g *cells.Grid, row int) string {
	var b strings.Builder
	for c := 0; c < g.Cols; c++ {
		cell := g.Cells[(row-1)*g.Cols+c]
		if c > 0 && g.Cells[(row-1)*g.Cols+c-1].Wide {
			continue
		}
		if cell.Text == "" {
			b.WriteByte(' ')
		} else {
			b.WriteString(cell.Text)
		}
	}
	return b.String()
}

// textAt is where sub starts on the screen (1-based row and column; 0, 0:
// nowhere).
func textAt(g *cells.Grid, sub string) (row, col int) {
	for r := 1; r <= g.Rows; r++ {
		if i := strings.Index(rowText(g, r), sub); i >= 0 {
			return r, len([]rune(rowText(g, r)[:i])) + 1
		}
	}
	return 0, 0
}
