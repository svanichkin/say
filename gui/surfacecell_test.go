package gui

import "testing"

// A phone's cell is the Mac's, smaller only where 40 columns would not fit.
func TestSurfaceCell(t *testing.T) {
	for name, c := range map[string]struct {
		scale     float64
		width, ch int
	}{
		"iPhone 15 Pro Max": {3, 1290, 48},
		"iPhone mini":       {3, 1125, 48},
		"iPhone SE":         {2, 750, 32},
		"iPad Pro":          {2, 2048, 32},
	} {
		if n := surfaceCell(c.scale, c.width); n*glyphH != c.ch || c.width/(n*glyphW) < minCols {
			t.Errorf("%s: rows of %d px, %d columns; want %d", name, n*glyphH, c.width/(n*glyphW), c.ch)
		}
	}
}
