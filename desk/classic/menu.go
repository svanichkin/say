// Package classic is the desk's classic skin: Say's own look (the HUD's
// frames, Unifont, the glow), drawn by the CPU from a window's model
// (desk/model). Its rules are the window's (CLAUDE.md, Интерфейс); its code
// is its own, the old window's untouched.
package classic

import (
	"hash/fnv"
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"strings"
	"time"

	"golang.org/x/image/vector"

	"github.com/svanichkin/say/api"
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/hud"
)

// MenuPicture is the menu drawn: its image (premultiplied, transparent but
// for the menu and its glow), where its items are (Items[i]: the rows of
// the column's item i), when to draw it again for what changes by itself
// (a field's cursor blinking; 0: nothing), and its frame's outline, cell
// width and glints' colour (the glints run on it: Glints).
type MenuPicture struct {
	Image   *image.RGBA
	Items   []image.Rectangle
	Again   time.Duration
	Outline []hud.Pt
	Cell    float64
	Glint   [3]int
	Light   []byte // the glow added to each pixel (red, green, blue): over a glint too
}

// Paddings and timings: a cell seen each side of the items, the cursor's blink
// (the chat's), text on a plate lighter than this luma black.
const (
	camW, camH = 352, 288 // our video's shape over a column (the camera's, as the window's)
	padCols    = 2        // a cell seen between the frame's line and the text (the line takes one)
	cursorTime = 530 * time.Millisecond
	lightPlate = 135000
)

var (
	normal = [3]int{215, 215, 215}
	// launchSalt shuffles the frames' styles for each launch, as the
	// window's.
	launchSalt = rand.Uint64()
	cursorFrom = time.Now()
)

// Layout is how a column is laid out: Scale device pixels a Unifont
// pixel; Wide, the picture's width (0: as its items; else the frame that
// wide, the items centred, longer ones cut); Tall, the most it may take
// down (0: any): the items above the line scrolled in it then, the chosen
// one seen, where to kept in Scroll (nil: from the top every time).
type Layout struct {
	Scale, Wide, Tall int
	Scroll            *Scroll
}

// Scroll is where a column too tall is scrolled: its first item shown.
type Scroll struct {
	Top int
	key string // the column (its path)
}

