package gui

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"sync"

	"github.com/svanichkin/say/cells"
	sayfonts "github.com/svanichkin/say/fonts"
	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/look"
)

// avatarBox is where an avatar's picture goes in pixels, cells cw x ch from
// ox, oy.
func avatarBox(a cells.Avatar, cw, ch, ox, oy int) image.Rectangle {
	if a.PaneQR {
		// Match hud.ContentFrameOf, including half a row on either side.
		x, y := ox+a.Col*cw, oy+a.Row*ch-ch/2
		return image.Rect(x, y, x+a.Cols*cw, y+(a.Rows+1)*ch)
	}
	if a.Rows > 1 { // in the middle of its cells, half a row's gap above and below
		w := min(float64(a.Cols*cw), float64((a.Rows-1)*ch)*a.Ratio)
		pw, ph := int(w), int(w/a.Ratio)
		x := ox + a.Col*cw + (a.Cols*cw-pw)/2
		y := oy + a.Row*ch + (a.Rows*ch-ph)/2
		return image.Rect(x, y, x+pw, y+ph)
	}
	h := ch - 2*ch/16
	w := int(float64(h)*a.Ratio + 0.5)
	right := ox + (a.Col+a.Cols)*cw
	top := oy + a.Row*ch + (ch-h)/2
	return image.Rect(right-w, top, right, top+h)
}

var avatarFonts struct {
	sync.Mutex
	by map[int]*softFont // by the cells' height
}

// avatarPicture is an avatar drawn w x h, premultiplied, its corners round
// as a says: the picture, or the initials on a dim box (Unifont for cells ch
// tall, a picture's of its own a third of its height; their ink centred).
func avatarPicture(in Input, a cells.Avatar, w, h, ch int) *image.RGBA {
	r := hud.Radius(float64(w), float64(h), a.Round)
	if a.Rows > 1 {
		ch = max(ch, h/3)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if a.PaneQR {
		// Invert only the classic pane copy. Native screens share the source.
		draw.Draw(img, img.Rect, image.Black, image.Point{}, draw.Src)
		side := min(w, h)
		if in.Photo != nil {
			if qr := in.Photo(a.Key, side, side); qr != nil {
				at := image.Pt((w-side)/2, (h-side)/2)
				square := image.Rect(0, 0, side, side).Add(at)
				draw.Draw(img, square, qr, qr.Bounds().Min, draw.Src)
				for y := square.Min.Y; y < square.Max.Y; y++ {
					i := img.PixOffset(square.Min.X, y)
					row := img.Pix[i : i+4*side]
					for x := 0; x < len(row); x += 4 {
						v := 255 - row[x]
						row[x], row[x+1], row[x+2] = v, v, v
					}
				}
			}
		}
		return img
	}
	var pic image.Image
	if a.Key != "" && in.Photo != nil {
		pic = in.Photo(a.Key, w, h)
	}
	dim := color.RGBA{a.Colour.R * 3 / 10, a.Colour.G * 3 / 10, a.Colour.B * 3 / 10, 255}
	if pic != nil {
		draw.Draw(img, img.Rect, pic, pic.Bounds().Min, draw.Src)
	} else {
		draw.Draw(img, img.Rect, image.NewUniform(dim), image.Point{}, draw.Src)
		writeInitials(img, a, ch)
	}
	if a.Shine.Noise > 0 {
		img = look.Noised(img, w, h, a.Shine.Noise)
	}
	if by := a.Shine.By(w); by > 0 {
		look.Split(img.Pix, w, h, by, a.Shine.SplitHue)
	}
	for y := 0; y < h; y++ { // cut to its shape
		for x := 0; x < w; x++ {
			k := roundCover(x, y, w, h, r) * a.Edge.Alpha(float64(x)+.5, float64(y)+.5, float64(w), float64(h), a.Round)
			o := img.PixOffset(x, y)
			for i := range 3 {
				img.Pix[o+i] = uint8(float64(img.Pix[o+i]) * k)
			}
			img.Pix[o+3] = uint8(255 * k)
		}
	}
	return img
}

// writeInitials writes the avatar's initials in the middle of img (opaque),
// cells ch tall.
func writeInitials(img *image.RGBA, a cells.Avatar, ch int) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if a.Initials == "" {
		return
	}
	avatarFonts.Lock()
	if avatarFonts.by == nil {
		avatarFonts.by = map[int]*softFont{}
	}
	f := avatarFonts.by[ch]
	if f == nil {
		f, _ = newSoftFont(ch, sayfonts.Unifont, sayfonts.UnifontUpper)
		avatarFonts.by[ch] = f
	}
	avatarFonts.Unlock()
	if f == nil {
		return
	}
	var gs []*softGlyph
	cw := ch / 2
	for _, r := range a.Initials {
		g := f.glyph(string(r))
		if g == nil || (len(gs)+1)*cw > w {
			break
		}
		gs = append(gs, g)
	}
	top, bottom := ch, 0 // their ink, centred
	for _, g := range gs {
		b := g.mask.Bounds()
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				if g.mask.Pix[y*g.mask.Stride+x] != 0 {
					top, bottom = min(top, g.at.Y+y), max(bottom, g.at.Y+y+1)
					break
				}
			}
		}
	}
	gy := (h-(bottom-top))/2 - top
	gx := (w - len(gs)*cw) / 2
	for _, g := range gs {
		b := g.mask.Bounds()
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				m := float64(g.mask.Pix[y*g.mask.Stride+x]) / 255
				px, py := gx+g.at.X+x, gy+g.at.Y+y
				if m == 0 || !(image.Point{px, py}.In(img.Bounds())) {
					continue
				}
				o := img.PixOffset(px, py)
				for c, v := range []uint8{a.Colour.R, a.Colour.G, a.Colour.B} {
					img.Pix[o+c] = uint8(float64(img.Pix[o+c])*(1-m) + float64(v)*m)
				}
			}
		}
		gx += cw
	}
}

// roundCover is how much of pixel x, y of a w x h box with corners of
// radius r is inside it (0..1), sampled 4x4.
func roundCover(x, y, w, h int, r float64) float64 {
	in := 0
	for sy := 0; sy < 4; sy++ {
		for sx := 0; sx < 4; sx++ {
			px, py := float64(x)+(float64(sx)+.5)/4, float64(y)+(float64(sy)+.5)/4
			cx := math.Max(r, math.Min(float64(w)-r, px))
			cy := math.Max(r, math.Min(float64(h)-r, py))
			if (px-cx)*(px-cx)+(py-cy)*(py-cy) <= r*r {
				in++
			}
		}
	}
	return float64(in) / 16
}

// paneOf is the pane whose cells the avatar's first cell is in (false:
// none): its frame's inner line cuts the avatar, as it cuts video.
func paneOf(a cells.Avatar, panes []cells.Pane) (cells.Pane, bool) {
	for _, p := range panes {
		if inPane(a, p) {
			return p, true
		}
	}
	return cells.Pane{}, false
}

// inPane reports whether the avatar's first cell is in the pane's cells.
func inPane(a cells.Avatar, p cells.Pane) bool {
	return a.Col >= p.Col && a.Col < p.Col+p.Cols && a.Row >= p.Row && a.Row < p.Row+p.Rows
}
