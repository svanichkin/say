package ui

import (
	"fmt"
	"strings"

	"github.com/svanichkin/say/menus"
)

// Each bit is one lit quadrant in reading order, starting at top left.
var qrBlocks = []rune(" ▘▝▀▖▌▞▛▗▚▐▜▄▙▟█")

type terminalQR struct {
	modules    [][]bool
	cols, rows int
	hint       string
	lift       int // rows needed above the selected row by neighbouring menus
}

func fitTerminalQR(tag string, cols, rows, available int) terminalQR {
	maxSide := 2 * min(available, cols-2*(termSide+homePadCols()+1))
	return sizeTerminalQR(menus.QRModules(tag, maxSide), cols, rows, available)
}

func sizeTerminalQR(modules [][]bool, cols, rows, available int) terminalQR {
	n := len(modules)
	maxWidth := cols - 2*(termSide+homePadCols()+1)
	h := (n + 1) / 2
	if n == 0 || h > available || h > maxWidth {
		hint := fmt.Sprintf("QR ≥ %d×%d", h+cols-maxWidth, h+rows-available)
		if n == 0 || len([]rune(hint)) > maxWidth {
			hint = "QR"
		}
		return terminalQR{cols: max(1, min(maxWidth, 17)), rows: 1, hint: hint}
	}
	w := n
	if w > maxWidth {
		w = h
	}
	return terminalQR{modules: modules, cols: w, rows: h}
}

// Use two vertical modules per cell, or four quadrants on narrow screens.
// Never resample the modules. The odd final row and column are padded black.
func (q terminalQR) draw(cv *canvas, row, col, width, span, top, bottom int) {
	if q.hint != "" {
		if row >= top && row <= bottom {
			homePut(cv, row, col+(width-len([]rune(q.hint)))/2, cv.g.Cols, q.hint, homeNormal())
		}
		return
	}
	n := len(q.modules)
	if n == 0 || q.cols > width || q.rows > span {
		return
	}
	style := homeBg([3]int{}).then(homeFg([3]int{255, 255, 255}))
	step := 1
	if q.cols < n {
		step = 2
	}
	for y := 0; y < n; y += 2 {
		if row+y/2 < top || row+y/2 > bottom {
			continue
		}
		var line strings.Builder
		for x := 0; x < n; x += step {
			mask := 0
			for dy := 0; dy < 2 && y+dy < n; dy++ {
				for dx := 0; dx < 2; dx++ {
					i := x + dx*(step-1)
					if i < n && q.modules[y+dy][i] {
						mask |= 1 << (dy*2 + dx)
					}
				}
			}
			line.WriteRune(qrBlocks[mask])
		}
		homePut(cv, row+y/2, col+(width-q.cols)/2, cv.g.Cols, line.String(), style)
	}
}

// Keep the QR above the highest neighbouring menu. Reserve the same space
// throughout pairing so moving the selection doesn't move the controls.
func (layout homeLayout) qrClearance(parents int, available int) int {
	above := 0
	for _, col := range layout.stack[:parents] {
		above = max(above, layout.homeSlot(col.items, col.cur))
	}
	return min(above, max(0, available-layout.termQR.rows))
}
