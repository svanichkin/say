//go:build darwin || windows || ((linux || freebsd || netbsd) && cgo)

package gui

import (
	"fmt"
	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/internal/uiprobe"
	"github.com/svanichkin/say/look"
	"image/color"
	"log"
	"runtime/debug"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/svanichkin/saycore/codec"
	"image"
	"slices"
)

// Drawing the window, back to front:
//
//  1. the video panes, cut to HUD frames (hud.Frame) with a neon outline in
//     their owner's accent colour and the caption in a tab;
//  2. the cells' backgrounds (transparent over video) and shapes;
//  3. the text, digits in bold;
//  4. glow: what glows (outlines, the cursor, accent text) is also drawn
//     into a glow layer, which is blurred a little (a Gaussian, glowShader)
//     and added on top: a soft halo close round it;
//  5. glints on each frame's outline, in a colour of their own, born at
//     random, running and fading, with their halo (glints.go).
//
// With panes on the screen the window is drawn 30 times a second (the
// glints move); otherwise only when the screen changed. What each of those
// frames costs is the commands sent to the GPU, above all the images drawn
// into one after another: so the layers (the cells and the text, the frames,
// the glow blurred) are drawn again only when what is in them changed
// (still), with no video all of it is one picture (base), and the glints are
// small pictures made once (glintPictures).

type renderer struct {
	frames [3]cachedPaneFrame // geometry changes only with layout, seed or caption
	// menuFrames are the home screen's columns' frames, by their layout.
	menuFrames map[frameLayoutKey]hud.Frame
	ground     *ebiten.Image // behind everything: the waves, black inside the frames (waves.go)
	waves      *ebiten.Image // a tile of them, for cells wavesOf wide
	wavesOf    int
	bgImg      *ebiten.Image // a pixel per cell: the backgrounds
	bgPix      []byte
	shapes     map[uint32]*ebiten.Image
	paneImgs   map[[2]int]*paneImage
	scan       *ebiten.Image // the effect's scan lines (scanImage)
	dots       *ebiten.Image // a tile of the text windows' dots (dotImage)
	dotsOf     int           // the cells' width it is for
	scanOf     effectScan
	scanCW     int // the cells' width scan was made for (the grid follows it)
	white      *ebiten.Image
	avatars    map[string]*ebiten.Image // the people's pictures drawn, by key, size and colour
	pictures   map[string]*dressed      // the large ones with effects, by the same key

	static     *ebiten.Image // the cells and the text, redrawn when they change
	staticGlow *ebiten.Image // their glow

	// The screen but the glints, all of it: with no video, or where not all
	// of it is seen (scrolled). baseDrawn: it is as drawn last.
	base      *ebiten.Image
	baseDrawn bool
	drawn     stillScreen // what the layers were drawn for

	glints      map[int]*glintSet // by paneIndex
	glintImgs   map[glintKey][][2]*ebiten.Image
	glintsMade  map[glintKey]chan [][2]*image.RGBA // being made
	hazard      *ebiten.Image                      // the border's stripes: the side bars'
	hazardH     *ebiten.Image                      // and the top and bottom plates'
	frameLayer  *ebiten.Image                      // the frames, drawn when they change
	frameGlow   *ebiten.Image                      // their glow
	framesDrawn framesKey

	glow       *ebiten.Image // what glows, at glowScale
	blurTmp    *ebiten.Image // the glow blurred across
	blurred    *ebiten.Image // and then down
	accent     [2]color.RGBA // ours, the peer's
	chatAccent color.RGBA
	chatBrick  color.RGBA
}

type paneImage struct {
	dressed
	img    *ebiten.Image
	frame  uint64
	pix    []byte
	pixels bool          // a picture in pixels at its own size (rasterizeSource)
	gpu    *gpuPane      // its GPU images (drawGPU; nil: the CPU draws)
	byGPU  bool          // the GPU drew it last: pix is not it
	noised *ebiten.Image // it in blue noise, as large as shown (inNoise)
	noisy  uint64        // the frame noised is of
	dotted int           // and the noise's size (Shine.Noise)
}

