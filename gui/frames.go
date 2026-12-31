//go:build darwin || windows || ((linux || freebsd || netbsd) && cgo)

package gui

import (
	"fmt"
	"github.com/svanichkin/say/cells"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/look"
)

// The frames' geometry is package hud's, shared with the terminal, which
// shows them as images where it can.

// frameOf lays out pane p's frame in device pixels.
func (g *game) frameOf(p cells.Pane, caption string, st hud.Style) hud.Frame {
	r := hud.Rect{Row: p.Row, Col: p.Col, Cols: p.Cols, Rows: p.Rows}
	if p.Content { // half a row of room round what is in it
		return hud.ContentFrameOf(g.grid(), r, p.Remote, caption, st)
	}
	if p.Formed() {
		return hud.ShapedFrameOf(g.grid(), r, p.Remote, caption, st, p.Edge.Bare(), p.Round, p.Neon())
	}
	return hud.FrameOf(g.grid(), r, p.Remote, caption, st, p.Round)
}

// grid is the window's cell grid.
func (g *game) grid() hud.Grid { return hud.Grid{CW: g.cw, CH: g.ch, OX: g.ox, OY: g.oy} }

// non-zero rule: it may be concave).
func polygon(poly []hud.Pt) ([]ebiten.Vertex, []uint16) {
	var path vector.Path
	path.MoveTo(float32(poly[0][0]), float32(poly[0][1]))
	for _, q := range poly[1:] {
		path.LineTo(float32(q[0]), float32(q[1]))
	}
	path.Close()
	return path.AppendVerticesAndIndicesForFilling(nil, nil)
}

// paneSeed and paneColour select a pane's geometry and accent.
func (g *game) paneSeed(p cells.Pane) uint64 {
	self, peer, chat := uint64(1), uint64(2), uint64(3)
	if g.in.Seeds != nil {
		self, peer, chat = g.in.Seeds()
	}
	switch {
	case p.Menu:
		return p.Seed
	case p.Chat:
		return chat
	case p.Remote:
		return peer
	}
	return self
}

func (g *game) paneColour(p cells.Pane) color.RGBA {
	if p.Menu {
		return p.Colour
	}
	if p.Chat {
		return g.r.chatAccent
	}
	if p.Remote {
		return g.r.accent[1]
	}
	return g.r.accent[0]
}

type frameLayoutKey struct {
	row, col, cols, rows int
	cw, ch, ox, oy       int
	caption              string
	seed                 uint64
	remote, chat, menu   bool
	content              bool
	divider              int
	dashes               string    // the dashed lines' rows
	round                int       // how round its corners are
	neon                 bool      // round the form
	edge                 look.Edge // it
}

type cachedPaneFrame struct {
	key   frameLayoutKey
	frame hud.Frame
}

func (g *game) paneFrame(p cells.Pane) hud.Frame {
	key := g.paneFrameKey(p)
	if p.Menu { // the home screen's columns, several: by their layout
		if fr, ok := g.r.menuFrames[key]; ok {
			return fr
		}
		if g.r.menuFrames == nil || len(g.r.menuFrames) > 64 {
			g.r.menuFrames = map[frameLayoutKey]hud.Frame{}
		}
		fr := g.frameOf(p, "", hud.StyleOf(key.seed, false))
		g.r.menuFrames[key] = fr
		return fr
	}
	index := 0
	if p.Remote {
		index = 1
	}
	if p.Chat {
		index = 2
	}
	cached := &g.r.frames[index]
	if cached.frame.Inner == nil || cached.key != key {
		cached.key = key
		cached.frame = g.frameOf(p, p.Caption, hud.StyleOf(key.seed, p.Chat))
	}
	return cached.frame
}

