package ui

import (
	"image"
	"image/color"
	"sync"
	"time"

	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/codec"
)

// The terminal's pictures with the effects of the shape people are shown in
// (Settings → Appearance), as the window has them: drawn in the pixels of its
// cells (4 x 8 each), then made cells again as video is. What is cut away is
// the colour behind.

// suit is what a picture is dressed in: its edge (round: its corners; cut:
// round with no edge too, nothing else cutting them), its colours apart, its
// neon, and where their motion is.
type suit struct {
	edge  look.Edge
	shine look.Shine
	round int
	cut   bool
	at    float64
}

func suitNow(edge look.Edge, shine look.Shine, round int, cut bool) suit {
	return suit{edge, shine, round, cut, shine.At(time.Now())}
}

// masked: some of the picture is cut away.
func (s suit) masked() bool { return s.edge.On() || s.cut && s.round > 0 }

func (s suit) plain() bool { return !s.masked() && s.shine == (look.Shine{}) }

// dress puts the effects on the picture pix (w by h, RGBA, opaque), over back.
func (s suit) dress(pix []byte, w, h int, back [3]int) {
	if s.shine.Noise > 0 {
		copy(pix, look.Noised(&image.RGBA{Pix: pix, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}, w, h, s.shine.Noise).Pix)
	}
	if by := s.shine.By(w); by > 0 {
		look.Split(pix, w, h, by, s.shine.SplitHue)
	}
	if s.masked() {
		mask := s.layer(w, h, false)
		for i := 0; i < len(pix); i += 4 {
			a := int(mask[i+3])
			for k := range 3 {
				pix[i+k] = byte((int(pix[i+k])*a + back[k]*(255-a)) / 255)
			}
		}
	}
	if s.shine.Neon > 0 {
		glow := s.layer(w, h, true)
		for i := 0; i < len(pix); i += 4 {
			if a := int(glow[i+3]); a > 0 {
				for k := range 3 {
					pix[i+k] = byte(min(255, int(pix[i+k])*(255-a)/255+int(glow[i+k])))
				}
			}
		}
	}
}

// layers are the masks and the neons made last: the same for every frame
// while nothing moves.
var layers struct {
	sync.Mutex
	by map[layerKey][]byte
}

type layerKey struct {
	suit
	w, h int
	neon bool
}

// layer is the edge's mask, or the neon over the picture, w by h (RGBA,
// premultiplied).
func (s suit) layer(w, h int, neon bool) []byte {
	k := layerKey{suit: s, w: w, h: h, neon: neon}
	k.cut = false
	k.shine.Split, k.shine.SplitHue, k.shine.Motion, k.shine.Noise = 0, 0, 0, 0
	if !neon {
		k.shine = look.Shine{}
	}
	layers.Lock()
	defer layers.Unlock()
	if l, ok := layers.by[k]; ok {
		return l
	}
	l := make([]byte, w*h*4)
	if neon {
		// Its light goes outside the picture too: made larger, the picture's part taken.
		m := max(2, max(w, h)*14/240)
		gw := w + 2*m
		all := make([]byte, gw*(h+2*m)*4)
		s.edge.Glow(all, gw, h+2*m, m, s.round, s.shine.Hue, s.shine.Neon, s.at)
		for y := range h {
			copy(l[y*w*4:(y+1)*w*4], all[((y+m)*gw+m)*4:])
		}
	} else {
		s.edge.Mask(l, w, h, s.round, s.at)
	}
	if layers.by == nil || len(layers.by) >= 8 {
		layers.by = map[layerKey][]byte{}
	}
	layers.by[k] = l
	return l
}

// dressCells is a video's frame (cells) with the effects, on black.
func dressCells(f *codec.TextFrame, s suit) *codec.TextFrame {
	n := f.Cols * f.Rows
	if s.plain() || n <= 0 || len(f.Glyphs) < n || len(f.FgYCbCr) < 3*n || len(f.BgYCbCr) < 3*n {
		return f
	}
	w, h := f.Cols*4, f.Rows*8
	pix := make([]byte, w*h*4)
	for i := range n {
		var pattern uint32
		if g := int(f.Glyphs[i]); g < len(glyphPatterns) {
			pattern = glyphPatterns[g]
		}
		var ink [2][4]byte
		for k, c := range [2][]byte{f.BgYCbCr[3*i:], f.FgYCbCr[3*i:]} {
			ink[k][0], ink[k][1], ink[k][2] = color.YCbCrToRGB(c[0], c[1], c[2])
			ink[k][3] = 255
		}
		at := (i/f.Cols*8*w + i%f.Cols*4) * 4
		for y := range 8 {
			for x := range 4 {
				copy(pix[at+(y*w+x)*4:], ink[pattern>>(31-(y*4+x))&1][:])
			}
		}
	}
	s.dress(pix, w, h, [3]int{})
	if out := cellsOf(pixelsOf(pix, w, h), f.Cols, f.Rows); out != nil {
		return out
	}
	return f
}

// pixelsOf is a picture (RGBA) as video's planes.
func pixelsOf(pix []byte, w, h int) *codec.Pixels {
	p := &codec.Pixels{W: w, H: h, Y: make([]byte, w*h), Cb: make([]byte, w*h), Cr: make([]byte, w*h)}
	for i := range w * h {
		p.Y[i], p.Cb[i], p.Cr[i] = color.RGBToYCbCr(pix[4*i], pix[4*i+1], pix[4*i+2])
	}
	return p
}

// glyphPatterns are the glyphs' 4 x 8 shapes, by their index in a frame.
var glyphPatterns = func() []uint32 {
	ps := make([]uint32, len(glyphCodepoints))
	for i, cp := range glyphCodepoints {
		ps[i], _ = codec.GlyphPattern(cp)
	}
	return ps
}()