// free lets the pane's images go.
func (pi *paneImage) free() {
	pi.img.Deallocate()
	pi.dressed.free()
	if pi.noised != nil {
		pi.noised.Deallocate()
		pi.noised = nil
	}
	if pi.gpu != nil {
		pi.gpu.dispose()
	}
}

// release frees every image the renderer keeps (all but white): the window
// is hidden, and its layers, the panes' pictures and the caches would hold
// GPU memory all the while. Each is made again when next drawn.
func (r *renderer) release() {
	for _, im := range []**ebiten.Image{&r.ground, &r.waves, &r.bgImg, &r.scan, &r.dots, &r.static, &r.staticGlow,
		&r.hazard, &r.hazardH, &r.frameLayer, &r.frameGlow, &r.glow, &r.blurTmp, &r.blurred, &r.base} {
		if *im != nil {
			(*im).Deallocate()
			*im = nil
		}
	}
	for _, im := range r.shapes {
		im.Deallocate()
	}
	r.shapes = map[uint32]*ebiten.Image{}
	for _, pi := range r.paneImgs {
		pi.free()
	}
	r.paneImgs = nil
	for _, im := range r.avatars {
		im.Deallocate()
	}
	r.avatars = nil
	r.freePictures()
	r.freeGlints()
	r.drawn, r.baseDrawn = stillScreen{}, false
	stencilRelease()
	r.framesDrawn = framesKey{}
	r.wavesOf, r.dotsOf, r.scanOf, r.scanCW = 0, 0, effectScan{}, 0
}

