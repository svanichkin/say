package classic

import (
	"image"
	"sync"

	"github.com/klauspost/compress/zstd"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/svanichkin/say/fonts"
)

// face is Unifont (then Unifont Upper, beyond the BMP) at a whole multiple
// of its 8x16 pixels: a cell is 8*scale wide, 16*scale tall; each glyph
// rasterised once and kept.
type face struct {
	scale  int
	faces  []font.Face
	ascent int
	mu     sync.Mutex
	glyphs map[rune]*glyph
}

// glyph is a character's coverage, placed from its cell's top left corner,
// and how many cells it takes (1, or 2: wide).
type glyph struct {
	mask  *image.Alpha
	at    image.Point
	cells int
}

var (
	facesMu sync.Mutex
	faces   = map[int]*face{}
	otfs    [][]byte // the fonts decompressed, once
)

// faceAt is the face for scale (kept: one a scale).
func faceAt(scale int) *face {
	facesMu.Lock()
	defer facesMu.Unlock()
	if f, ok := faces[scale]; ok {
		return f
	}
	if otfs == nil {
		if dec, err := zstd.NewReader(nil); err == nil {
			for _, z := range [][]byte{fonts.Unifont, fonts.UnifontUpper} {
				if b, err := dec.DecodeAll(z, nil); err == nil {
					otfs = append(otfs, b)
				}
			}
			dec.Close()
		}
	}
	f := &face{scale: scale, glyphs: map[rune]*glyph{}}
	for _, b := range otfs {
		otf, err := opentype.Parse(b)
		if err != nil {
			continue
		}
		fc, err := opentype.NewFace(otf, &opentype.FaceOptions{Size: float64(16 * scale), DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			continue
		}
		f.faces = append(f.faces, fc)
	}
	if len(f.faces) > 0 {
		f.ascent = f.faces[0].Metrics().Ascent.Round()
	}
	faces[scale] = f
	return f
}

// glyph is r's (nil: no font has it; a blank cell).
func (f *face) glyph(r rune) *glyph {
	f.mu.Lock()
	defer f.mu.Unlock()
	if g, ok := f.glyphs[r]; ok {
		return g
	}
	var g *glyph
	for _, fc := range f.faces {
		adv, ok := fc.GlyphAdvance(r)
		if !ok {
			continue
		}
		cells := 1
		if adv.Round() > 12*f.scale { // Unifont's wide characters are 16 of its pixels
			cells = 2
		}
		g = &glyph{cells: cells}
		dr, mask, mp, _, ok := fc.Glyph(fixed.P(0, f.ascent), r)
		if ok && !dr.Empty() {
			a := image.NewAlpha(image.Rect(0, 0, dr.Dx(), dr.Dy()))
			for y := 0; y < dr.Dy(); y++ {
				for x := 0; x < dr.Dx(); x++ {
					_, _, _, al := mask.At(mp.X+x, mp.Y+y).RGBA()
					a.Pix[y*a.Stride+x] = uint8(al >> 8)
				}
			}
			g.mask, g.at = a, dr.Min
		}
		break
	}
	f.glyphs[r] = g
	return g
}

// width is how many cells s takes.
func (f *face) width(s string) int {
	n := 0
	for _, r := range s {
		if g := f.glyph(r); g != nil {
			n += g.cells
		} else {
			n++
		}
	}
	return n
}

// ink is where s's drawing is across, in pixels from its start (its
// glyphs' ink, not their cells; false: nothing drawn).
func (f *face) ink(s string) (lo, hi int, ok bool) {
	at := 0
	cw := 8 * f.scale
	for _, r := range s {
		g := f.glyph(r)
		if g == nil {
			at += cw
			continue
		}
		if g.mask != nil {
			b := g.mask.Bounds()
			for x := 0; x < b.Dx(); x++ {
				for y := 0; y < b.Dy(); y++ {
					if g.mask.Pix[y*g.mask.Stride+x] > 0 {
						px := at + g.at.X + x
						if !ok || px < lo {
							lo = px
						}
						if !ok || px > hi {
							hi = px
						}
						ok = true
						break
					}
				}
			}
		}
		at += g.cells * cw
	}
	return lo, hi, ok
}