// drawPanes draws each pane's video, a pixel per subpixel of its cells,
// fitted into the pane and cut to the frame's inner line.
func (g *game) drawPanes(dst *ebiten.Image, panes []cells.Pane) {
	if g.r.paneImgs == nil {
		g.r.paneImgs = map[[2]int]*paneImage{}
	}
	// The images of panes no longer there (the call ended, the layout
	// changed) go, their GPU memory with them.
	defer g.r.dropPaneImages(panes)
	for _, p := range panes {
		if p.Chat || p.Menu {
			continue
		}
		f, iw, ih, pixels := g.frameImage(p, g.paneColour(p))
		if f == nil {
			continue
		}
		fr := g.paneFrame(p)
		px, py := float64(g.ox+p.Col*g.cw), float64(g.oy+p.Row*g.ch)
		pw, ph := float64(p.Cols*g.cw), float64(p.Rows*g.ch)
		k := math.Min(pw/iw, ph/ih)
		fx, fy := px+(pw-iw*k)/2, py+(ph-ih*k)/2
		box := image.Pt(int(iw*k+0.5), int(ih*k+0.5))
		pi := g.r.paneImgs[[2]int{p.Row, p.Col}]
		as := suit{edge: p.Edge, round: p.Round, shine: p.Shine, whole: cutHere(p)}
		if sc, ok := currentScan(); ok {
			as.scan, as.at = g.scanImage(sc), image.Pt(int(fx+0.5), int(fy+0.5))
		}
		if as.shine.Noise > 0 { // the first of its effects; the effect's pattern would only blur it
			f, pixels = pi.inNoise(box, as.shine.Noise), false
			as.shine.Noise, as.scan = 0, nil
		}
		f, neon := pi.put(f, pi.frame, as, box, g.ch)
		// The image's own pixels to the frame's cells (a picture in pixels
		// at its size), bilinear as the cells' rasterizePixels was.
		sx, sy := float64(f.Bounds().Dx())/iw, float64(f.Bounds().Dy())/ih
		filter := ebiten.FilterNearest
		if pixels && as.scan == nil { // with the pattern it is as large as shown
			filter = ebiten.FilterLinear
		}
		vs, is := polygon(fr.Inner)
		for i := range vs {
			vs[i].SrcX = float32((float64(vs[i].DstX) - fx) / k * sx)
			vs[i].SrcY = float32((float64(vs[i].DstY) - fy) / k * sy)
			vs[i].ColorR, vs[i].ColorG, vs[i].ColorB, vs[i].ColorA = 1, 1, 1, 1
		}
		dst.DrawTriangles(vs, is, f, &ebiten.DrawTrianglesOptions{Filter: filter, FillRule: ebiten.FillRuleNonZero})
		drawNeon(dst, neon, fx, fy, box, g.ch)
	}
}

// inNoise is the pane's picture in blue noise of size, as large as it is shown.
func (pi *paneImage) inNoise(box image.Point, size int) *ebiten.Image {
	if pi.noised != nil && pi.noised.Bounds().Size() != box {
		pi.noised.Deallocate()
		pi.noised = nil
	}
	if pi.noised == nil {
		pi.noised, pi.noisy = newLayer(max(1, box.X), max(1, box.Y)), 0
	}
	if pi.noisy != pi.frame || pi.dotted != size {
		b := pi.img.Bounds()
		src := &image.RGBA{Pix: pi.pix, Stride: b.Dx() * 4, Rect: image.Rect(0, 0, b.Dx(), b.Dy())}
		pi.noised.WritePixels(look.Noised(src, max(1, box.X), max(1, box.Y), size).Pix)
		pi.noisy, pi.dotted = pi.frame, size
	}
	return pi.noised
}

// dropPaneImages frees the images of panes not among panes.
func (r *renderer) dropPaneImages(panes []cells.Pane) {
	for key, pi := range r.paneImgs {
		if !slices.ContainsFunc(panes, func(p cells.Pane) bool { return !p.Chat && !p.Menu && p.Row == key[0] && p.Col == key[1] }) {
			pi.free()
			delete(r.paneImgs, key)
		}
	}
}

// clipPanes cuts what is inside each frame to its inner line, as the video
// is: what of the cells is past it (a menu's chosen line's block, text at a
// cut corner) goes from their layer.
func (g *game) clipPanes(panes []cells.Pane) {
	var out shapeBatch
	for _, p := range panes {
		for _, c := range g.paneFrame(p).Corners {
			out.add(c, 1)
		}
	}
	out.erase(g.r.static, g.r.white)
}

