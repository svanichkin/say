package photo

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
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

// A picture its card did not give once is asked for again: the initials do
// not stay for good. Given, it is kept.
func TestNoPictureIsNotKept(t *testing.T) {
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	asked := 0
	of := func(data []byte) image.Image {
		return FromBytes("u", "t", 4, 4, func() []byte { asked++; return data })
	}
	if of(nil) != nil {
		t.Fatal("a picture of nothing")
	}
	if of(b.Bytes()) == nil || of(nil) == nil || asked != 2 {
		t.Fatalf("not kept as it should be: asked %d times", asked)
	}
}