func (g *game) Draw(dst *ebiten.Image) {
	r := &g.r
	// Hidden (closed to the tray, Cmd+H, minimized): nothing is drawn, and
	// what the drawing keeps on the GPU goes until the window is back.
	if g.hidden {
		if !g.released {
			r.release()
			// One draw on the hidden screen: Ebiten carries out what was
			// deallocated with the next commands it sends.
			dst.Fill(cells.DefaultBg)
			g.font = nil // the fonts too, and the memory Go keeps free goes back
			dropUnifont()
			debug.FreeOSMemory()
			g.released = true
			g.freed.Store(true)
			log.Printf("[gui] the window hidden: its images freed")
		}
		return
	}
	if g.released {
		g.released, g.dirty, g.drawnW = false, true, 0 // all of it again
		g.freed.Store(false)
	}
	// The font went while the window was hidden; shown again from the tray
	// it may be drawn before Layout makes it again (setMetrics).
	if g.font == nil {
		if g.cw == 0 {
			return
		}
		g.font = newFonts(float64(g.cw))
		g.dirty = true
	}
	if r.white == nil {
		r.white = ebiten.NewImage(1, 1)
		r.white.Fill(color.White)
	}
	if g.in.Self != nil && g.in.Peer != nil {
		r.accent = [2]color.RGBA{rgb(g.in.Self()), rgb(g.in.Peer())}
	}
	if g.in.Chat != nil {
		r.chatAccent = rgb(g.in.Chat())
		r.chatBrick = g.brickColour(r.chatAccent)
	}
	// A screen drawn for another size stands off its place. A computer's
	// window shows it all the same while it is dragged (Screen.Resize); not
	// as Say starts (the size is known after the first screen is drawn): black
	// until the interface has drawn it for this size.
	if !g.screen.Fits() && !g.shown {
		if b := dst.Bounds(); b.Dx() != g.drawnW || b.Dy() != g.drawnH {
			dst.Fill(cells.DefaultBg)
		}
		return
	}
	g.shown = true
	g.screen.View(func(cols, rows int, cs []cells.Cell, panes []cells.Pane, version uint64) {
		// The screen's picture is w x h, the view's height of it seen, from
		// shift on.
		view := dst.Bounds()
		w, h := view.Dx(), view.Dy()+g.over
		hurry := g.dirty || w != g.drawnW || view.Dy() != g.drawnH || g.over != g.drawnOver
		moved := g.shift != g.drawnShift
		// Nothing new: the window keeps its picture. With panes the bricks
		// move, but animateEvery is plenty for them. Something new waits
		// for animateEvery too (a resize does not): the panes' frames come
		// apart, each pane's some 30 a second, and each redrew the whole
		// window (60 a second, and the window server with it). A finger's
		// scroll does not wait: it moves the picture there is.
		wait := time.Since(g.drawnAt) < animateEvery-animateSlack
		if !hurry && !moved && (wait || version == g.drawnVersion && len(panes) == 0) {
			return
		}
		g.drawnShift = g.shift
		uiprobe.Draw.Inc()
		video := slices.ContainsFunc(panes, func(p cells.Pane) bool { return !p.Chat && !p.Menu }) ||
			slices.ContainsFunc(g.screen.g.Avatars(), func(a cells.Avatar) bool { return a.Shine.Motion > 0 }) // a picture in motion, as video
		direct := video && g.over == 0 && g.shift == 0 // the whole of it is seen: no picture kept
		if hurry || !wait || direct || !r.baseDrawn {
			g.drawnAt = time.Now()
			now := g.stillScreen(cs, panes)
			still := !hurry && r.static != nil && now.equal(r.drawn)
			g.dirty = false
			g.drawnVersion, g.drawnW, g.drawnH, g.drawnOver = version, w, view.Dy(), g.over
			if !still {
				r.drawn = now
				g.drawLayers(w, h, cols, cs, panes)
			}
			switch {
			case direct:
				g.compose(dst, panes)
				r.baseDrawn = false
			case video || !still || !r.baseDrawn: // video: it changes under the rest
				r.base = grown(r.base, w, h)
				g.compose(r.base.SubImage(image.Rect(0, 0, w, h)).(*ebiten.Image), panes)
				r.baseDrawn = true
			}
		}
		if !direct {
			if g.shift > g.over { // under the screen's end: the keyboard's
				dst.Fill(cells.DefaultBg)
			}
			op := &ebiten.DrawImageOptions{Blend: ebiten.BlendCopy}
			seen := image.Rect(0, g.shift, w, g.shift+view.Dy()).Intersect(image.Rect(0, 0, w, h))
			if !seen.Empty() {
				dst.DrawImage(r.base.SubImage(seen).(*ebiten.Image), op)
			}
		}
		g.drawGlints(dst, panes)
	})
}

// drawLayers draws what stays over the video, or with none of it, until it
// changes: the cells and the text, the frames, and the glow of both, blurred.
func (g *game) drawLayers(w, h, cols int, cs []cells.Cell, panes []cells.Pane) {
	r := &g.r
	// Ebiten's images for antialiased draws: ours, twice the largest
	// layer drawn so (grown rounds the window's size up).
	const step = 256
	stencilFor(2*((w+step-1)/step*step), 2*((h+step-1)/step*step))
	g.prepareGlow(w, h)
	g.drawGround(w, h, panes)
	g.drawStatic(w, h, cols, cs, panes)
	g.drawFrames(w, h, panes)
	r.glow.DrawImage(r.staticGlow, nil)
	r.glow.DrawImage(r.frameGlow, nil)
	g.drawCaptions(nil, panes, true)
	g.blurGlow()
}

// compose draws the window but the glints: the video, the layers over it.
func (g *game) compose(dst *ebiten.Image, panes []cells.Pane) {
	b := dst.Bounds()
	ground := g.r.ground.SubImage(image.Rect(0, 0, b.Dx(), b.Dy())).(*ebiten.Image)
	dst.DrawImage(ground, &ebiten.DrawImageOptions{Blend: ebiten.BlendCopy})
	g.drawPanes(dst, panes)
	dst.DrawImage(g.r.static, nil)
	g.drawAvatars(dst, panes)
	dst.DrawImage(g.r.frameLayer, nil)
	g.glowOver(dst)
	g.drawCaptions(dst, panes, false)
}