// DrawMenu draws the column on top of m, one column alone, as lay says:
// the frame stays, the cursor moves in it.
func DrawMenu(m *model.Menu, lay Layout, now time.Time) MenuPicture {
	scale, wide := max(1, lay.Scale), lay.Wide
	f := faceAt(scale)
	cw, ch := 8*scale, 16*scale
	frame, brick, green, red, closeC := api.MenuColours()

	cols := m.Columns()
	top := len(cols) - 1
	col := cols[top]
	n := len(col.Items)
	if n == 0 {
		return MenuPicture{Image: image.NewRGBA(image.Rect(0, 0, 1, 1))}
	}
	cur := min(max(col.Cur, 0), n-1)
	if k := strings.Join(append(append([]string{}, col.Keys...), col.Items[cur].Key), "\x00"); k != marqueeOn {
		marqueeOn, marqueeFrom = k, now // another item chosen: it runs from its start
	}

	// A column of choices (ticks, switches): its items from the left.
	choices := false
	for _, it := range col.Items {
		choices = choices || it.Tick || it.Mark != ""
	}
	// What each item reads, and the column's width.
	lines := make([]line, n)
	width := 0
	for i, it := range col.Items {
		text, gone := m.Shown(top, it)
		mark := model.Mark(it)
		l := line{text: text, gone: gone}
		if i == cur && it.Field != nil {
			l.text = m.Typed(it)
			if (now.Sub(cursorFrom)/cursorTime)%2 == 0 {
				l.text += "█"
			} else {
				l.text += " "
			}
		} else if mark != "" && !it.Back && !it.Close {
			l.text, l.marked = mark+" "+text, true
		}
		if it.Icon != "" {
			l.icon = iconCells
		}
		if model.OpensFurther(it) {
			l.arrow = arrowCells
		}
		if it.Avatar != nil && !(i == cur && it.Field != nil) {
			l.avatar = avatarCells
			if !l.marked {
				l.avatar += 2 // the names in line: where a mark and its space would be
			}
		}
		lines[i] = l
		w := f.width(l.text) + l.avatar + l.icon + l.arrow
		if choices && model.Chosen(it) && !l.marked {
			w += 2 // where a tick would be
		}
		if it.Field != nil {
			w = max(w, f.width(text)+1)
		}
		width = max(width, w)
	}

	// The frame: content's (half a row out of the items), its line above
	// +, < and x; over it, while the column wants it, our video in a frame
	// of its own (our colour), as wide as the column's inside, in the
	// camera's shape, a blank row between (as the window's); the picture
	// their box and the glow round it.
	rect := hud.Rect{Cols: width + 2*padCols, Rows: n}
	seed := frameSeed(col.Keys)
	st := hud.StyleOf(seed, false)
	pw, ph, prgba, want, _ := pictureOf(m)
	var video hud.Rect
	vseed := frameSeed([]string{"\x00self"})
	vst := hud.StyleOf(vseed, false)
	g0 := hud.Grid{CW: cw, CH: ch}
	boxOf := func() image.Rectangle { // the frames' box, the video over the column
		if !want {
			return frameBox(hud.ContentFrameOf(g0, rect, false, "", st))
		}
		video = hud.Rect{Cols: rect.Cols, Rows: max(4, (rect.Cols*camH+camW)/(2*camW))}
		rect.Row = video.Rows + 3
		return frameBox(hud.ContentFrameOf(g0, rect, false, "", st)).Union(frameBox(hud.FrameOf(g0, video, false, "", vst)))
	}
	box := boxOf()
	reach := (3*hud.GlowRadius + 2) * 2
	if extra := box.Dx() + 2*reach - rect.Cols*cw; wide > 0 {
		rect.Cols = max(2*padCols+4, (wide-extra)/cw) // as wide as asked: longer items cut (fit)
		box = boxOf()
	}
	// The items shown: all, or, too tall for its room, those above the
	// line from Scroll's on (the chosen one among them) and those under it.
	shown := make([]int, n)
	for i := range shown {
		shown[i] = i
	}
	sep := model.NavFrom(col.Items)
	if sep < 0 {
		sep = n
	}
	if extra := box.Dy() + 2*reach - n*ch; lay.Tall > 0 && (lay.Tall-extra)/ch < n {
		k := max(1, min(sep, (lay.Tall-extra)/ch-(n-sep)))
		key, first := strings.Join(col.Keys, "\x00"), 0
		if lay.Scroll != nil && lay.Scroll.key == key {
			first = lay.Scroll.Top
		}
		if cur < sep {
			first = max(min(first, cur), cur-k+1)
		}
		first = max(0, min(first, sep-k))
		if lay.Scroll != nil {
			lay.Scroll.Top, lay.Scroll.key = first, key
		}
		shown = shown[:0]
		for i := first; i < first+k; i++ {
			shown = append(shown, i)
		}
		for i := sep; i < n; i++ {
			shown = append(shown, i)
		}
		rect.Rows = len(shown)
		box = boxOf()
	}
	gr := hud.Grid{CW: cw, CH: ch, OX: reach - box.Min.X, OY: reach - box.Min.Y}
	w, h := box.Dx()+2*reach, box.Dy()+2*reach
	fr := hud.ContentFrameOf(gr, rect, false, "", st)

	img := image.NewRGBA(image.Rect(0, 0, w, h))
	outer := polyMask(fr.Outer, w, h)
	inner := polyMask(fr.Inner, w, h)
	bg := color.RGBA{hud.Background.R, hud.Background.G, hud.Background.B, 255}
	paint(img, outer, img.Bounds(), func(int, int) color.RGBA { return bg })
	// The dots behind the text, as the window's text panes.
	step, rowStep, dot := max(4, cw), max(4, cw)/2, max(1, (cw+4)/8)
	dots := color.RGBA{75, 75, 75, 255}
	paint(img, inner, img.Bounds(), func(x, y int) color.RGBA {
		if y%rowStep < dot && (x+(y/rowStep)%2*(step/2))%step < dot {
			return dots
		}
		return bg
	})
	panes := []hud.Pane{}
	if want {
		vf := hud.FrameOf(gr, video, false, "", vst)
		paint(img, polyMask(vf.Outer, w, h), img.Bounds(), func(int, int) color.RGBA { return bg })
		vr := image.Rect(gr.OX, gr.OY, gr.OX+video.Cols*cw, gr.OY+video.Rows*ch)
		if prgba != nil {
			drawVideo(img, polyMask(vf.Inner, w, h), vr, pw, ph, prgba)
		}
		panes = append(panes, hud.Pane{Rect: video, Seed: vseed, Colour: rgba(api.SelfColour())})
	}

	glow := newGlowLayer(w, h)
	rowY := func(i int) int { return gr.OY + (rect.Row+i)*ch }
	left := gr.OX
	pic := MenuPicture{Items: make([]image.Rectangle, n)}
	for j, i := range shown {
		it := col.Items[i]
		y := rowY(j)
		pic.Items[i] = image.Rect(left, y, left+rect.Cols*cw, y+ch)
		l := lines[i]
		chosen := i == cur
		var fg [3]int
		if chosen {
			plate := plateOf(it, l.text, brick, green, red, closeC)
			paint(img, inner, pic.Items[i], func(int, int) color.RGBA { return rgba(plate) })
			fg = [3]int{255, 255, 255}
			if luma(plate) > lightPlate {
				fg = [3]int{}
			}
		} else {
			fg = brick
		}
		if l.gone {
			continue // blinking: gone this moment
		}
		if room := rect.Cols - 2*padCols - l.avatar - l.icon - l.arrow; f.width(l.text) > room {
			var again time.Duration
			l.text, again = fit(f, l.text, room, chosen, it.Field != nil, now)
			if again > 0 && (pic.Again == 0 || again < pic.Again) {
				pic.Again = again
			}
		}
		x := left + (rect.Cols-f.width(l.text))*cw/2 // in the middle to the pixel (a wide character among narrow ones: 🗑 over < and x)
		if l.icon > 0 {                              // the text from the left, its icon at the right
			x = left + padCols*cw
			ic := fg
			if !chosen {
				ic = runeColour(it, l, 1, fg, green, red, closeC)
			}
			iconOn(img, inner, f, it.Icon, left+(rect.Cols-padCols)*cw, y, cw, ic)
		}
		end := left + (rect.Cols-padCols)*cw // the row's right: an arrow, then a picture before it
		if l.arrow > 0 {                     // the text from the left (the mark first), the > at the right
			x = left + padCols*cw
			ac := fg
			if !chosen {
				ac = runeColour(it, l, 1, fg, green, red, closeC)
			}
			if g := f.glyph('>'); g != nil && g.mask != nil {
				glyphOn(img, inner, g, end-cw, y, ac)
			}
			end -= l.arrow * cw
		}
		if choices && model.Chosen(it) && l.avatar == 0 { // a choice: from the left, the names in line under the ticks
			x = left + padCols*cw
			if !l.marked {
				x += 2 * cw
			}
		}
		if l.avatar > 0 { // across the row: the mark and the name from the left, the picture at the right
			x = left + (padCols+l.avatar-avatarCells)*cw
			avatarOn(img, inner, f, it.Avatar, end, y, cw, ch, fg, brick)
		}
		for k, r := range []rune(l.text) {
			c := fg
			if !chosen {
				c = runeColour(it, l, k, fg, green, red, closeC)
			}
			g := f.glyph(r)
			if g == nil {
				x += cw
				continue
			}
			if g.mask != nil {
				glyphOn(img, inner, g, x, y, c)
				if r >= '0' && r <= '9' { // digits bold, as the window's
					glyphOn(img, inner, g, x+scale, y, c)
				}
				if c == brick || c == frame {
					glow.glyph(g, x, y, c)
				}
			}
			x += g.cells * cw
		}
		if chosen && it.Field != nil {
			pic.Again = cursorTime - now.Sub(cursorFrom)%cursorTime
		}
	}

	// The frame over it all, its glow and the text's added as light: over
	// the transparent round it they fade away.
	divider := 0
	for j, i := range shown {
		if i == sep && sep > 0 {
			divider = j + 1
		}
	}
	panes = append(panes, hud.Pane{Rect: rect, Seed: seed, Colour: rgba(frame), Divider: divider, Content: true})
	frameImg, light := hud.RenderLight(hud.Scene{Panes: panes}, gr, w, h, hud.WindowGlow)
	over(img, frameImg)
	// A block set apart from those before it: a dashed line between them,
	// across the inside, the frame's colour.
	for j, i := range shown {
		if j == 0 || i == sep || !col.Items[i].Apart {
			continue
		}
		dashOn(img, inner, left+cw/2, left+rect.Cols*cw-cw/2, rowY(j), max(1, scale), cw, rgba(frame))
	}
	glow.blur()
	pic.Light = make([]byte, w*h*3)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			o := y*w + x
			add := glow.at(x, y)
			p := img.Pix[o*4 : o*4+4]
			peak := p[3]
			for c := 0; c < 3; c++ {
				l := min(255, int(light[o*3+c])+int(add[c]*hud.WindowGlow*255+0.5))
				pic.Light[o*3+c] = byte(l)
				v := min(255, int(p[c])+l)
				p[c] = byte(v)
				peak = max(peak, byte(v))
			}
			p[3] = peak
		}
	}
	pic.Image, pic.Outline, pic.Cell, pic.Glint = img, fr.Outer, float64(cw), brick
	return pic
}

