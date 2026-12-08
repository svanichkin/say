package ui

import (
	"testing"

	"github.com/svanichkin/saycore/api"
)

// The camera's picture over a column: as wide as the column's frame, in
// the camera's shape; smaller where the screen is short, none where even
// that does not fit; the middle row moved down for both to stand centred.
func TestHomeCamPlace(t *testing.T) {
	items := []api.Item{{Text: "a"}, {Text: "b"}, {Text: "c"}, {Back: true}, {Text: "x"}}
	cols, rows, mid, ok := homeCamPlace(items, 0, 24, 2, 45, float64(homeCamW)/homeCamH)
	if !ok || cols != 24+2*homePadCols() || rows != (cols*homeCamH+homeCamW)/(2*homeCamW) {
		t.Fatalf("the picture: %d×%d %v", cols, rows, ok)
	}
	if mid <= (2+45)/2 {
		t.Fatalf("the middle row not moved down: %d", mid)
	}
	first := mid - homeSlot(items, 0)
	last := first + homeSlot(items, len(items)-1)
	if picTop, colBottom := first-3-rows-1, last+1; picTop < 2 || colBottom > 45 || (picTop-2)-(45-colBottom) > 1 || (45-colBottom)-(picTop-2) > 1 {
		t.Fatalf("not centred: from %d to %d", picTop, colBottom)
	}
	short, srows, _, ok := homeCamPlace(items, 0, 24, 2, 18, float64(homeCamW)/homeCamH)
	if !ok || srows >= rows || short >= cols {
		t.Fatalf("on a short screen: %d×%d %v", short, srows, ok)
	}
	if _, _, _, ok := homeCamPlace(items, 0, 24, 2, 14, float64(homeCamW)/homeCamH); ok {
		t.Fatal("a picture with no room for it")
	}
}
