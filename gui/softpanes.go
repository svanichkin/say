package gui

import (
	"fmt"
	"github.com/svanichkin/say/cells"
	"image"
	"image/color"
	"image/draw"
	"math"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/codec"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/vector"
)

// softPixels lays the window's picture over the software renderer's cells
// (softRenderer), as the window elsewhere draws it: the video panes as
// pictures at their own resolution, fitted and cut to their frames' inner
// line; over them and the cells the HUD (package hud: the frames, the
// window's border, the brackets, with their glow); and the captions on
// their plates. The HUD is drawn again only when the layout changes (a
// caption's plate follows its length, not its text); a new video frame
// recomposes its pane only.
type softPixels struct {
	layers  *sceneLayers
	in      Input
	font    *softFont
	cw, ch  int
	w, h    int
	out     []byte // as softRenderer's pixels: blue, green, red
	key     string
	ground  []uint8     // behind everything, a grey a pixel (waveGround)
	overlay *image.RGBA // the HUD, premultiplied, transparent elsewhere
	light   []byte      // its glow, added as light (red, green, blue)
	glow    softGlow    // the text's glow
	panes   map[[2]int]*softPane
	avatars []softAvatar // the people's pictures in the columns' cells

	// The HUD's parts, drawn once each (hudLayers): the window's border
	// and the brackets, and each frame by its look.
	backKey   string
	back      *image.RGBA
	backLight []byte
	huds      map[string]*paneHUD
	drawn     uint64 // HUDs laid out so far
}

// paneHUD is a frame drawn once for its look (hud.PaneLight) wherever its
// pane is: the menus' columns slide, their frames move by whole cells and
// are only placed anew.
type paneHUD struct {
	at    image.Point // the pane's corner, in pixels, where it was drawn
	img   *image.RGBA
	light []float32
	used  uint64 // the HUD it was last in (softPixels.drawn)
}

// hudKept is how many frames' looks are kept at most; past it, those not
// in the last hudKept HUDs are dropped.
const hudKept = 32

// softAvatar is an avatar drawn: where, and its picture (premultiplied).
type softAvatar struct {
	neon *image.RGBA // round it (nil: none)
	a    cells.Avatar
	box  image.Rectangle
	pic  *image.RGBA
}

type softPane struct {
	outer   []hud.Pt
	fade    *image.Alpha
	shine   look.Shine  // what video and neon were made with
	neon    *image.RGBA // over the picture, wider (nil: none)
	p       cells.Pane
	bounds  image.Rectangle // the pane's cells, in pixels
	mask    *image.Alpha    // inside the frame's inner line, over bounds
	label   image.Rectangle // the caption's plate
	labelAt image.Point     // where the caption's first cell is
	colour  color.RGBA
	frame   *codec.TextFrame // the picture shown
	video   []byte           // it rasterised (RGBA, vw x vh)
	vw, vh  int
	scanned bool            // the effect's pattern is in video already
	place   image.Rectangle // where the picture goes in the pane
	dotBox  image.Rectangle // a text window's: the box round its inner line (dots.go)
	dotMask *image.Alpha    // inside the inner line, over dotBox
}

func newSoftPixels(in Input, f *softFont, cw, ch int) *softPixels {
	return &softPixels{in: in, font: f, cw: cw, ch: ch, panes: map[[2]int]*softPane{}}
}