// scanImage is a tile of the effect's pattern: the grid of dots, or a
// column of the scan lines' (its first rows dark).
func (g *game) scanImage(sc effectScan) *ebiten.Image {
	r := &g.r
	if r.scan != nil && r.scanOf == sc && r.scanCW == g.cw {
		return r.scan
	}
	if r.scan != nil {
		r.scan.Deallocate()
	}
	var img *ebiten.Image
	if sc.dots > 0 { // a tile of the text windows' grid, its dots mid grey at dots (premultiplied)
		step, row, size := dotGrid(g.cw)
		img = ebiten.NewImage(step, 2*row)
		pix := make([]byte, 4*step*2*row)
		a, grey := byte(sc.dots*255), byte(sc.dots*128)
		for y := 0; y < 2*row; y++ {
			for x := 0; x < step; x++ {
				if dotAt(x, y, step, row, size) {
					o := 4 * (y*step + x)
					pix[o], pix[o+1], pix[o+2], pix[o+3] = grey, grey, grey, a
				}
			}
		}
		img.WritePixels(pix)
	} else {
		img = ebiten.NewImage(1, sc.period)
		pix := make([]byte, 4*sc.period)
		for y := range sc.dark {
			pix[4*y+3] = byte(scanAlpha(sc, y) * 255) // black, premultiplied
		}
		img.WritePixels(pix)
	}
	r.scan, r.scanOf, r.scanCW = img, sc, g.cw
	return img
}

// drawFrames draws the frames over the cells and the text. They change only
// with the layout, a caption's length or a colour, so they are drawn once into a
// layer of their own (and one for their glow): drawing them shape by shape, antialiased, takes tens of
// milliseconds and made resizing the window stall.
func (g *game) drawFrames(w, h int, panes []cells.Pane) {
	r := &g.r
	gw, gh := r.glow.Bounds().Dx(), r.glow.Bounds().Dy()
	key := framesKey{w: w, h: h}
	for _, p := range panes {
		// The caption's plate follows only its length: the text, which
		// changes every second, is written over it (drawCaptions).
		layout := g.paneFrameKey(p)
		layout.caption = strconv.Itoa(utf8.RuneCountInString(p.Caption))
		key.panes = append(key.panes, paneKey{layout, g.frameColour(p)})
	}
	if r.frameLayer == nil || !key.equal(r.framesDrawn) {
		r.frameLayer = grown(r.frameLayer, w, h)
		r.frameGlow = grown(r.frameGlow, gw, gh)
		r.frameLayer.Clear()
		r.frameGlow.Clear()
		g.drawBorder(w, h)
		for _, p := range panes {
			g.frameShapes(p)
		}
		r.framesDrawn = key
	}
}