// stillScreen is all the layers are drawn from: a screen that differs only
// in its video's frames needs none of them again.
type stillScreen struct {
	cells    []cells.Cell
	panes    []cells.Pane
	brackets []cells.Bracket
	avatars  []cells.Avatar
	colours  [4]color.RGBA
}

func (g *game) stillScreen(cs []cells.Cell, panes []cells.Pane) stillScreen {
	r := &g.r
	s := stillScreen{cells: cs, panes: slices.Clone(panes), brackets: g.screen.g.Brackets(), avatars: g.screen.g.Avatars(),
		colours: [4]color.RGBA{r.accent[0], r.accent[1], r.chatAccent, r.chatBrick}}
	for i := range s.panes {
		s.panes[i].Frame = 0
	}
	return s
}

func (s stillScreen) equal(o stillScreen) bool {
	return s.colours == o.colours && slices.EqualFunc(s.panes, o.panes, cells.Pane.Same) &&
		slices.EqualFunc(s.brackets, o.brackets, cells.Bracket.Equal) && slices.Equal(s.avatars, o.avatars) && slices.Equal(s.cells, o.cells)
}

func rgb(c [3]int) color.RGBA {
	return color.RGBA{byte(c[0]), byte(c[1]), byte(c[2]), 255}
}

// glows reports whether a colour is one of the accents (ours, the peer's,
// the chat's, the chat bricks' that its status text has) or the side bars'
// orange (the ping between the panes): text and shapes in them glow.
func (r *renderer) glows(c color.RGBA) bool {
	return c == r.accent[0] || c == r.accent[1] || c == r.chatAccent || c == r.chatBrick || c == hud.HazardOrange
}

// drawCells draws the backgrounds (transparent over video, and where they
// are the window's own: drawGround) as one image of a pixel per cell, then
// the shapes.
func (g *game) drawCells(dst *ebiten.Image, cols int, cs []cells.Cell, panes []cells.Pane) {
	r := &g.r
	rows := len(cs) / max(1, cols)
	if r.bgImg == nil || r.bgImg.Bounds().Dx() != cols || r.bgImg.Bounds().Dy() != rows {
		if r.bgImg != nil {
			r.bgImg.Deallocate()
		}
		r.bgImg = ebiten.NewImage(cols, rows)
		r.bgPix = make([]byte, cols*rows*4)
	}
	for i, c := range cs {
		p := r.bgPix[i*4 : i*4+4]
		if c.Video || c.Bg == cells.DefaultBg {
			p[0], p[1], p[2], p[3] = 0, 0, 0, 0
			continue
		}
		p[0], p[1], p[2], p[3] = c.Bg.R, c.Bg.G, c.Bg.B, 255
	}
	for _, v := range panes { // words over a video: on black
		if textPane(v) {
			continue
		}
		for row := max(0, v.Row); row < min(rows, v.Row+v.Rows); row++ {
			for col := max(0, v.Col); col < min(cols, v.Col+v.Cols); col++ {
				if i := row*cols + col; !cs[i].Video {
					r.bgPix[i*4+3] = 255
				}
			}
		}
	}
	r.bgImg.WritePixels(r.bgPix)
	op := &ebiten.DrawImageOptions{}
	op.Filter = ebiten.FilterNearest
	op.GeoM.Scale(float64(g.cw), float64(g.ch))
	op.GeoM.Translate(float64(g.ox), float64(g.oy))
	dst.DrawImage(r.bgImg, op)

	for i, c := range cs {
		pattern, shape := shapeOf(c)
		if !shape || pattern == 0 {
			continue
		}
		op := &ebiten.DrawImageOptions{}
		op.Filter = ebiten.FilterNearest
		op.GeoM.Scale(float64(g.cw)/cellW, float64(g.ch)/cellH)
		op.GeoM.Translate(float64(g.ox+(i%cols)*g.cw), float64(g.oy+(i/cols)*g.ch))
		op.ColorScale.ScaleWithColor(c.Fg)
		dst.DrawImage(r.shape(pattern), op)
		if r.glows(c.Fg) {
			op.GeoM.Scale(glowScale, glowScale)
			r.glow.DrawImage(r.shape(pattern), op) // the cursor
		}
	}
}