// update composes the picture over base (whose changed rectangles are
// baseDirty) and returns the rectangles of out that changed.
func (s *softPixels) update(base *softRenderer, panes []cells.Pane, brackets []cells.Bracket, avatars []cells.Avatar, baseDirty []image.Rectangle) []image.Rectangle {
	full := false
	if s.w != base.w || s.h != base.h {
		s.w, s.h = base.w, base.h
		if s.layers == nil {
			s.out = make([]byte, s.w*s.h*softBytes)
		}
		full = true
	}
	self, peer := [3]int{0, 255, 128}, [3]int{255, 128, 0}
	if s.in.Self != nil {
		self = s.in.Self()
	}
	if s.in.Peer != nil {
		peer = s.in.Peer()
	}
	chat := self
	if s.in.Chat != nil {
		chat = s.in.Chat()
	}
	selfSeed, peerSeed, chatSeed := uint64(1), uint64(2), uint64(3)
	if s.in.Seeds != nil {
		selfSeed, peerSeed, chatSeed = s.in.Seeds()
	}
	gr := hud.Grid{CW: s.cw, CH: s.ch}

	// The HUD, when the layout changed.
	scene := hud.Scene{Border: true, BorderSeed: selfSeed}
	for _, p := range panes {
		c, seed := self, selfSeed
		switch {
		case p.Menu:
			c, seed = [3]int{int(p.Colour.R), int(p.Colour.G), int(p.Colour.B)}, p.Seed
		case p.Chat:
			c, seed = chat, chatSeed
		case p.Remote:
			c, seed = peer, peerSeed
		}
		scene.Panes = append(scene.Panes, hud.Pane{
			Rect: hud.Rect{Row: p.Row, Col: p.Col, Cols: p.Cols, Rows: p.Rows}, Remote: p.Remote, Chat: p.Chat,
			Colour: color.RGBA{uint8(c[0]), uint8(c[1]), uint8(c[2]), 255}, Seed: seed,
			Caption: strings.Repeat("0", utf8.RuneCountInString(p.Caption)), // the plate follows the length
			Divider: p.Divider, Dashes: p.Dashes, Content: p.Content, Round: p.Round,
		})
		last := &scene.Panes[len(scene.Panes)-1]
		if p.Formed() {
			last.Form = frameForm(p)
		}
		if p.Neon() {
			last.Neon, last.Colour = true, look.HueColour(p.Shine.Hue)
		}
	}
	for _, b := range brackets {
		scene.Brackets = append(scene.Brackets, hud.Bracket{Row: b.Row, Col: b.Col, Cols: b.Cols, Spans: b.Spans})
	}
	if key := fmt.Sprintf("%dx%d %+v", s.w, s.h, scene); key != s.key {
		s.key = key
		s.overlay, s.light = s.hudLayers(scene, gr)
		s.layout(gr, scene, panes)
		var frames []hud.Frame
		for _, p := range scene.Panes {
			frames = append(frames, p.Frame(gr))
		}
		s.ground = waveGround(s.w, s.h, s.cw, frames)
		full = true
	}

	var dirty []image.Rectangle
	if full || len(baseDirty) > 0 {
		// The cells changed: their glow too, round them.
		s.buildGlow(base)
	}
	if full {
		dirty = []image.Rectangle{image.Rect(0, 0, s.w, s.h)}
	} else {
		reach := glowReach()
		for _, r := range baseDirty {
			dirty = append(dirty, r.Inset(-reach))
		}
	}
	dirty = append(dirty, s.newAvatars(avatars)...)
	// New pictures and captions.
	for _, p := range panes {
		sp := s.panes[[2]int{p.Row, p.Col}]
		if sp == nil {
			continue
		}
		if sp.p.Caption != p.Caption {
			sp.p.Caption = p.Caption
			dirty = append(dirty, sp.label)
		}
		if p.Chat || p.Menu || s.in.Frame == nil {
			continue
		}
		f := s.in.Frame(p.Frame)
		if f == nil || f.Cols <= 0 || f.Rows <= 0 {
			// A pane can outlive its source. Retire the old picture and any
			// glow outside its bounds before composing the empty pane.
			if sp.frame != nil {
				dirty = append(dirty, sp.place)
				if sp.neon != nil {
					dirty = append(dirty, sp.neon.Rect)
				}
				sp.frame, sp.video, sp.fade, sp.neon = nil, nil, nil, nil
				sp.place = image.Rectangle{}
				sp.scanned = false
			}
			continue
		}
		if f == sp.frame && sp.p.Edge == p.Edge && sp.shine == p.Shine && (p.Shine.Neon == 0 || sp.neon != nil) && (!cutHere(p) || sp.fade != nil) {
			continue
		}
		sp.frame = f
		sp.vw, sp.vh = f.Cols*cellW, f.Rows*cellH
		if s.layers != nil || len(sp.video) != sp.vw*sp.vh*4 {
			sp.video = make([]byte, sp.vw*sp.vh*4)
		}
		rasterizeFrame(s.in, f, sp.video, sp.vw, s.tint(p))
		// Fitted to the pane, centred, as the window elsewhere places it.
		k := math.Min(float64(sp.bounds.Dx())/float64(sp.vw), float64(sp.bounds.Dy())/float64(sp.vh))
		w, h := int(float64(sp.vw)*k), int(float64(sp.vh)*k)
		at := sp.bounds.Min.Add(image.Pt((sp.bounds.Dx()-w)/2, (sp.bounds.Dy()-h)/2))
		sp.place = image.Rectangle{at, at.Add(image.Pt(w, h))}
		// In this order: the effect's pattern on the picture, its colours
		// moved apart, cut to the form with the edge's fading (compose). The
		// pattern is in the screen's pixels, so the picture is made as large
		// as it is shown; with the colours together compose lays it.
		sp.scanned = false
		if p.Shine.Noise > 0 && w > 0 && h > 0 { // as large as it is shown too, and with no pattern over it
			src := &image.RGBA{Pix: sp.video, Stride: sp.vw * 4, Rect: image.Rect(0, 0, sp.vw, sp.vh)}
			sp.video, sp.vw, sp.vh, sp.scanned = look.Noised(src, w, h, p.Shine.Noise).Pix, w, h, true
		} else if sc, ok := currentScan(); ok && p.Shine.Split > 0 && w > 0 && h > 0 {
			sp.video, sp.vw, sp.vh, sp.scanned = s.scanPicture(sp, sc), w, h, true
		}
		look.Split(sp.video, sp.vw, sp.vh, p.Shine.By(sp.vw), p.Shine.SplitHue)
		if !cutHere(p) {
			sp.fade = nil
		} else if sp.fade == nil || sp.p.Edge != p.Edge || sp.fade.Rect != sp.place {
			sp.fade = image.NewAlpha(sp.place)
			p.Edge.Each(w, h, p.Round, func(x, y int, a byte) { sp.fade.Pix[y*sp.fade.Stride+x] = a })
		}
		if sp.neon == nil || sp.shine != p.Shine || sp.p.Edge != p.Edge || sp.neon.Rect != sp.place.Inset(-s.ch) {
			if sp.neon != nil {
				dirty = append(dirty, sp.neon.Rect)
			}
			if sp.neon = softNeon(p.Edge, p.Round, p.Shine, sp.place, s.ch); sp.neon != nil {
				dirty = append(dirty, sp.neon.Rect)
			}
		}
		sp.p.Edge, sp.shine = p.Edge, p.Shine
		dirty = append(dirty, sp.bounds)
	}
	if s.layers != nil {
		if len(dirty) > 0 {
			s.layers.update(s, base, full, len(baseDirty) > 0)
		}
		return dirty
	}
	bounds := image.Rect(0, 0, s.w, s.h)
	for i, r := range dirty {
		dirty[i] = r.Intersect(bounds)
		s.compose(base, dirty[i])
	}
	return dirty
}

