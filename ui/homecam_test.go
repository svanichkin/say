package ui

import (
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
	"testing"
	"time"
)

// The camera's picture over a column: as wide as the column's frame, in
// the camera's shape; smaller where the screen is short, none where even
// that does not fit; the middle row moved down for both to stand centred.
func TestHomeCamPlace(t *testing.T) {
	var layout homeLayout
	items := []menus.Item{{Text: "a"}, {Text: "b"}, {Text: "c"}, {Back: true}, {Text: "x"}}
	cols, rows, under, mid, ok := layout.homeCamPlace(items, 0, 24, 2, 45, float64(homeCamW)/homeCamH)
	if !ok || cols != 24+2*homePadCols() || rows != (cols*homeCamH+homeCamW)/(2*homeCamW) || under != (cols/2-rows)/2 {
		t.Fatalf("the picture: %d×%d %v", cols, rows, ok)
	}
	if mid <= (2+45)/2 {
		t.Fatalf("the middle row not moved down: %d", mid)
	}
	first := mid - layout.homeSlot(items, 0)
	last := first + layout.homeSlot(items, len(items)-1)
	if picTop, colBottom := first-3-cols/2-1, last+1; picTop < 2 || colBottom > 45 || (picTop-2)-(45-colBottom) > 1 || (45-colBottom)-(picTop-2) > 1 {
		t.Fatalf("not centred: from %d to %d", picTop, colBottom)
	}
	for _, ratio := range []float64{1, look.Golden, 1 / look.Golden} { // another shape: in the same place, the column where it was
		c, r, _, m, ok := layout.homeCamPlace(items, 0, 24, 2, 45, ratio)
		if !ok || m != mid || c > cols || r > cols/2 {
			t.Fatalf("of %.2f: %d×%d, the middle row %d, not %d", ratio, c, r, m, mid)
		}
	}
	short, srows, _, _, ok := layout.homeCamPlace(items, 0, 24, 2, 18, float64(homeCamW)/homeCamH)
	if !ok || srows >= rows || short >= cols {
		t.Fatalf("on a short screen: %d×%d %v", short, srows, ok)
	}
	if _, _, _, _, ok := layout.homeCamPlace(items, 0, 24, 2, 14, float64(homeCamW)/homeCamH); ok {
		t.Fatal("a picture with no room for it")
	}
}

func TestScannerWithoutHint(t *testing.T) {
	old, side, border := pixelMode, termSide, termBorder
	pixelMode, termSide, termBorder = true, 4, 2
	defer func() { pixelMode, termSide, termBorder = old, side, border }()
	items := []menus.Item{
		{Key: "scan", Text: "Сканировать QR-код", Camera: true, Whole: true},
		{Key: "invite", Text: "Показать QR-код", Hovers: true, HoverQR: true, QRTag: "mock"},
		{Key: "enter-code", Field: &menus.Field{Placeholder: "Ввести код"}},
		{Key: "copy-code", Act: menus.ActCopy, Bottom: true, Does: true},
		{Back: true}, {Close: true},
	}
	if !model.Acts(items[0]) || model.OpensFurther(items[0]) || !model.Acts(items[1]) || model.OpensFurther(items[1]) {
		t.Fatal("scanner must be selectable without an arrow")
	}
	defer stopHomePreview()
	parent := homeColumn{items: []menus.Item{{Text: "phone"}, {Key: "+", Act: menus.ActAdd, Bottom: true}, {Back: true}, {Close: true}}, cur: 1}
	for i := range items {
		layout := homeLayout{stack: []homeColumn{parent, {items: items, cur: i}}}
		hits := layout.draw(newCanvas(120, 40), time.Now())
		var plus, selected int
		for _, hit := range hits {
			if hit.level == 0 && hit.item == parent.cur {
				plus = hit.row
			}
			if hit.level == 1 && hit.item == i {
				selected = hit.row
			}
		}
		if plus == 0 || plus != selected {
			t.Fatalf("pairing item %d: parent row %d, selected row %d", i, plus, selected)
		}
	}
	for _, size := range [][2]int{{100, 40}, {40, 18}} {
		layout := homeLayout{stack: []homeColumn{{items: items}}}
		layout.fitMedia(size[0], size[1])
		cv := newCanvas(size[0], size[1])
		hits := layout.draw(cv, time.Now())
		if len(cv.g.Panes) != 2 || len(hits) != len(items) {
			t.Fatalf("scanner at %v: %d panes, %d hits", size, len(cv.g.Panes), len(hits))
		}
		camera, menu := cv.g.Panes[0], cv.g.Panes[1]
		if menu.Divider != 4 || homeText(items[3]) != model.Copy {
			t.Fatal("copy must be the first footer icon")
		}
		if camera.Row < termBorder || camera.Rows < 4 || camera.Row+camera.Rows >= menu.Row || menu.Row+menu.Rows > size[1]-termBorder {
			t.Fatalf("camera %+v above menu %+v", camera, menu)
		}
		for i := 1; i < len(items); i++ {
			layout.stack[0].cur = i
			cv = newCanvas(size[0], size[1])
			away := layout.draw(cv, time.Now())
			if i == 1 {
				if len(cv.g.Avatars()) != 1 || len(cv.g.Panes) != 2 || cv.g.Panes[1].Row != menu.Row {
					t.Fatal("expected QR above the same menu")
				}
				qr := cv.g.Avatars()[0]
				frame := cv.g.Panes[0]
				if !qr.PaneQR || qr.Col != frame.Col || qr.Row != frame.Row || qr.Rows != frame.Rows || qr.Cols != frame.Cols {
					t.Fatal("QR should fill its pane")
				}
				if qr.Ratio != 1 || qr.Row < termBorder || qr.Row+qr.Rows >= menu.Row || qr.Cols < 5 {
					t.Fatalf("bad QR %+v", qr)
				}
			} else if len(cv.g.Panes) != 1 || len(cv.g.Avatars()) != 0 {
				t.Fatal("preview still visible")
			}
			if len(away) != len(hits) || hits[0] != away[0] || hits[i] != away[i] {
				t.Fatalf("unstable scanner on row %d at %v", i, size)
			}
		}
	}
}