// shape returns a 4x8 white mask of a cell pattern.
func (r *renderer) shape(p uint32) *ebiten.Image {
	if img, ok := r.shapes[p]; ok {
		return img
	}
	pix := make([]byte, cellW*cellH*4)
	for i := 0; i < 32; i++ {
		if p&(1<<uint(31-i)) != 0 {
			pix[i*4], pix[i*4+1], pix[i*4+2], pix[i*4+3] = 255, 255, 255, 255
		}
	}
	img := ebiten.NewImage(cellW, cellH)
	img.WritePixels(pix)
	r.shapes[p] = img
	return img
}

// rasterize draws a frame's cells into pix (see rasterizeFrame).
func (g *game) rasterize(f *codec.TextFrame, pix []byte, w int, tint color.RGBA) {
	rasterizeFrame(g.in, f, pix, w, tint)
}

// drawText draws each cell's character in the window's font, centred in its
// row: a character a cell, as in a terminal. Digits are bold; text in an
// accent colour glows.
func (g *game) drawText(dst *ebiten.Image, cols int, cs []cells.Cell) {
	m := g.font.Metrics()
	top := (float64(g.ch) - (m.HAscent + m.HDescent)) / 2
	for i, c := range cs {
		if _, shape := shapeOf(c); shape || c.Text == "" || c.Video {
			continue
		}
		op := &text.DrawOptions{}
		x := float64(g.ox + (i%cols)*g.cw)
		width := float64(g.cw)
		if c.Wide {
			width *= 2
		}
		if adv := text.Advance(c.Text, g.font.Face()); adv > width+0.5 { // wider than its cell (🗑 in one): in its middle
			x += (width - adv) / 2
		}
		op.GeoM.Translate(x, float64(g.oy+(i/cols)*g.ch)+top)
		op.ColorScale.ScaleWithColor(c.Fg)
		bold := 0.0
		if len(c.Text) == 1 && c.Text[0] >= '0' && c.Text[0] <= '9' {
			bold = g.font.BoldShift()
		}
		g.drawChar(dst, c.Text, op, bold)
		if g.r.glows(c.Fg) {
			g.glowText(c.Text, op, bold, textGlow)
		}
	}
}

// drawChar draws s placed by op and, to look bold as bitmap fonts do, again
// bold pixels to the right (0: not bold).
func (g *game) drawChar(dst *ebiten.Image, s string, op *text.DrawOptions, bold float64) {
	text.Draw(dst, s, g.font.Face(), op)
	if bold > 0 {
		o := *op
		o.GeoM.Translate(bold, 0)
		text.Draw(dst, s, g.font.Face(), &o)
	}
}

// textGlow is how strongly text glows: the five copies of glowText add up
// to about this in the middle of a stroke, less round it.
const textGlow = 0.3

// glowText draws text (placed by op, at the window's scale) into the glow
// layer, thickened by drawing it a little shifted every way, each copy at
// strength k: thin letters at half the resolution would leave almost
// nothing to blur.
func (g *game) glowText(s string, op *text.DrawOptions, bold float64, k float32) {
	for _, d := range [][2]float64{{0, 0}, {-0.7, 0}, {0.7, 0}, {0, -0.7}, {0, 0.7}} {
		o := *op
		o.ColorScale.Scale(k, k, k, k)
		o.GeoM.Scale(glowScale, glowScale)
		o.GeoM.Translate(d[0], d[1])
		g.drawChar(g.r.glow, s, &o, bold*glowScale)
	}
}

