// Package paint is what a system look draws itself, the same on every
// system whose own drawing has none of it: what is behind the pages
// (ground.go), people's pictures with their shape and effects (shine.go).
// Pictures of Go's own, given to the system's drawing; each used on its
// window's thread alone.
package paint

import (
	"image"
	"image/color"
	"math"
)

// Cut clears img outside a rectangle with round corners (round of 100: half
// the shorter side), its edge smoothed.
func Cut(img *image.RGBA, round int) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	r := float64(min(w, h)) / 2 * float64(max(0, min(round, 100))) / 100
	ri := int(math.Ceil(r)) + 1 // the corners' squares: the rest is inside
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if (x >= ri && x < w-ri) || (y >= ri && y < h-ri) {
				continue
			}
			px, py := float64(x)+0.5, float64(y)+0.5
			cx := math.Max(r, math.Min(px, float64(w)-r)) // the nearest corner's middle
			cy := math.Max(r, math.Min(py, float64(h)-r))
			d := math.Hypot(px-cx, py-cy) - r // past the edge by
			if d <= -0.5 {
				continue
			}
			o := img.PixOffset(x, y)
			cover := math.Max(0, math.Min(1, 0.5-d))
			img.Pix[o+3] = byte(float64(img.Pix[o+3]) * cover)
		}
	}
}

// FlatOn is img over what behind gives for each pixel.
func FlatOn(img *image.RGBA, behind func(x, y int) color.RGBA) *image.RGBA {
	out := image.NewRGBA(img.Bounds())
	w := img.Rect.Dx()
	for i := 0; i < len(img.Pix); i += 4 {
		a, b := int(img.Pix[i+3]), color.RGBA{}
		if a < 255 {
			b = behind(i/4%w, i/4/w)
		}
		out.Pix[i] = byte((int(img.Pix[i])*a + int(b.R)*(255-a)) / 255)
		out.Pix[i+1] = byte((int(img.Pix[i+1])*a + int(b.G)*(255-a)) / 255)
		out.Pix[i+2] = byte((int(img.Pix[i+2])*a + int(b.B)*(255-a)) / 255)
		out.Pix[i+3] = 0xff
	}
	return out
}

// Over draws src (its alpha straight) on dst with its top left at x, y.
func Over(dst, src *image.RGBA, x, y int) {
	b := src.Bounds()
	for sy := 0; sy < b.Dy(); sy++ {
		for sx := 0; sx < b.Dx(); sx++ {
			dx, dy := x+sx, y+sy
			if !(image.Point{dx, dy}.In(dst.Bounds())) {
				continue
			}
			s, d := src.PixOffset(sx, sy), dst.PixOffset(dx, dy)
			a := int(src.Pix[s+3])
			for k := 0; k < 3; k++ {
				dst.Pix[d+k] = byte((int(src.Pix[s+k])*a + int(dst.Pix[d+k])*(255-a)) / 255)
			}
			dst.Pix[d+3] = 0xff
		}
	}
}

// Fill fills img with the picture rgba (fw x fh), its middle kept, each
// pixel the nearest (the snow's grain stays sharp, as the Mac's).
func Fill(img *image.RGBA, rgba []byte, fw, fh int) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	sw, sh := fw, fw*h/w
	if sh > fh {
		sw, sh = fh*w/h, fh
	}
	x0, y0 := (fw-sw)/2, (fh-sh)/2
	for y := 0; y < h; y++ {
		sy := y0 + y*sh/h
		for x := 0; x < w; x++ {
			s := (sy*fw + x0 + x*sw/w) * 4
			o := (y*w + x) * 4
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = rgba[s], rgba[s+1], rgba[s+2], 0xff
		}
	}
}

// Disc draws a disc of colour c on img, its edge smoothed.
func Disc(img *image.RGBA, cx, cy, r float64, c color.RGBA) {
	for y := max(0, int(cy-r)-1); y < min(img.Rect.Dy(), int(cy+r)+2); y++ {
		for x := max(0, int(cx-r)-1); x < min(img.Rect.Dx(), int(cx+r)+2); x++ {
			in := min(1, r+0.5-math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy))
			if in <= 0 {
				continue
			}
			was := img.RGBAAt(x, y)
			mix := func(a, b uint8) uint8 { return uint8(float64(a)*(1-in) + float64(b)*in) }
			if was.A == 0 {
				was = color.RGBA{c.R, c.G, c.B, 0}
			}
			img.SetRGBA(x, y, color.RGBA{mix(was.R, c.R), mix(was.G, c.G), mix(was.B, c.B), mix(was.A, 255)})
		}
	}
}

// Within is how much of the pixel at x, y a rectangle w x h with corners of
// radius r covers (0 to 1).
func Within(x, y, w, h int, r float64) float64 {
	px, py := float64(x)+0.5, float64(y)+0.5
	dx := px - max(r, min(px, float64(w)-r))
	dy := py - max(r, min(py, float64(h)-r))
	if dx == 0 && dy == 0 {
		return 1
	}
	return max(0, min(1, r+0.5-math.Hypot(dx, dy)))
}
