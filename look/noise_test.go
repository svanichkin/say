package look

import (
	"image"
	"math"
	"testing"
)

func grey(w, h int, light func(x, y int) byte) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v, o := light(x, y), img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = v, v/2, 255-v, 255
		}
	}
	return img
}

// In blue noise a picture is black and white alone, its points whole, darker
// where the picture is.
func TestNoised(t *testing.T) {
	for _, size := range [][2]int{{480, 480}, {84, 84}, {1001, 733}, {5, 3}} {
		w, h := size[0], size[1]
		out := Noised(grey(352, 288, func(x, _ int) byte { return byte(x * 255 / 351) }), w, h, 3)
		if out.Rect != image.Rect(0, 0, w, h) {
			t.Fatalf("%v: %v", size, out.Rect)
		}
		dot := NoiseDot(w, h, 3)
		var white [2]int
		for y := range h {
			for x := range w {
				p := out.Pix[out.PixOffset(x, y):][:4]
				if p[0] != p[1] || p[1] != p[2] || p[0] != 0 && p[0] != 255 || p[3] != 255 {
					t.Fatalf("%v: %v at %d, %d", size, p, x, y)
				}
				if first := out.Pix[out.PixOffset(x-x%dot, y-y%dot)]; p[0] != first {
					t.Fatalf("%v: a point not whole at %d, %d", size, x, y)
				}
				white[x*2/w] += int(p[0] / 255)
			}
		}
		if w > 10 && white[1] < 2*white[0] {
			t.Errorf("%v: white %v", size, white)
		}
	}
	if a, b := NoiseDot(480, 480, 2), NoiseDot(480, 297, 2); a != 2 || b != 2 {
		t.Errorf("points of %d in a square, of %d in a rectangle", a, b)
	}
	if d := NoiseDot(84, 84, 6); d != 1 {
		t.Errorf("a small picture: points of %d", d)
	}
}

// The thresholds are all lights alike, and no two near ones are near in it.
func TestNoiseThresholds(t *testing.T) {
	thr := noiseThresholds()
	sum, near := 0., 0.
	for i, v := range thr {
		sum += float64(v)
		x, y := i%noiseTile, i/noiseTile
		near += math.Abs(float64(v) - float64(thr[y*noiseTile+(x+1)%noiseTile]))
	}
	n := float64(len(thr))
	if m := sum / n; m < 126 || m > 128 {
		t.Errorf("mean %.1f", m)
	}
	if near/n < 95 { // white noise: 85
		t.Errorf("neighbours differ by %.1f", near/n)
	}
}

func BenchmarkNoised(b *testing.B) {
	src := grey(640, 480, func(x, y int) byte { return byte(x + y) })
	for b.Loop() {
		Noised(src, 1600, 1200, 3)
	}
}
