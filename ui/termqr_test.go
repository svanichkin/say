package ui

import (
	"slices"
	"testing"
	"time"

	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
)

// Reconstruct the modules from the final terminal cells, including padding.
func TestTerminalInvitationQR(t *testing.T) {
	startMenu(t)
	if err := api.Demo("200::1"); err != nil {
		t.Fatal(err)
	}
	if !menus.ChangeInvitation("", true) {
		t.Fatal("invitation")
	}
	m := homeModel()
	if !m.Open([]string{"invite"}, true) {
		t.Fatal("list")
	}
	old, side, border := pixelMode, termSide, termBorder
	pixelMode, termSide, termBorder = false, 4, 2
	defer func() { pixelMode, termSide, termBorder = old, side, border }()
	list := readHomeLayout(m)
	if list.next == nil {
		t.Fatal("preview")
	}
	tag := inviteTag(list.next.items)
	modules := menus.QRModules(tag, 200)
	n := len(modules)
	if n == 0 {
		t.Fatal("no matrix")
	}
	m.Enter()
	page := readHomeLayout(m)
	for _, tc := range []struct {
		layout           homeLayout
		cols, rows, step int
	}{{list, n + 90, 60, 1}, {list, 88, 50, 1}, {page, 88, 50, 1}, {page, n, 60, 2}} {
		layout := tc.layout
		rows := tc.rows
		cv := newCanvas(tc.cols, rows)
		layout.fitMedia(tc.cols, rows)
		layout.draw(cv, time.Now())
		start := -1
		for i, c := range cv.g.Cells {
			if c.Bg.R == 0 && c.Bg.G == 0 && c.Bg.B == 0 && c.Fg.R == 255 && c.Fg.G == 255 && c.Fg.B == 255 && !c.DefBg && !c.DefFg {
				start = i
				break
			}
		}
		if start < 0 {
			t.Fatalf("missing code for %d columns", tc.cols)
		}
		for y, line := range modules {
			for x, lit := range line {
				c := cv.g.Cells[start+(y/2)*tc.cols+x/tc.step]
				mask := blockMask(c.Text)
				if c.Bg.R != 0 || c.Fg.R != 255 || mask < 0 || (mask&(1<<((y%2)*2+x%tc.step)) != 0) != lit {
					t.Fatalf("cols %d: module %d,%d in %+v", tc.cols, x, y, c)
				}
			}
		}
	}
	page.fitMedia(n+10, 20)
	if page.termQR.hint == "" {
		t.Fatal("short terminal must never resample a QR")
	}
}

func blockMask(text string) int {
	if text == "" {
		return 0
	}
	return slices.Index(qrBlocks, []rune(text)[0])
}

func TestShortPairingTerminalKeepsQRHint(t *testing.T) {
	old := pixelMode
	pixelMode = false
	defer func() { pixelMode = old }()
	items := []menus.Item{{Camera: true}, {HoverQR: true, QRTag: "test"}, {Back: true}}
	layout := homeLayout{termQR: sizeTerminalQR(make([][]bool, 45), 80, 12, 1)}
	height := layout.homeSlot(items, len(items)-1) + 1
	bottom := height + 4 + 1
	cols, rows, width, first, ok := layout.pairingPlace(items, 22, 1, bottom)
	if !ok || cols != 0 || rows != 0 || width != layout.termQR.cols || first-inviteGap-1 != 2 {
		t.Fatalf("camera %dx%d, hint width %d, first row %d, placed %v", cols, rows, width, first, ok)
	}
	if _, _, _, _, ok := layout.pairingPlace(items, 22, 1, bottom-1); ok {
		t.Fatal("no space left for a hint")
	}
}

// The selected + and QR action stay aligned even when a long device list
// has to scroll. No device text or frame may enter the code's quiet zone.
func TestTerminalPairQRAboveDevices(t *testing.T) {
	old, side, border := pixelMode, termSide, termBorder
	pixelMode, termSide, termBorder = false, 4, 2
	defer func() { pixelMode, termSide, termBorder = old, side, border }()
	items := []menus.Item{
		{Key: "scan", Text: "Сканировать QR-код", Camera: true},
		{Key: "invite", Text: "Показать QR-код", HoverQR: true, QRTag: "test"},
		{Key: "enter-code", Field: &menus.Field{Placeholder: "Ввести код"}},
		{Key: "copy-code", Act: menus.ActCopy, Bottom: true}, {Back: true}, {Close: true},
	}
	for _, count := range []int{2, 32} {
		parent := homeColumn{}
		for range count {
			parent.items = append(parent.items, menus.Item{Text: "phone"})
		}
		parent.items = append(parent.items, menus.Item{Text: "Контакты Say и «Я»", Apart: true}, menus.Item{Text: "Внешность"}, menus.Item{Text: "Голос"})
		parent.cur = len(parent.items)
		parent.items = append(parent.items, menus.Item{Key: "+", Act: menus.ActAdd, Bottom: true}, menus.Item{Back: true}, menus.Item{Close: true})
		layout := homeLayout{stack: []homeColumn{parent, {items: items, cur: 1}}}
		modules := make([][]bool, 45)
		for i := range modules {
			modules[i] = make([]bool, len(modules))
		}
		layout.termQR = sizeTerminalQR(modules, 88, 50, 35)
		layout.termQR.lift = layout.qrClearance(1, 35)
		cv := newCanvas(88, 50)
		hits := layout.draw(cv, time.Now())
		plus, selected, first := 0, 0, 50
		for _, h := range hits {
			first = min(first, h.row)
			if h.level == 0 && h.item == parent.cur {
				plus = h.row
			}
			if h.level == 1 && h.item == 1 {
				selected = h.row
			}
		}
		if plus == 0 || selected != plus {
			t.Fatal("selection misaligned")
		}
		if count == 2 && first != plus-layout.homeSlot(parent.items, parent.cur) {
			t.Fatal("devices clipped")
		}
		last := 0
		for i, c := range cv.g.Cells {
			if !c.DefBg && !c.DefFg && c.Bg.R == 0 && c.Fg.R == 255 && c.Fg.G == 255 && c.Fg.B == 255 {
				last = i/88 + 1
			}
		}
		if last == 0 || first-last < 4 {
			t.Fatalf("devices=%d QR ends at %d, menu starts at %d", count, last, first)
		}
	}
}
