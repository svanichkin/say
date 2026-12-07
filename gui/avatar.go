package gui

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"sync"

	sayfonts "github.com/svanichkin/say/fonts"
)

// Avatar is a person's picture on a row of the home screen (OSC 5582): its
// cells (the picture at their right, by the golden ratio, a gap above and
// below), the picture's key (Input.Photo; "": none), the initials shown
// without one, on a dim box of Colour, in Colour.
type Avatar struct {
	Row, Col, Cols int
	Rows           int // more than one: the picture alone, a circle in its cells (an item of its own)
	Key, Initials  string
	Colour         color.RGBA
}

// avatarMark handles OSC 5582: 1-based row and column, cells, rows, the
// picture's key, the colour (r, g, b), the initials.
func (s *Screen) avatarMark() {
	f := strings.SplitN(string(s.osc), ";", 10)
	if len(f) != 10 {
		return
	}
	var v [7]int
	for i, k := range []int{1, 2, 3, 4, 6, 7, 8} {
		n, err := strconv.Atoi(f[k])
		if err != nil {
			return
		}
		v[i] = n
	}
	a := Avatar{Row: v[0] - 1, Col: v[1] - 1, Cols: v[2], Rows: v[3], Key: f[5], Initials: f[9],
		Colour: color.RGBA{uint8(v[4]), uint8(v[5]), uint8(v[6]), 255}}
	key := [2]int{a.Row, a.Col}
	if s.avatars == nil {
		s.avatars = map[[2]int]Avatar{}
	}
	if s.avatars[key] == a {
		return
	}
	s.avatars[key] = a
	s.version++
}

// Avatars returns the pictures on the rows.
func (s *Screen) Avatars() []Avatar {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Avatar, 0, len(s.avatars))
	for _, a := range s.avatars {
		out = append(out, a)
	}
	return out
}

// avatarBox is where an avatar's picture goes in pixels, cells cw x ch from
// ox, oy.
func avatarBox(a Avatar, cw, ch, ox, oy int) image.Rectangle {
	if a.Rows > 1 { // a circle in the middle of its cells, half a row's gap above and below
		d := min(a.Cols*cw, (a.Rows-1)*ch)
		x := ox + a.Col*cw + (a.Cols*cw-d)/2
		y := oy + a.Row*ch + (a.Rows*ch-d)/2
		return image.Rect(x, y, x+d, y+d)
	}
	h := ch - 2*ch/16
	w := int(float64(h)*1.618 + 0.5)
	right := ox + (a.Col+a.Cols)*cw
	top := oy + a.Row*ch + (ch-h)/2
	return image.Rect(right-w, top, right, top+h)
}

var avatarFonts struct {
	sync.Mutex
	by map[int]*softFont // by the cells' height
}

// avatarPicture is an avatar drawn w x h, premultiplied, its corners round
// (a quarter of its height; a picture of its own, Rows: a circle): the
// picture, or the initials on a dim box (Unifont for cells ch tall, a
// circle's a third of its height; their ink centred).
func avatarPicture(in Input, a Avatar, w, h, ch int) *image.RGBA {
	r := float64(h) / 4
	if a.Rows > 1 {
		r, ch = float64(h)/2, max(ch, h/3)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var pic image.Image
	if a.Key != "" && in.Photo != nil {
		pic = in.Photo(a.Key, w, h)
	}
	dim := color.RGBA{a.Colour.R * 3 / 10, a.Colour.G * 3 / 10, a.Colour.B * 3 / 10, 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			k := roundCover(x, y, w, h, r)
			if k == 0 {
				continue
			}
			c := dim
			if pic != nil {
				pr, pg, pb, _ := pic.At(pic.Bounds().Min.X+x, pic.Bounds().Min.Y+y).RGBA()
				c = color.RGBA{uint8(pr >> 8), uint8(pg >> 8), uint8(pb >> 8), 255}
			}
			o := img.PixOffset(x, y)
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = uint8(float64(c.R)*k), uint8(float64(c.G)*k), uint8(float64(c.B)*k), uint8(255*k)
		}
	}
	if pic != nil || a.Initials == "" {
		return img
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
		return img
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
				a8 := float64(img.Pix[o+3]) / 255 // inside the round corners only
				for c, v := range []uint8{a.Colour.R, a.Colour.G, a.Colour.B} {
					img.Pix[o+c] = uint8(float64(img.Pix[o+c])*(1-m) + float64(v)*m*a8)
				}
			}
		}
		gx += cw
	}
	return img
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
func paneOf(a Avatar, panes []Pane) (Pane, bool) {
	for _, p := range panes {
		if inPane(a, p) {
			return p, true
		}
	}
	return Pane{}, false
}

// inPane reports whether the avatar's first cell is in the pane's cells.
func inPane(a Avatar, p Pane) bool {
	return a.Col >= p.Col && a.Col < p.Col+p.Cols && a.Row >= p.Row && a.Row < p.Row+p.Rows
}