// pictureOf is our video over the column (m.Picture; a test's own frame).
var pictureOf = func(m *model.Menu) (w, h int, rgba []byte, want, ok bool) { return m.Picture() }

// line is what an item reads: gone, blinking; marked, its mark leads it.
type line struct {
	text   string
	gone   bool
	marked bool
	// avatar: the cells a person's picture takes at the row's right (0:
	// none); the text then begins at its left. icon: a call's icon's;
	// arrow: the > of one that opens further (as < goes back).
	avatar, icon, arrow int
}

// plateOf is the chosen item's plate: its mark's colour where it has one
// (orange: x; red: −, one offline; green: +, ✓, one online; a mark's
// own), else its text's (brick).
func plateOf(it api.Item, text string, brick, green, red, close [3]int) [3]int {
	switch {
	case it.Close:
		return close
	case it.Danger, it.Offline:
		return red
	case it.Bottom && text == "+":
		return green
	case it.Mark != "":
		return markColour(it, green)
	case it.Tick, it.Online:
		return green
	}
	return brick
}

// runeColour is the colour of character k of an item not chosen: x
// orange, a danger's text red, + green, its mark in its colour, the rest fg.
func runeColour(it api.Item, l line, k int, fg, green, red, close [3]int) [3]int {
	switch {
	case it.Close:
		return close
	case it.Danger:
		return red
	case it.Bottom && l.text == "+":
		return green
	case l.marked && k == 0:
		switch {
		case it.Mark != "":
			return markColour(it, green)
		case it.Offline:
			return red
		case it.Here:
			return hereGrey
		}
		return green
	}
	return fg
}

