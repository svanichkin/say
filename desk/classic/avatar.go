package classic

import (
	"image"
	"image/color"
	"math"

	"github.com/svanichkin/say/api"
)

// avatarCells is what an avatar takes after an item's text: a blank cell
// and its picture, three cells at most: the row's height less a gap above
// and below (avatarGap of a cell's 16 pixels) by the golden ratio.
const (
	avatarCells = 4
	avatarGap   = 1
)

// avatarSize is an avatar's width and height in a row ch tall.
func avatarSize(ch int) (w, h int) {
	h = ch - 2*avatarGap*ch/16
	return int(float64(h)*api.Golden + 0.5), h
}

// photoOf is an avatar's picture (a test's own).
var photoOf = api.PhotoImage

// avatarOn draws a person's picture in the row at y, its right side at
// right (avatarSize: its corners round, a quarter of its height), inside
// mask; without one their initials, fg on a dim box of tint.
func avatarOn(img *image.RGBA, mask *image.Alpha, f *face, a *api.Avatar, right, y, cw, ch int, fg, tint [3]int) {
	aw, ah := avatarSize(ch)
	y += (ch - ah) / 2
	portraitOn(img, mask, f, a, image.Rect(right-aw, y, right, y+ah), float64(ah)/4, cw, ch, fg, tint)
}

// pictureOn draws a person's picture as an item of its own (api.Item's
// Picture): a circle filling box (a square), the initials without one in
// letters a third of its height, the font made larger (scale: the menu's).
func pictureOn(img *image.RGBA, mask *image.Alpha, a *api.Avatar, box image.Rectangle, scale int, fg, tint [3]int) {
	s := max(scale, box.Dy()/(16*3))
	portraitOn(img, mask, faceAt(s), a, box, float64(box.Dy())/2, 8*s, 16*s, fg, tint)
}

// portraitOn draws a person's picture in box, its corners of radius r
// (half its side: a circle), inside mask; without one their initials, fg in
// f (cells cw x ch) on a dim box of tint.
func portraitOn(img *image.RGBA, mask *image.Alpha, f *face, a *api.Avatar, box image.Rectangle, r float64, cw, ch int, fg, tint [3]int) {
	x, y, aw, ah := box.Min.X, box.Min.Y, box.Dx(), box.Dy()
	pic := photoOf(a, aw, ah)
	dim := color.RGBA{uint8(tint[0] * 3 / 10), uint8(tint[1] * 3 / 10), uint8(tint[2] * 3 / 10), 255}
	for j := 0; j < ah; j++ {
		for i := 0; i < aw; i++ {
			px, py := x+i, y+j
			if !(image.Point{px, py}.In(img.Bounds())) {
				continue
			}
			k := roundCover(i, j, aw, ah, r) * float64(mask.Pix[py*mask.Stride+px])
			if k < 1 {
				continue
			}
			c := dim
			if pic != nil {
				pr, pg, pb, _ := pic.At(pic.Bounds().Min.X+i, pic.Bounds().Min.Y+j).RGBA()
				c = color.RGBA{uint8(pr >> 8), uint8(pg >> 8), uint8(pb >> 8), 255}
			}
			blend(img, px, py, c, uint8(k))
		}
	}
	if pic != nil || a.Initials == "" {
		return
	}
	// The initials in the box's middle (the font's row there): as many as
	// fit in it.
	var gs []*glyph
	n := 0
	for _, r := range a.Initials {
		g := f.glyph(r)
		if g == nil || (n+g.cells)*cw > aw {
			break
		}
		gs, n = append(gs, g), n+g.cells
	}
	// Their ink centred in the box (a cell's letters sit low in it).
	top, bottom := ch, 0
	for _, g := range gs {
		if g.mask == nil {
			continue
		}
		b := g.mask.Bounds()
		for j := 0; j < b.Dy(); j++ {
			for i := 0; i < b.Dx(); i++ {
				if g.mask.Pix[j*g.mask.Stride+i] != 0 {
					top, bottom = min(top, g.at.Y+j), max(bottom, g.at.Y+j+1)
					break
				}
			}
		}
	}
	gy := y + (ah-(bottom-top))/2 - top
	gx := x + (aw-n*cw)/2
	for _, g := range gs {
		if g.mask != nil {
			glyphOn(img, mask, g, gx, gy, fg)
		}
		gx += g.cells * cw
	}
}

// roundCover is how much of pixel i, j of a w x h box with corners of
// radius r is inside it (0..1), sampled 4x4.
func roundCover(i, j, w, h int, r float64) float64 {
	bw, bh := float64(w), float64(h)
	in := 0
	for sy := 0; sy < 4; sy++ {
		for sx := 0; sx < 4; sx++ {
			px, py := float64(i)+(float64(sx)+.5)/4, float64(j)+(float64(sy)+.5)/4
			cx := math.Max(r, math.Min(bw-r, px))
			cy := math.Max(r, math.Min(bh-r, py))
			if (px-cx)*(px-cx)+(py-cy)*(py-cy) <= r*r {
				in++
			}
		}
	}
	return float64(in) / 16
}
