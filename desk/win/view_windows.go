//go:build windows

package win

import (
	"github.com/svanichkin/say/desk/paint"
	"image"
	"image/color"
	"math"
	"unsafe"

	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/api"
)

// A view of a call is a card (the Mac's VideoCard): its picture filling it,
// in the shape people are shown in, its edge and effects; over it, at the
// right, its switches as round buttons, and at their left, while its i is
// on, its figures. It is drawn off the screen, then shown at once: a
// button over it takes what is behind itself from there (groundAt).

const cardRound = 22 // the cards' corners: 96 dpi

// canvas is a picture of Windows' to draw on, its pixels at hand (BGRA, top down).
type canvas struct {
	dc, bmp, old uintptr
	w, h         int
	pix          []byte
}

var sheets [2]canvas // the views'
var shone [2]int     // how far a view's sheet goes past it on each side: its neon, shining outside

// sized makes the canvas w x h (as it was, if it is).
func (c *canvas) sized(w, h int) bool {
	if c.w == w && c.h == h && c.bmp != 0 {
		return true
	}
	c.free()
	bi := bitmapInfoHeader{Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	var bits unsafe.Pointer
	c.bmp = call(pCreateDIBSection, 0, ptr(&bi), 0, ptr(&bits), 0, 0)
	if c.bmp == 0 || bits == nil {
		c.bmp = 0
		return false
	}
	c.dc = call(pCreateCompatibleDC, 0)
	c.old = call(pSelectObject, c.dc, c.bmp)
	c.w, c.h, c.pix = w, h, unsafe.Slice((*byte)(bits), w*h*4)
	return true
}

func (c *canvas) free() {
	if c.bmp != 0 {
		call(pSelectObject, c.dc, c.old)
		call(pDeleteDC, c.dc)
		call(pDeleteObject, c.bmp)
	}
	*c = canvas{}
}

// show puts the canvas on dc, its top left at x, y.
func (c *canvas) show(dc uintptr, x, y int) {
	call(pBitBlt, dc, uintptr(x), uintptr(y), uintptr(c.w), uintptr(c.h), c.dc, 0, 0, srcCopy)
}

// showGlow puts what of view i's neon is outside it on the panel (dc: the
// views themselves are left out of it). Where both views' meet, the peer's
// has ours under it.
func showGlow(dc uintptr, i int) {
	m, at, s := shone[i], placed[talk.views[i]], &sheets[i]
	if m == 0 || s.bmp == 0 {
		return
	}
	x, y, w, h := int(at.Left)-m, int(at.Top)-m, s.w, s.h
	if i == 0 {
		w = min(w, int(placed[talk.views[1]].Left)-shone[1]-x)
	}
	h = min(h, int(talk.card.Top)-y) // not over the chat's card
	if w > 0 && h > 0 {
		call(pBitBlt, dc, uintptr(x), uintptr(y), uintptr(w), uintptr(h), s.dc, 0, 0, srcCopy)
	}
}

// pill fills a rectangle with round corners of radius r: c, part of it (1: opaque).
func (c *canvas) pill(x0, y0, w, h, r int, ink uint32, part float64) {
	call(pGdiFlush)
	rr := min(float64(r), float64(min(w, h))/2)
	b, g, rd := float64(ink>>16&0xff), float64(ink>>8&0xff), float64(ink&0xff)
	for y := max(0, -y0); y < min(h, c.h-y0); y++ {
		for x := max(0, -x0); x < min(w, c.w-x0); x++ {
			a := part * paint.Within(x, y, w, h, rr)
			p := c.pix[((y0+y)*c.w+x0+x)*4:]
			for k, v := range [3]float64{b, g, rd} {
				p[k] = byte(float64(p[k])*(1-a) + v*a)
			}
		}
	}
}

// cornered puts what behind gives outside the canvas' round corners.
func (c *canvas) cornered(r int, behind func(x, y int) color.RGBA) {
	call(pGdiFlush)
	rr := min(float64(r), float64(min(c.w, c.h))/2)
	n := int(math.Ceil(rr))
	for y := range c.h {
		for x := range c.w {
			if x >= n && x < c.w-n || y >= n && y < c.h-n {
				continue
			}
			a := paint.Within(x, y, c.w, c.h, rr)
			if a == 1 {
				continue
			}
			b, p := behind(x, y), c.pix[(y*c.w+x)*4:]
			for k, v := range [3]uint8{b.B, b.G, b.R} {
				p[k] = byte(float64(p[k])*a + float64(v)*(1-a))
			}
		}
	}
}

func viewProc(i int, m uint32, wp, lp uintptr) (uintptr, bool) {
	w := talk.views[i]
	switch m {
	case wmPaint:
		var ps paintStruct
		dc := call(pBeginPaint, w, ptr(&ps))
		if drawView(w, i) {
			sheets[i].show(dc, -shone[i], -shone[i])
		}
		call(pEndPaint, w, ptr(&ps))
		if shone[i] > 0 {
			over := call(pGetDC, talk.panel)
			showGlow(over, i)
			call(pReleaseDC, talk.panel, over)
		}
		for _, b := range viewButtons(i) { // over the new picture
			invalidate(b)
		}
		return 0, true
	case wmPrintClient:
		if drawView(w, i) {
			sheets[i].show(wp, -shone[i], -shone[i])
		}
		return 0, true
	case wmEraseBkgnd:
		return 1, true
	case wmDrawItem, wmCommand, wmCtlColorBtn:
		return callProc(m, wp, lp)
	}
	return 0, false
}

// viewButtons are view i's, from the top, as the Mac's.
func viewButtons(i int) []hwnd {
	if i == 0 {
		return []hwnd{talk.info[0], talk.keys[1], talk.keys[0], talk.keys[2], talk.end}
	}
	return []hwnd{talk.info[1], talk.keys[4], talk.keys[3]}
}

// placeSwitches puts view i's buttons (the view w x h) one under another in
// the middle of its right side, as large as it has room for.
func placeSwitches(i, w, h int) {
	bs := viewButtons(i)
	gap := px(10, wnd.dpi)
	size := max(px(24, wnd.dpi), min(px(52, wnd.dpi), (h-2*gap-(len(bs)-1)*gap)/len(bs)))
	y := (h - len(bs)*size - (len(bs)-1)*gap) / 2
	for _, b := range bs {
		move(b, w-gap-size, y, size, size)
		y += size + gap
	}
}

// drawView draws view i on its sheet.
func drawView(w hwnd, i int) bool {
	vw, vh := clientSize(w)
	s := &sheets[i]
	face := shownAs(i)
	m := shineRound(face)
	if vw <= 0 || vh <= 0 || talk.c == nil || !s.sized(vw+2*m, vh+2*m) {
		return false
	}
	shone[i] = m
	_, round := face.Shape(1, 0)
	if shines(face) {
		drawShining(s.dc, w, i, vw, vh, face, round)
	} else {
		frames.Lock()
		fw, fh, pix := frames.w[i], frames.h[i], frames.px[i]
		if pix != nil && fw > 0 && fh > 0 {
			stretch(s.dc, pix, fw, fh, vw, vh)
		}
		frames.Unlock()
		if pix == nil {
			drawImage(s.dc, paint.NoVideo(viewed(i), vw, vh), 0, 0)
		}
		fadeVideo(s.dc, w, face.Edge(), vw, vh, round)
	}
	if m == 0 { // the card's corners; a neon's outline goes past them
		least := px(cardRound, wnd.dpi)
		if !face.Edge().On() {
			least = max(least, min(vw, vh)*round/200)
		}
		s.cornered(least, groundAt(w))
	}
	if talk.figures[i] {
		drawFigures(s, i)
	}
	call(pGdiFlush)
	return true
}

// shownAs is how who view i is of is shown: the peer, or us.
func shownAs(i int) look.Face {
	if i == 1 {
		return talk.c.PeerFace()
	}
	return look.FaceNow()
}

// viewed is whose picture view i shows with no video: the peer's (ours: the figure).
func viewed(i int) *api.Avatar {
	if i == 1 {
		return talk.c.Peer().Avatar
	}
	return nil
}

// drawFigures puts view i's figures at the left of what they go with: the
// route and the ping by its i, the frames and the video's rate by the
// camera's (the peer's: its video's) switch, the sound's by the microphone's.
func drawFigures(s *canvas, i int) {
	c, route := talk.c.Caption(i == 1), talk.c.Ping().Route()
	bs := viewButtons(i)
	for k, row := range [][]string{{route}, {c.Video, c.FPS}, {c.Audio}} { // from the button on
		at := placed[bs[k]]
		x, h := int(at.Left)-px(6, wnd.dpi), px(26, wnd.dpi)
		x, y := x+shone[i], int(at.Top)+shone[i]+(int(at.Bottom)-h)/2 // placed: Bottom is how high it is
		for _, t := range row {
			if t == "" {
				continue
			}
			w := wide(t, fonts.text) + px(20, wnd.dpi)
			if x-w < shone[i]+px(6, wnd.dpi) {
				break
			}
			x -= w
			s.pill(x, y, w, h, h/2, theme.cCard, 0.85)
			label(s.dc, rect{int32(x), int32(y), int32(x + w), int32(y + h)}, fonts.text, theme.cText, t, dtCenter)
			x -= px(6, wnd.dpi)
		}
	}
}

// stretch draws the frame (BGRA, fw x fh) filling w x h, its middle kept.
func stretch(dc uintptr, pix []byte, fw, fh, w, h int) {
	sw, sh := fw, fw*h/w
	if sh > fh {
		sw, sh = fh*w/h, fh
	}
	bi := bitmapInfoHeader{Width: int32(fw), Height: -int32(fh), Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	call(pSetStretchBltMode, dc, halftone)
	call(pStretchDIBits, dc, 0, 0, uintptr(w), uintptr(h),
		uintptr((fw-sw)/2), uintptr((fh-sh)/2), uintptr(sw), uintptr(sh), ptr(&pix[0]), ptr(&bi), 0, srcCopy)
}

// drawShining draws view i (w, vw x vh) with the effects, its neon shining
// past it on each side (shone).
func drawShining(dc uintptr, w hwnd, i, vw, vh int, face look.Face, round int) {
	var img *image.RGBA
	frames.Lock()
	if fw, fh, pix := frames.w[i], frames.h[i], frames.px[i]; pix != nil && fw > 0 && fh > 0 {
		img = fitted(pix, fw, fh, vw, vh)
	}
	frames.Unlock()
	if img == nil {
		img = paint.NoVideo(viewed(i), vw, vh)
	}
	m := shone[i]
	behind := groundAt(w)
	at, ours, s := placed[w], placed[talk.views[0]], &sheets[0]
	dx, dy := int(at.Left-ours.Left)-m+shone[0], int(at.Top-ours.Top)-m+shone[0] // in our view's sheet
	drawImage(dc, paint.Dressed(img, face, round, m, func(x, y int) color.RGBA {
		if i == 1 && x < m {
			if ox, oy := x+dx, y+dy; s.bmp != 0 && ox >= 0 && oy >= 0 && ox < s.w && oy < s.h {
				p := s.pix[(oy*s.w+ox)*4:]
				return color.RGBA{p[2], p[1], p[0], 255}
			}
		}
		return behind(x-m, y-m)
	}), 0, 0)
}

// fitted is the frame (BGRA, fw x fh) filling w x h, scaled by Windows.
func fitted(pix []byte, fw, fh, w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var c canvas
	if !c.sized(w, h) {
		return img
	}
	defer c.free()
	stretch(c.dc, pix, fw, fh, w, h)
	call(pGdiFlush)
	for k := 0; k < len(c.pix); k += 4 {
		img.Pix[k], img.Pix[k+1], img.Pix[k+2], img.Pix[k+3] = c.pix[k+2], c.pix[k+1], c.pix[k], 0xff
	}
	return img
}