func markColour(it api.Item, def [3]int) [3]int {
	if len(it.MarkColour) == 3 {
		return [3]int{it.MarkColour[0], it.MarkColour[1], it.MarkColour[2]}
	}
	return def
}

// frameSeed is a column's frame's style: where it is in the menu (its
// path), salted for the launch.
func frameSeed(keys []string) uint64 {
	h := fnv.New64a()
	for _, k := range keys {
		h.Write([]byte(k))
		h.Write([]byte{0})
	}
	x := h.Sum64() ^ 3<<32 + launchSalt
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

// frameBox is the box round all of a frame's shapes.
func frameBox(fr hud.Frame) image.Rectangle {
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	add := func(ps []hud.Pt) {
		for _, p := range ps {
			x0, y0 = math.Min(x0, p[0]), math.Min(y0, p[1])
			x1, y1 = math.Max(x1, p[0]), math.Max(y1, p[1])
		}
	}
	add(fr.Outer)
	add(fr.Inner)
	for _, s := range [][][]hud.Pt{fr.Plates, fr.Rails, fr.Teeth, fr.Traces} {
		for _, p := range s {
			add(p)
		}
	}
	add(fr.Nodes)
	add(fr.Label)
	return image.Rect(int(math.Floor(x0)), int(math.Floor(y0)), int(math.Ceil(x1)), int(math.Ceil(y1)))
}

func rgba(c [3]int) color.RGBA { return color.RGBA{uint8(c[0]), uint8(c[1]), uint8(c[2]), 255} }

func luma(c [3]int) int { return 299*c[0] + 587*c[1] + 114*c[2] }

// polyMask is poly's coverage on a w x h picture.
func polyMask(poly []hud.Pt, w, h int) *image.Alpha {
	a := image.NewAlpha(image.Rect(0, 0, w, h))
	if len(poly) < 3 {
		return a
	}
	var z vector.Rasterizer
	z.Reset(w, h)
	z.MoveTo(float32(poly[0][0]), float32(poly[0][1]))
	for _, p := range poly[1:] {
		z.LineTo(float32(p[0]), float32(p[1]))
	}
	z.ClosePath()
	z.Draw(a, a.Bounds(), image.Opaque, image.Point{})
	return a
}

// paint lays colour c(x, y) over img in r where mask covers.
func paint(img *image.RGBA, mask *image.Alpha, r image.Rectangle, c func(x, y int) color.RGBA) {
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if k := mask.Pix[y*mask.Stride+x]; k != 0 {
				blend(img, x, y, c(x, y), k)
			}
		}
	}
}