// hudLayers is the HUD of scene, as hud.RenderLight draws it: the border
// and the brackets drawn when they change, each frame from its look's.
func (s *softPixels) hudLayers(scene hud.Scene, gr hud.Grid) (*image.RGBA, []byte) {
	back := hud.Scene{Border: scene.Border, BorderSeed: scene.BorderSeed, Brackets: scene.Brackets}
	if key := fmt.Sprintf("%dx%d %+v", s.w, s.h, back); key != s.backKey {
		s.backKey = key
		s.back, s.backLight = hud.RenderLight(back, gr, s.w, s.h, hud.WindowGlow)
	}
	overlay := &image.RGBA{Pix: slices.Clone(s.back.Pix), Stride: s.back.Stride, Rect: s.back.Rect}
	light := slices.Clone(s.backLight)
	if s.huds == nil {
		s.huds = map[string]*paneHUD{}
	}
	s.drawn++
	for _, p := range scene.Panes {
		corner := image.Pt(gr.OX+p.Col*gr.CW, gr.OY+p.Row*gr.CH)
		shape := p
		shape.Row, shape.Col = 0, 0
		key := fmt.Sprintf("%d %d %+v", gr.CW, gr.CH, shape)
		h := s.huds[key]
		if h == nil {
			img, l := hud.PaneLight(p, gr, hud.WindowGlow)
			h = &paneHUD{at: corner, img: img, light: l}
			s.huds[key] = h
		}
		h.used = s.drawn
		img := &image.RGBA{Pix: h.img.Pix, Stride: h.img.Stride, Rect: h.img.Rect.Add(corner.Sub(h.at))}
		r := img.Rect.Intersect(overlay.Rect)
		if r.Empty() {
			continue
		}
		draw.Draw(overlay, r, img, r.Min, draw.Over)
		for y := r.Min.Y; y < r.Max.Y; y++ {
			add := h.light[((y-img.Rect.Min.Y)*img.Rect.Dx()+r.Min.X-img.Rect.Min.X)*3:][:r.Dx()*3]
			out := light[(y*s.w+r.Min.X)*3:][:r.Dx()*3]
			for i, a := range add {
				if a != 0 {
					out[i] = byte(min(1, float32(out[i])/255+a)*255 + 0.5)
				}
			}
		}
	}
	if len(s.huds) > hudKept {
		for k, h := range s.huds {
			if s.drawn-h.used >= hudKept {
				delete(s.huds, k)
			}
		}
	}
	return overlay, light
}

