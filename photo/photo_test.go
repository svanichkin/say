package photo

import (
	"image"
	"image/color"
	"testing"
)

// A wide picture's middle: its sides (red) are cut, its middle (green) kept.
func TestCutKeepsTheMiddle(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 300, 100))
	for y := range 100 {
		for x := range 300 {
			c := color.RGBA{255, 0, 0, 255}
			if x >= 90 && x < 210 {
				c = color.RGBA{0, 255, 0, 255}
			}
			src.SetRGBA(x, y, c)
		}
	}
	got := cut(src, 40, 40)
	if got.Bounds() != image.Rect(0, 0, 40, 40) {
		t.Fatalf("size %v", got.Bounds())
	}
	for _, p := range []image.Point{{0, 0}, {39, 39}, {20, 20}} {
		if r, g, _, _ := got.At(p.X, p.Y).RGBA(); r > 0x1000 || g < 0xf000 {
			t.Fatalf("at %v not the middle's green", p)
		}
	}
	if cut(image.NewRGBA(image.Rectangle{}), 4, 4) != nil {
		t.Fatal("a picture of nothing")
	}
}