// glyphOn draws g at cell x, y in c, inside mask.
func glyphOn(img *image.RGBA, mask *image.Alpha, g *glyph, x, y int, c [3]int) {
	b := g.mask.Bounds()
	col := rgba(c)
	for j := 0; j < b.Dy(); j++ {
		for i := 0; i < b.Dx(); i++ {
			a := g.mask.Pix[j*g.mask.Stride+i]
			px, py := x+g.at.X+i, y+g.at.Y+j
			if a == 0 || !(image.Point{px, py}.In(img.Bounds())) {
				continue
			}
			if k := uint32(a) * uint32(mask.Pix[py*mask.Stride+px]) / 255; k != 0 {
				blend(img, px, py, col, uint8(k))
			}
		}
	}
}

// blend lays c (opaque) over pixel x, y at coverage k.
func blend(img *image.RGBA, x, y int, c color.RGBA, k uint8) {
	o := img.PixOffset(x, y)
	d := img.Pix[o : o+4]
	kk, inv := uint32(k), 255-uint32(k)
	d[0] = byte((uint32(c.R)*kk + uint32(d[0])*inv) / 255)
	d[1] = byte((uint32(c.G)*kk + uint32(d[1])*inv) / 255)
	d[2] = byte((uint32(c.B)*kk + uint32(d[2])*inv) / 255)
	d[3] = byte(kk + uint32(d[3])*inv/255)
}