// cutHere reports whether p's picture is cut to its form by itself, not by
// its frame's inner line: the edge fades or is no rectangle's, or the frame
// is the neon's (cells.Pane.Formed: it goes round the form and cuts nothing).
func cutHere(p cells.Pane) bool { return p.Edge.On() || p.Neon() && p.Round > 0 }

// scanPicture is sp's picture as large as its place, sc's pattern on it.
func (s *softPixels) scanPicture(sp *softPane, sc effectScan) []byte {
	w, h := sp.place.Dx(), sp.place.Dy()
	out := make([]byte, w*h*4)
	step, row, size := dotGrid(s.cw)
	lift := int(sc.dots * 256)
	for y := range h {
		keep := 256
		if sc.dots == 0 && y%sc.period < sc.dark {
			keep = int(256 * (1 - scanAlpha(sc, y%sc.period)))
		}
		for x := range w {
			v := sp.video[(y*sp.vh/h*sp.vw+x*sp.vw/w)*4:]
			dot := sc.dots > 0 && dotAt(sp.place.Min.X+x, sp.place.Min.Y+y, step, row, size)
			o := (y*w + x) * 4
			for i := range 3 {
				c := int(v[i]) * keep >> 8
				if dot { // toward mid grey
					c += (128 - c) * lift >> 8
				}
				out[o+i] = byte(c)
			}
			out[o+3] = 255
		}
	}
	return out
}

// frameForm is the form p's frame goes round (none: round its rectangle).
func frameForm(p cells.Pane) look.Edge {
	if !p.Formed() {
		return look.Edge{}
	}
	return p.Edge.Bare()
}

// tint is whose picture p is, in colour: a black and white one's.
func (s *softPixels) tint(p cells.Pane) color.RGBA {
	c := [3]int{0, 255, 128}
	if p.Remote {
		c = [3]int{255, 128, 0}
		if s.in.Peer != nil {
			c = s.in.Peer()
		}
	} else if s.in.Self != nil {
		c = s.in.Self()
	}
	return color.RGBA{uint8(c[0]), uint8(c[1]), uint8(c[2]), 255}
}

