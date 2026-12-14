package ui

import (
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
	"testing"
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