// over lays src (premultiplied) over dst.
func over(dst, src *image.RGBA) {
	for o := 0; o < len(dst.Pix); o += 4 {
		s := src.Pix[o : o+4]
		if s[3] == 0 {
			continue
		}
		d := dst.Pix[o : o+4]
		inv := 255 - uint32(s[3])
		for c := 0; c < 4; c++ {
			d[c] = byte(uint32(s[c]) + uint32(d[c])*inv/255)
		}
	}
}

// glowLayer is the text's glow, as the window's: drawn at half the size,
// a character at half strength (its brightest pixel of four), blurred
// as the frames' glow (hud.BlurGlow).
type glowLayer struct {
	w, h, gw, gh int
	ch           [3][]float32
}

func newGlowLayer(w, h int) *glowLayer {
	g := &glowLayer{w: w, h: h, gw: (w + 1) / 2, gh: (h + 1) / 2}
	for c := range g.ch {
		g.ch[c] = make([]float32, g.gw*g.gh)
	}
	return g
}

const textGlow = 0.5

func (g *glowLayer) glyph(gl *glyph, x, y int, c [3]int) {
	b := gl.mask.Bounds()
	for j := 0; j < b.Dy(); j++ {
		for i := 0; i < b.Dx(); i++ {
			a := gl.mask.Pix[j*gl.mask.Stride+i]
			px, py := x+gl.at.X+i, y+gl.at.Y+j
			if a == 0 || px < 0 || py < 0 || px >= g.w || py >= g.h {
				continue
			}
			o := (py/2)*g.gw + px/2
			for k := range 3 {
				if v := textGlow * float32(a) / 255 * float32(c[k]) / 255; v > g.ch[k][o] {
					g.ch[k][o] = v
				}
			}
		}
	}
}

func (g *glowLayer) blur() {
	for c := range g.ch {
		hud.BlurGlow(g.ch[c], g.gw, g.gh)
	}
}

// at is the glow at pixel x, y (bilinear from the half-size layer).
func (g *glowLayer) at(x, y int) [3]float32 {
	fx, fy := float32(x)/2-0.25, float32(y)/2-0.25
	x0, y0 := int(max(fx, 0)), int(max(fy, 0))
	tx, ty := max(fx, 0)-float32(x0), max(fy, 0)-float32(y0)
	x1, y1 := min(x0+1, g.gw-1), min(y0+1, g.gh-1)
	var out [3]float32
	for c := range 3 {
		v := g.ch[c]
		out[c] = (v[y0*g.gw+x0]*(1-tx)+v[y0*g.gw+x1]*tx)*(1-ty) + (v[y1*g.gw+x0]*(1-tx)+v[y1*g.gw+x1]*tx)*ty
	}
	return out
}

// drawVideo lays a video frame (fw x fh RGBA) over r of img, inside mask:
// filling r, the middle of the frame kept (its edges cut to r's shape).
func drawVideo(img *image.RGBA, mask *image.Alpha, r image.Rectangle, fw, fh int, px []byte) {
	r = r.Intersect(img.Bounds())
	if r.Empty() || fw <= 0 || fh <= 0 || len(px) < fw*fh*4 {
		return
	}
	k := max(float64(r.Dx())/float64(fw), float64(r.Dy())/float64(fh)) // fills, cut
	ox := (float64(fw) - float64(r.Dx())/k) / 2
	oy := (float64(fh) - float64(r.Dy())/k) / 2
	for y := r.Min.Y; y < r.Max.Y; y++ {
		sy := min(fh-1, int(oy+(float64(y-r.Min.Y)+0.5)/k))
		for x := r.Min.X; x < r.Max.X; x++ {
			a := mask.Pix[y*mask.Stride+x]
			if a == 0 {
				continue
			}
			sx := min(fw-1, int(ox+(float64(x-r.Min.X)+0.5)/k))
			o := (sy*fw + sx) * 4
			blend(img, x, y, color.RGBA{px[o], px[o+1], px[o+2], 255}, a)
		}
	}
}