// layout finds each pane's place, inner line and caption plate.
func (s *softPixels) layout(gr hud.Grid, scene hud.Scene, panes []cells.Pane) {
	old := s.panes
	s.panes = map[[2]int]*softPane{}
	for i, p := range panes {
		hp := scene.Panes[i]
		fr := hp.Frame(gr)
		sp := &softPane{p: p, colour: hp.Colour, outer: fr.Outer,
			bounds: image.Rect(p.Col*s.cw, p.Row*s.ch, (p.Col+p.Cols)*s.cw, (p.Row+p.Rows)*s.ch)}
		if o := old[[2]int{p.Row, p.Col}]; o != nil && o.bounds == sp.bounds && !p.Menu && !p.Chat && o.p.Remote == p.Remote {
			sp.frame, sp.video, sp.vw, sp.vh, sp.place = o.frame, o.video, o.vw, o.vh, o.place
			sp.shine, sp.scanned = o.shine, o.scanned
		}
		sp.mask = polygonMask(fr.Inner, sp.bounds) // what is inside is cut to the inner line (the video, a menu's cells)
		if textPane(p) {                           // the dots behind the text, to the inner line
			sp.dotBox = polyBounds(fr.Inner).Intersect(image.Rect(0, 0, s.w, s.h))
			sp.dotMask = polygonMask(fr.Inner, sp.dotBox)
		}
		if fr.Label != nil {
			sp.label = polygonBounds(fr.Label).Intersect(image.Rect(0, 0, s.w, s.h))
			sp.labelAt = image.Pt(int(math.Round(fr.LabelX)), int(math.Round(fr.LabelY)))
		}
		s.panes[[2]int{p.Row, p.Col}] = sp
	}
}