// frameShapes draws a pane's frame into the frame layers: its shapes go in
// a few batches, one draw per colour.
func (g *game) frameShapes(p cells.Pane) {
	r := &g.r
	fr := g.paneFrame(p)
	c := g.frameColour(p)
	u := float64(g.cw)
	dimmer := hud.Dimmer(c)
	var dim, bright, cuts, label, dimGlow, glow shapeBatch
	for _, ps := range fr.Rails {
		dim.add(ps, 1)
	}
	inner, outer, trace := hud.Widths(u)
	dim.loop(fr.Line, inner, 1)
	dimGlow.loop(fr.Line, inner*2, glowScale)
	if p.Divider > 0 { // a menu's line above + and < and x (hanging up), as the inner line
		if a, b, ok := hud.Divider(g.grid(), hud.Rect{Row: p.Row, Col: p.Col, Cols: p.Cols, Rows: p.Rows}, p.Divider-1, fr.Inner); ok {
			dim.line(a, b, inner, 1)
			dimGlow.line(a, b, inner*2, glowScale)
		}
	}
	for _, row := range p.Dashes { // a block set apart: the same line, dashed
		if a, b, ok := hud.Divider(g.grid(), hud.Rect{Row: p.Row, Col: p.Col, Cols: p.Cols, Rows: p.Rows}, row-1, fr.Inner); ok {
			for _, d := range hud.Dashes(a, b, u) {
				dim.line(d[0], d[1], inner, 1)
				dimGlow.line(d[0], d[1], inner*2, glowScale)
			}
		}
	}
	bright.loop(fr.Outer, outer, 1)
	glow.loop(fr.Outer, outer*2, glowScale)
	for _, path := range fr.Traces {
		for i := 1; i < len(path); i++ {
			bright.line(path[i-1], path[i], trace, 1)
			glow.line(path[i-1], path[i], trace*2, glowScale)
		}
	}
	shapes := append([][]hud.Pt{}, fr.Plates...)
	shapes = append(shapes, fr.Teeth...)
	for _, node := range fr.Nodes {
		shapes = append(shapes, hud.Node(node, u))
	}
	for _, ps := range shapes {
		bright.add(ps, 1)
		glow.add(ps, glowScale)
	}
	for _, ps := range fr.Cuts {
		cuts.add(ps, 1)
	}
	if fr.Label != nil { // a dark plate with a bright edge: the caption glows on it
		label.add(fr.Label, 1)
		bright.loop(fr.Label, outer, 1)
		glow.loop(fr.Label, outer*2, glowScale)
	}
	dim.draw(r.frameLayer, dimmer, r.white)
	label.draw(r.frameLayer, hud.LabelFill(c), r.white)
	bright.draw(r.frameLayer, c, r.white)
	cuts.draw(r.frameLayer, cells.DefaultBg, r.white)
	dimGlow.draw(r.frameGlow, dimmer, r.white)
	glow.draw(r.frameGlow, c, r.white)
}

// whiter mixes c with white, k of the way.
func whiter(c color.RGBA, k float64) color.RGBA {
	mix := func(v uint8) uint8 { return uint8(float64(v) + (255-float64(v))*k) }
	return color.RGBA{mix(c.R), mix(c.G), mix(c.B), 255}
}

// framesKey is what the frame layers were drawn for.
type framesKey struct {
	w, h  int
	panes []paneKey
}

type paneKey struct {
	layout frameLayoutKey
	colour color.RGBA
}

func (k framesKey) equal(o framesKey) bool {
	return k.w == o.w && k.h == o.h && slices.Equal(k.panes, o.panes)
}

// grown returns img when it holds w x h, or a new, larger one: layers are
// drawn from the corner, so a larger one does, and resizing the window does
// not allocate on every step.
func grown(img *ebiten.Image, w, h int) *ebiten.Image {
	if img != nil && img.Bounds().Dx() >= w && img.Bounds().Dy() >= h {
		return img
	}
	if img != nil {
		img.Deallocate()
	}
	const step = 256
	return newLayer((w+step-1)/step*step, (h+step-1)/step*step)
}

// newLayer makes an image as large as the window or a good part of it on a
// texture of its own (unmanaged). Ebiten puts every image up to its maximum
// texture size on shared atlases, which grow by doubling and are freed only
// when nothing is left on them: the window's layers beside the font's
// glyphs, which stay, kept hundreds of megabytes of GPU memory for good.
func newLayer(w, h int) *ebiten.Image {
	return ebiten.NewImageWithOptions(image.Rect(0, 0, w, h), &ebiten.NewImageOptions{Unmanaged: true})
}

// shapeBatch gathers filled shapes of one colour into one draw. Every shape
// is turned the same way round, so where they overlap they add up (the
// non-zero rule) instead of cancelling.
type shapeBatch struct {
	vs []ebiten.Vertex
	is []uint16
}

func (b *shapeBatch) add(poly []hud.Pt, scale float64) {
	if len(poly) < 3 {
		return
	}
	area := 0.0
	for i := range poly {
		a, c := poly[i], poly[(i+1)%len(poly)]
		area += a[0]*c[1] - c[0]*a[1]
	}
	var path vector.Path
	at := func(i int) hud.Pt {
		if area < 0 {
			return poly[len(poly)-1-i]
		}
		return poly[i]
	}
	q := at(0)
	path.MoveTo(float32(q[0]*scale), float32(q[1]*scale))
	for i := 1; i < len(poly); i++ {
		q = at(i)
		path.LineTo(float32(q[0]*scale), float32(q[1]*scale))
	}
	path.Close()
	b.vs, b.is = path.AppendVerticesAndIndicesForFilling(b.vs, b.is)
}