// brickColour is the bricks' colour on a frame of colour c (Input.Brick):
// one that stands out from it.
func (g *game) brickColour(c color.RGBA) color.RGBA {
	if g.in.Brick == nil {
		return c
	}
	return rgb(g.in.Brick([3]int{int(c.R), int(c.G), int(c.B)}))
}

// animateEvery is the shortest time between frames drawn only for the
// bricks (30 per second).
const animateEvery = 33 * time.Millisecond

// animateSlack: a tick as much early draws all the same, else the next one
// would, and every other be lost.
const animateSlack = 5 * time.Millisecond

// drawStatic redraws the cells and the text into their own layer (and
// their glow into its own): a frame where only the video changed just lays
// it over the video.
func (g *game) drawStatic(w, h, cols int, cs []cells.Cell, panes []cells.Pane) {
	r := &g.r
	gw, gh := r.glow.Bounds().Dx(), r.glow.Bounds().Dy()
	r.static = grown(r.static, w, h)
	r.staticGlow = grown(r.staticGlow, gw, gh)
	r.static.Clear()
	r.staticGlow.Clear()
	glow := r.glow
	r.glow = r.staticGlow // their glow goes to its own layer
	g.drawCells(r.static, cols, cs, panes)
	g.drawDots(r.static, cols, cs, panes) // under the text (dots.go)
	g.drawText(r.static, cols, cs)
	g.clipPanes(panes)
	g.drawBrackets(r.static)
	r.glow = glow
}

// glowScale is the size of the glow layer against the window: it is only
// ever seen blurred, so half the resolution (a quarter of the pixels) does.
const glowScale = 0.5

// prepareGlow clears the glow layer, sized to the window.
func (g *game) prepareGlow(w, h int) {
	r := &g.r
	gw, gh := max(1, int(float64(w)*glowScale)), max(1, int(float64(h)*glowScale))
	if r.glow == nil || r.glow.Bounds().Dx() != gw || r.glow.Bounds().Dy() != gh {
		if r.glow != nil {
			r.glow.Deallocate()
			r.blurTmp.Deallocate()
			r.blurred.Deallocate()
		}
		r.glow = newLayer(gw, gh)
		r.blurTmp = newLayer(gw, gh)
		r.blurred = newLayer(gw, gh)
	}
	r.glow.Clear()
}

// glowSource blurs an image along Dir with a Gaussian of glowSigma pixels
// (of the glow layer, half the window's).
const glowSource = `//kage:unit pixels
package main

var Dir vec2

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	const sigma = 3.0
	var sum vec4
	wsum := 0.0
	for i := -9; i <= 9; i++ {
		w := exp(-float(i*i) / (2.0 * sigma * sigma))
		sum += imageSrc0At(src+Dir*float(i)) * w
		wsum += w
	}
	return sum / wsum
}
`

// glowStrength is how bright the halo is added.
const glowStrength = 1.6

var glowShader *ebiten.Shader

// blurGlow blurs the glow layer across and down.
func (g *game) blurGlow() {
	r := &g.r
	if glowShader == nil {
		sh, err := ebiten.NewShader([]byte(glowSource))
		if err != nil {
			panic(err)
		}
		glowShader = sh
	}
	w, h := r.glow.Bounds().Dx(), r.glow.Bounds().Dy()
	pass := func(to, from *ebiten.Image, dx, dy float32) {
		to.Clear()
		op := &ebiten.DrawRectShaderOptions{Uniforms: map[string]any{"Dir": []float32{dx, dy}}}
		op.Images[0] = from
		to.DrawRectShader(w, h, glowShader, op)
	}
	pass(r.blurTmp, r.glow, 1, 0)
	pass(r.blurred, r.blurTmp, 0, 1)
}