// compose redraws out in r: the cells, the pictures in their frames, the
// HUD over them, the captions on their plates.
func (s *softPixels) compose(base *softRenderer, r image.Rectangle) {
	if r.Empty() {
		return
	}
	var in []*softPane
	for _, sp := range s.panes {
		if sp.bounds.Overlaps(r) || sp.label.Overlaps(r) {
			in = append(in, sp)
		}
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		o := (y*s.w + r.Min.X) * softBytes
		copy(s.out[o:o+r.Dx()*softBytes], base.pix[o:o+r.Dx()*softBytes])
		for x := r.Min.X; x < r.Max.X; x, o = x+1, o+softBytes {
			if v := s.ground[y*s.w+x]; v != 0 && s.out[o] == cells.DefaultBg.B && s.out[o+1] == cells.DefaultBg.G && s.out[o+2] == cells.DefaultBg.R {
				s.out[o], s.out[o+1], s.out[o+2] = v, v, v
			}
		}
	}
	step, row, size := dotGrid(s.cw)
	for _, sp := range s.panes { // the text windows' dots, on the background only
		if sp.dotMask == nil {
			continue
		}
		dr := sp.dotBox.Intersect(r)
		for y := dr.Min.Y; y < dr.Max.Y; y++ {
			for x := dr.Min.X; x < dr.Max.X; x++ {
				if !dotAt(x, y, step, row, size) || sp.dotMask.Pix[(y-sp.dotBox.Min.Y)*sp.dotMask.Stride+x-sp.dotBox.Min.X] != 255 {
					continue
				}
				o := (y*s.w + x) * softBytes
				if s.out[o] == cells.DefaultBg.B && s.out[o+1] == cells.DefaultBg.G && s.out[o+2] == cells.DefaultBg.R {
					g := paneDotGrey(sp.p)
					s.out[o], s.out[o+1], s.out[o+2] = g, g, g
				}
			}
		}
	}
	for _, sp := range in {
		if sp.mask != nil {
			// What is inside a frame cut to its inner line, as the video
			// is: the cells past it are the background's.
			pr := sp.bounds.Intersect(r)
			for y := pr.Min.Y; y < pr.Max.Y; y++ {
				for x := pr.Min.X; x < pr.Max.X; x++ {
					m := int(sp.mask.Pix[(y-sp.bounds.Min.Y)*sp.mask.Stride+x-sp.bounds.Min.X])
					if m == 255 {
						continue
					}
					o := (y*s.w + x) * softBytes
					v := s.ground[y*s.w+x]
					s.out[o] = blend(v, s.out[o], m)
					s.out[o+1] = blend(v, s.out[o+1], m)
					s.out[o+2] = blend(v, s.out[o+2], m)
				}
			}
		}
		if sp.p.Menu {
			continue
		}
		if sp.video == nil || sp.mask == nil {
			continue
		}
		pr := sp.place.Intersect(r)
		sc, scanOn := currentScan()
		scanOn = scanOn && !sp.scanned
		step, row, size := dotGrid(s.cw)
		lift := int(sc.dots * 256)
		for y := pr.Min.Y; y < pr.Max.Y; y++ {
			vy := (y - sp.place.Min.Y) * sp.vh / sp.place.Dy()
			// The effect's scan lines, in the screen's pixels.
			keep := 256
			if scanOn && sc.dots == 0 && (y-sp.place.Min.Y)%sc.period < sc.dark {
				keep = int(256 * (1 - scanAlpha(sc, (y-sp.place.Min.Y)%sc.period)))
			}
			for x := pr.Min.X; x < pr.Max.X; x++ {
				m := int(sp.mask.Pix[(y-sp.bounds.Min.Y)*sp.mask.Stride+x-sp.bounds.Min.X])
				if sp.fade != nil {
					m = (m*int(sp.fade.AlphaAt(x, y).A) + 127) / 255
				}
				if m == 0 {
					continue
				}
				vx := (x - sp.place.Min.X) * sp.vw / sp.place.Dx()
				v := sp.video[(vy*sp.vw+vx)*4:]
				c := [3]int{int(v[2]) * keep >> 8, int(v[1]) * keep >> 8, int(v[0]) * keep >> 8}
				if scanOn && sc.dots > 0 && dotAt(x, y, step, row, size) { // the grid's dot: toward mid grey
					for i := range c {
						c[i] += (128 - c[i]) * lift >> 8
					}
				}
				o := (y*s.w + x) * softBytes
				s.out[o] = blend(s.out[o], byte(c[0]), m)
				s.out[o+1] = blend(s.out[o+1], byte(c[1]), m)
				s.out[o+2] = blend(s.out[o+2], byte(c[2]), m)
			}
		}
	}
	for _, sp := range s.panes {
		s.layNeon(sp.neon, r)
	}
	s.composeAvatars(r)
	if s.overlay != nil {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			ov := s.overlay.Pix[y*s.overlay.Stride+r.Min.X*4:]
			o := (y*s.w + r.Min.X) * softBytes
			for x := 0; x < r.Dx(); x++ {
				a := int(ov[x*4+3])
				if a != 0 {
					inv := 255 - a
					s.out[o] = uint8(int(ov[x*4+2]) + int(s.out[o])*inv/255)
					s.out[o+1] = uint8(int(ov[x*4+1]) + int(s.out[o+1])*inv/255)
					s.out[o+2] = uint8(int(ov[x*4]) + int(s.out[o+2])*inv/255)
				}
				o += softBytes
			}
		}
	}
	for _, sp := range in {
		if sp.label.Overlaps(r) && sp.p.Caption != "" {
			s.caption(sp, r)
		}
	}
	s.addLight(r)
}

// caption writes a pane's caption on its plate, nearly white (a neon
// sign: white letters, the glow round them in the frame's colour).
func (s *softPixels) caption(sp *softPane, clip image.Rectangle) {
	s.captionPixels(sp, clip, func(px, py int, c color.RGBA, a int) {
		o := (py*s.w + px) * softBytes
		s.out[o] = blend(s.out[o], c.B, a)
		s.out[o+1] = blend(s.out[o+1], c.G, a)
		s.out[o+2] = blend(s.out[o+2], c.R, a)
	})
}