// line adds a straight stroke, width wide.
func (b *shapeBatch) line(a, c hud.Pt, width, scale float64) {
	dx, dy := c[0]-a[0], c[1]-a[1]
	n := math.Hypot(dx, dy)
	if n == 0 {
		return
	}
	nx, ny := -dy/n*width/2, dx/n*width/2
	b.add([]hud.Pt{{a[0] + nx, a[1] + ny}, {c[0] + nx, c[1] + ny}, {c[0] - nx, c[1] - ny}, {a[0] - nx, a[1] - ny}}, scale)
}

// loop adds a closed polyline.
func (b *shapeBatch) loop(ps []hud.Pt, width, scale float64) {
	for i := range ps {
		b.line(ps[i], ps[(i+1)%len(ps)], width, scale)
	}
}

// tinted adds a convex shape in a colour of its own (c not premultiplied).
// A batch of tinted shapes is drawn with drawTinted: the shapes overlap and
// blend, later over earlier.
func (b *shapeBatch) tinted(poly []hud.Pt, scale float64, c color.RGBA) {
	if len(poly) < 3 {
		return
	}
	base := uint16(len(b.vs))
	a := float32(c.A) / 255
	for _, q := range poly {
		b.vs = append(b.vs, ebiten.Vertex{
			DstX: float32(q[0] * scale), DstY: float32(q[1] * scale),
			ColorR: float32(c.R) / 255 * a, ColorG: float32(c.G) / 255 * a, ColorB: float32(c.B) / 255 * a, ColorA: a,
		})
	}
	for i := 1; i+1 < len(poly); i++ { // a fan: the shape is convex
		b.is = append(b.is, base, base+uint16(i), base+uint16(i+1))
	}
}

func (b *shapeBatch) drawTinted(img *ebiten.Image, white *ebiten.Image) {
	if len(b.is) == 0 {
		return
	}
	img.DrawTriangles(b.vs, b.is, white, &ebiten.DrawTrianglesOptions{AntiAlias: true})
}

func (b *shapeBatch) draw(img *ebiten.Image, c color.RGBA, white *ebiten.Image) {
	if len(b.is) == 0 {
		return
	}
	a := float32(c.A) / 255
	for i := range b.vs {
		b.vs[i].SrcX, b.vs[i].SrcY = 0, 0
		b.vs[i].ColorR, b.vs[i].ColorG, b.vs[i].ColorB, b.vs[i].ColorA = float32(c.R)/255*a, float32(c.G)/255*a, float32(c.B)/255*a, a
	}
	img.DrawTriangles(b.vs, b.is, white, &ebiten.DrawTrianglesOptions{AntiAlias: true, FillRule: ebiten.FillRuleNonZero})
}

// erase takes the shapes out of img.
func (b *shapeBatch) erase(img, white *ebiten.Image) {
	if len(b.is) == 0 {
		return
	}
	for i := range b.vs {
		b.vs[i].SrcX, b.vs[i].SrcY = 0, 0
		b.vs[i].ColorR, b.vs[i].ColorG, b.vs[i].ColorB, b.vs[i].ColorA = 1, 1, 1, 1
	}
	img.DrawTriangles(b.vs, b.is, white, &ebiten.DrawTrianglesOptions{AntiAlias: true, FillRule: ebiten.FillRuleNonZero, Blend: ebiten.BlendDestinationOut})
}

// frameColour is the colour of a pane's frame: the neon's, where it is one.
func (g *game) frameColour(p cells.Pane) color.RGBA {
	if p.Neon() {
		return look.HueColour(p.Shine.Hue)
	}
	return g.paneColour(p)
}