// glowOver adds the glow, blurred, on top of dst.
func (g *game) glowOver(dst *ebiten.Image) {
	r := &g.r
	w, h := r.blurred.Bounds().Dx(), r.blurred.Bounds().Dy()
	op := &ebiten.DrawImageOptions{}
	op.Filter = ebiten.FilterLinear
	op.Blend = ebiten.BlendLighter
	op.GeoM.Scale(float64(dst.Bounds().Dx())/float64(w), float64(dst.Bounds().Dy())/float64(h))
	op.ColorScale.Scale(glowStrength, glowStrength, glowStrength, glowStrength)
	dst.DrawImage(r.blurred, op)
}

// drawAvatars draws the people's pictures on the home screen's rows (each
// made once for its key, size and colour). The screen's lock is held.
func (g *game) drawAvatars(dst *ebiten.Image, panes []cells.Pane) {
	r := &g.r
	avatars := g.screen.g.Avatars()
	seen := map[string]bool{} // the pictures dressed here: the others' suits go
	defer func() {
		for key, d := range r.pictures {
			if !seen[key] {
				d.free()
				delete(r.pictures, key)
			}
		}
	}()
	if len(avatars) == 0 {
		return
	}
	if r.avatars == nil || len(r.avatars) > 256 {
		for _, im := range r.avatars {
			im.Deallocate()
		}
		r.avatars = map[string]*ebiten.Image{}
	}
	for _, a := range avatars {
		b := avatarBox(a, g.cw, g.ch, g.ox, g.oy)
		margin := g.ch // the neon's
		as := suit{edge: a.Edge, round: a.Round, shine: a.Shine, whole: true}
		as.shine.Noise = 0              // it is made so (avatarPicture)
		if as.shine != (look.Shine{}) { // whole: cut as it is dressed
			a.Edge, a.Round, a.Shine = look.Edge{}, 0, look.Shine{Noise: a.Shine.Noise}
		}
		key := fmt.Sprintf("%s|%t|%s|%dx%d|%d|%v|%v|%v", a.Key, a.PaneQR, a.Initials, b.Dx(), b.Dy(), a.Round, a.Colour, a.Edge, a.Shine.Noise)
		im := r.avatars[key]
		if im == nil {
			im = ebiten.NewImageFromImage(avatarPicture(g.in, a, b.Dx(), b.Dy(), g.ch))
			r.avatars[key] = im
		}
		var neon *ebiten.Image
		if as.shine != (look.Shine{}) {
			seen[key] = true
			d := r.pictures[key]
			if d == nil {
				d = &dressed{}
				if r.pictures == nil {
					r.pictures = map[string]*dressed{}
				}
				r.pictures[key] = d
			}
			im, neon = d.put(im, 1, as, b.Size(), margin)
		}
		p, ok := paneOf(a, panes)
		if !ok {
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(float64(b.Min.X), float64(b.Min.Y))
			dst.DrawImage(im, op)
			drawNeon(dst, neon, float64(b.Min.X), float64(b.Min.Y), b.Size(), margin)
			continue
		}
		// Cut to its column's frame's inner line, as the video is.
		vs, is := polygon(g.paneFrame(p).Inner)
		for i := range vs {
			vs[i].SrcX, vs[i].SrcY = vs[i].DstX-float32(b.Min.X), vs[i].DstY-float32(b.Min.Y)
			vs[i].ColorR, vs[i].ColorG, vs[i].ColorB, vs[i].ColorA = 1, 1, 1, 1
		}
		dst.DrawTriangles(vs, is, im, &ebiten.DrawTrianglesOptions{FillRule: ebiten.FillRuleNonZero, Address: ebiten.AddressClampToZero})
		drawNeon(dst, neon, float64(b.Min.X), float64(b.Min.Y), b.Size(), margin)
	}
}

// freePictures lets the large pictures' suits go.
func (r *renderer) freePictures() {
	for key, d := range r.pictures {
		d.free()
		delete(r.pictures, key)
	}
}