func (s *softPixels) captionPixels(sp *softPane, clip image.Rectangle, put func(int, int, color.RGBA, int)) {
	c := sp.colour
	c = color.RGBA{c.R + uint8(float64(255-c.R)*0.75), c.G + uint8(float64(255-c.G)*0.75), c.B + uint8(float64(255-c.B)*0.75), 255}
	clip = clip.Intersect(sp.label)
	x := sp.labelAt.X
	for _, r := range sp.p.Caption {
		g := s.font.glyph(string(r))
		if g != nil {
			b := g.mask.Bounds()
			for y := 0; y < b.Dy(); y++ {
				py := sp.labelAt.Y + g.at.Y + y
				for gx := 0; gx < b.Dx(); gx++ {
					px := x + g.at.X + gx
					if !image.Pt(px, py).In(clip) {
						continue
					}
					a := int(g.mask.Pix[y*g.mask.Stride+gx])
					if a == 0 {
						continue
					}
					put(px, py, c, a)
				}
			}
		}
		x += s.cw
	}
}

// polygonMask rasterises poly (pixel coordinates) into a mask over bounds.
func polygonMask(poly []hud.Pt, bounds image.Rectangle) *image.Alpha {
	mask := image.NewAlpha(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	if len(poly) < 3 || bounds.Empty() {
		return mask
	}
	ras := vector.NewRasterizer(bounds.Dx(), bounds.Dy())
	ras.DrawOp = xdraw.Src
	at := func(p hud.Pt) (float32, float32) {
		return float32(p[0]) - float32(bounds.Min.X), float32(p[1]) - float32(bounds.Min.Y)
	}
	ras.MoveTo(at(poly[0]))
	for _, p := range poly[1:] {
		ras.LineTo(at(p))
	}
	ras.ClosePath()
	ras.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	return mask
}

func polygonBounds(poly []hud.Pt) image.Rectangle {
	if len(poly) == 0 {
		return image.Rectangle{}
	}
	x0, y0, x1, y1 := poly[0][0], poly[0][1], poly[0][0], poly[0][1]
	for _, p := range poly[1:] {
		x0, y0 = math.Min(x0, p[0]), math.Min(y0, p[1])
		x1, y1 = math.Max(x1, p[0]), math.Max(y1, p[1])
	}
	return image.Rect(int(math.Floor(x0)), int(math.Floor(y0)), int(math.Ceil(x1)), int(math.Ceil(y1)))
}

// rowsOf returns out's pixels in rect, row after row, as /dev/draw loads
// them.
func (s *softPixels) rowsOf(rect image.Rectangle) []byte {
	out := make([]byte, 0, rect.Dx()*rect.Dy()*softBytes)
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		o := (y*s.w + rect.Min.X) * softBytes
		out = append(out, s.out[o:o+rect.Dx()*softBytes]...)
	}
	return out
}

// newAvatars keeps the avatars on the screen, their pictures made again
// only for new ones; it returns where they changed.
func (s *softPixels) newAvatars(avatars []cells.Avatar) []image.Rectangle {
	sort.Slice(avatars, func(i, j int) bool {
		return avatars[i].Row < avatars[j].Row || avatars[i].Row == avatars[j].Row && avatars[i].Col < avatars[j].Col
	})
	same := len(avatars) == len(s.avatars)
	for i := 0; same && i < len(avatars); i++ {
		same = avatars[i] == s.avatars[i].a
	}
	if same {
		return nil
	}
	var dirty []image.Rectangle
	// Found by their looks, not their places: the columns slide, the
	// pictures only move.
	old := map[cells.Avatar][]softAvatar{}
	for _, sa := range s.avatars {
		k := avatarLook(sa.a)
		old[k] = append(old[k], sa)
		dirty = append(dirty, sa.seen())
	}
	s.avatars = s.avatars[:0]
	for _, a := range avatars {
		var sa softAvatar
		box := avatarBox(a, s.cw, s.ch, 0, 0)
		if was := old[avatarLook(a)]; len(was) > 0 {
			sa, old[avatarLook(a)] = was[0], was[1:]
			d := box.Min.Sub(sa.box.Min)
			if sa.neon != nil {
				sa.neon = &image.RGBA{Pix: sa.neon.Pix, Stride: sa.neon.Stride, Rect: sa.neon.Rect.Add(d)}
			}
			sa.a, sa.box = a, box
		} else {
			sa.a, sa.box = a, box
			sa.pic = avatarPicture(s.in, a, box.Dx(), box.Dy(), s.ch)
			sa.neon = softNeon(a.Edge, a.Round, a.Shine, box, s.ch)
		}
		s.avatars = append(s.avatars, sa)
		dirty = append(dirty, sa.seen())
	}
	return dirty
}