// DrawBorder is the window's own border on a screen w x h pixels (cells
// cell pixels wide, its plates placed by seed): the hazard bars at the
// sides, the lines with plates along the top and the bottom, with their
// glow; transparent elsewhere (premultiplied).
func DrawBorder(w, h, cell int, seed uint64) *image.RGBA {
	img, light := hud.RenderLight(hud.Scene{Border: true, BorderSeed: seed}, hud.Grid{CW: cell, CH: 2 * cell}, w, h, hud.WindowGlow)
	for o := 0; o < w*h; o++ {
		p := img.Pix[o*4 : o*4+4]
		peak := p[3]
		for c := 0; c < 3; c++ {
			v := byte(min(255, int(p[c])+int(light[o*3+c])))
			p[c] = v
			peak = max(peak, v)
		}
		p[3] = peak
	}
	return img
}

// BorderInset is how far in from the screen's sides and its top and bottom
// the border leaves room (cells cell pixels wide): past its bars, past its
// lines' plates.
func BorderInset(cell int) (side, top int) {
	u := float64(cell)
	return int(math.Ceil(1.4*u + 0.5*u)), int(math.Ceil(0.2*u + 1 + u + 0.5*u))
}

// How a chosen item too long for its frame runs: a character every
// marqueeStep, a gap between its end and its start again.
const (
	marqueeStep = 250 * time.Millisecond
	marqueeGap  = "   "
)

var (
	marqueeFrom = time.Now()
	marqueeOn   string // the item chosen (its path): runs from marqueeFrom
)

// fit is text in room cells: cut with "…"; chosen, running through the
// room (a marquee: when to draw again); a field typed in, its end.
func fit(f *face, text string, room int, chosen, field bool, now time.Time) (string, time.Duration) {
	rs := []rune(text)
	take := func(rs []rune, n int) []rune { // the first runes fitting n cells
		w := 0
		for i, r := range rs {
			c := 1
			if g := f.glyph(r); g != nil {
				c = g.cells
			}
			if w+c > n {
				return rs[:i]
			}
			w += c
		}
		return rs
	}
	switch {
	case chosen && field: // its end and the cursor
		for len(rs) > 0 && f.width(string(rs)) > room {
			rs = rs[1:]
		}
		return string(rs), 0
	case chosen:
		loop := append(append([]rune{}, rs...), []rune(marqueeGap)...)
		k := int(now.Sub(marqueeFrom)/marqueeStep) % len(loop)
		turned := append(append([]rune{}, loop[k:]...), loop[:k]...)
		return string(take(turned, room)), marqueeStep - now.Sub(marqueeFrom)%marqueeStep
	}
	return string(take(rs, room-1)) + "…", 0
}

// hereGrey is this device's ● (it is not called).
var hereGrey = [3]int{128, 128, 128}

// arrowCells is the > after the text of an item that opens a column: a
// blank cell and the arrow.
const arrowCells = 2

// dashOn draws a dashed line along y from x0 to x1, th thick, in c: dashes
// a cell long, half a cell apart, centred on the line between rows.
func dashOn(img *image.RGBA, mask *image.Alpha, x0, x1, y, th, cw int, c color.RGBA) {
	step := cw + cw/2
	for x := x0; x < x1; x += step {
		for dx := 0; dx < cw && x+dx < x1; dx++ {
			for dy := -th / 2; dy < th-th/2; dy++ {
				px, py := x+dx, y+dy
				if !(image.Point{px, py}.In(img.Bounds())) {
					continue
				}
				if k := mask.Pix[py*mask.Stride+px]; k != 0 {
					blend(img, px, py, c, k)
				}
			}
		}
	}
}