// paneFrameKey is what a pane's frame geometry follows from.
func (g *game) paneFrameKey(p cells.Pane) frameLayoutKey {
	return frameLayoutKey{p.Row, p.Col, p.Cols, p.Rows, g.cw, g.ch, g.ox, g.oy, p.Caption, g.paneSeed(p), p.Remote, p.Chat, p.Menu, p.Content, p.Divider, fmt.Sprint(p.Dashes), p.Round, p.Neon(), frameForm(p)}
}

// drawCaptions writes the captions on their plates: with glow, in their
// frames' colours into the glow layer only (before it is laid on); then,
// crisp and nearly white, over it.
func (g *game) drawCaptions(dst *ebiten.Image, panes []cells.Pane, glow bool) {
	for _, p := range panes {
		if fr := g.paneFrame(p); fr.Label != nil {
			c := g.frameColour(p)
			if !glow {
				c = whiter(c, 0.75) // a neon sign: white letters, the glow in colour
			}
			g.drawCaption(dst, fr, c, glow)
		}
	}
}

// frameImage returns the pane's frame as an image (a pixel per subpixel),
// rasterizing it when it is a new one; a black and white frame is tinted
// with tint, its owner's colour.
func (g *game) frameImage(p cells.Pane, tint color.RGBA) (img *ebiten.Image, vw, vh float64, pixels bool) {
	if g.in.Frame == nil || g.in.FrameRGB == nil {
		return nil, 0, 0, false
	}
	f := g.in.Frame(p.Frame)
	if f == nil || f.Cols <= 0 || f.Rows <= 0 {
		return nil, 0, 0, false
	}
	r := &g.r
	key := [2]int{p.Row, p.Col}
	pi := r.paneImgs[key]
	// The image stands for the frame's cells, cellW x cellH each (vw x
	// vh); a picture in pixels is kept at its own size and drawn larger.
	vw, vh = float64(f.Cols*cellW), float64(f.Rows*cellH)
	pixels = hasPixels(f)
	w, h := f.Cols*cellW, f.Rows*cellH
	if pixels {
		w, h = f.Pixels.W, f.Pixels.H
	}
	if pi == nil || pi.pixels != pixels || pi.img.Bounds().Dx() != w || pi.img.Bounds().Dy() != h {
		if pi != nil {
			pi.free()
		}
		// Its own texture: drawn larger with the bilinear filter, the
		// edges sample no other image's.
		im := newLayer(w, h) // a texture of its own (newLayer)
		pi = &paneImage{img: im, pix: make([]byte, w*h*4), pixels: pixels}
		r.paneImgs[key] = pi
	}
	if noise := p.Shine.Noise > 0; pi.frame != p.Frame || noise && pi.byGPU {
		pi.byGPU, pi.noisy = false, 0
		switch {
		case pixels && !noise && drawGPU(g.in, pi, f.Pixels, tint):
			pi.byGPU = true // gpuvideo.go
		case pixels:
			rasterizeSource(g.in, f.Pixels, pi.pix, tint)
			pi.img.WritePixels(pi.pix)
		default:
			g.rasterize(f, pi.pix, w, tint)
			pi.img.WritePixels(pi.pix)
		}
		pi.frame = p.Frame
	}
	return pi.img, vw, vh, pixels
}

// drawCaption writes the caption on its plate, digits bold (with glow: into
// the glow layer instead).
func (g *game) drawCaption(dst *ebiten.Image, fr hud.Frame, c color.RGBA, glow bool) {
	m := g.font.Metrics()
	top := fr.LabelY + (float64(g.ch)-(m.HAscent+m.HDescent))/2
	x := fr.LabelX
	for _, r := range fr.Caption {
		s := string(r)
		bold := 0.0
		if r >= '0' && r <= '9' {
			bold = g.font.BoldShift()
		}
		op := &text.DrawOptions{}
		op.GeoM.Translate(x, top)
		op.ColorScale.ScaleWithColor(c)
		if glow {
			g.glowText(s, op, bold, 0.5)
		} else {
			g.drawChar(dst, s, op, bold)
		}
		x += float64(g.cw)
	}
}