// avatarLook is a without its place: what its picture is made of.
func avatarLook(a cells.Avatar) cells.Avatar {
	a.Row, a.Col = 0, 0
	return a
}

// composeAvatars lays the avatars in r over the cells, each cut to its
// column's frame's inner line as the cells are (under the HUD).
func (s *softPixels) composeAvatars(r image.Rectangle) {
	for _, sa := range s.avatars {
		defer s.layNeon(sa.neon, r) // over them all
		dr := sa.box.Intersect(r).Intersect(image.Rect(0, 0, s.w, s.h))
		if dr.Empty() {
			continue
		}
		var mask *image.Alpha
		var bounds image.Rectangle
		for _, p := range s.panes {
			if inPane(sa.a, p.p) {
				mask, bounds = p.mask, p.bounds
				if sa.a.PaneQR && p.dotMask != nil {
					// The background mask reaches the inner line, including
					// the half rows above and below the menu cells.
					mask, bounds = p.dotMask, p.dotBox
				}
				break
			}
		}
		if mask != nil {
			dr = dr.Intersect(bounds)
		}
		for y := dr.Min.Y; y < dr.Max.Y; y++ {
			for x := dr.Min.X; x < dr.Max.X; x++ {
				m := 255
				if mask != nil {
					m = int(mask.Pix[(y-bounds.Min.Y)*mask.Stride+x-bounds.Min.X])
				}
				c := sa.pic.Pix[sa.pic.PixOffset(x-sa.box.Min.X, y-sa.box.Min.Y):]
				a := int(c[3]) * m / 255
				if a == 0 {
					continue
				}
				// premultiplied: over is c + dst*(1-a), cut by the mask's m
				o := (y*s.w + x) * softBytes
				for i, k := range [3]int{2, 1, 0} {
					s.out[o+i] = uint8(int(c[k])*m/255 + int(s.out[o+i])*(255-a)/255)
				}
			}
		}
	}
}

// seen is where the avatar is drawn, its neon too.
func (sa softAvatar) seen() image.Rectangle {
	if sa.neon != nil {
		return sa.neon.Rect
	}
	return sa.box
}

// softNeon is the neon round a picture at box, margin wider on each side
// (nil: none), standing still.
func softNeon(edge look.Edge, round int, shine look.Shine, box image.Rectangle, margin int) *image.RGBA {
	if shine.Neon == 0 || box.Empty() {
		return nil
	}
	neon := image.NewRGBA(box.Inset(-margin))
	edge.Glow(neon.Pix, neon.Rect.Dx(), neon.Rect.Dy(), margin, round, shine.Hue, shine.Neon, 0)
	return neon
}

// layNeon lays a neon (premultiplied; nil: none) over out in r.
func (s *softPixels) layNeon(neon *image.RGBA, r image.Rectangle) {
	if neon == nil {
		return
	}
	dr := neon.Rect.Intersect(r).Intersect(image.Rect(0, 0, s.w, s.h))
	for y := dr.Min.Y; y < dr.Max.Y; y++ {
		c, o := neon.Pix[neon.PixOffset(dr.Min.X, y):], (y*s.w+dr.Min.X)*softBytes
		for range dr.Dx() {
			if a := int(c[3]); a != 0 {
				for i, k := range [3]int{2, 1, 0} {
					s.out[o+i] = uint8(int(c[k]) + int(s.out[o+i])*(255-a)/255)
				}
			}
			c, o = c[4:], o+softBytes
		}
	}
}
