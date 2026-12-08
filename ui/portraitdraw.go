package ui

import (
	"image"
	"image/color"
	"math"
	"sync"

	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/codec"
)

// PortraitSide is the side of the portrait put on a picture w x h
// (drawPortrait): half its smaller side, the size to load a person's picture
// at.
func portraitSide(w, h int) int { return min(w, h) / 2 }

// Portrait puts a person's picture in a circle in the middle of p (a pane
// with no video: its snow), portraitSide across: img (PortraitSide square;
// nil: a figure's outline, as a contact without a picture has), its edge
// smooth.
func drawPortrait(p *codec.Pixels, img image.Image) {
	if p == nil {
		return
	}
	circleIn(p, img, portraitSide(p.W, p.H), figure)
}

// circleIn puts img in a circle d across in the middle of p, its edge
// smooth; nil: blank's colours.
func circleIn(p *codec.Pixels, img image.Image, d int, blank func(x, y, d int) (yy, cb, cr byte)) {
	if d < 4 {
		return
	}
	x0, y0 := (p.W-d)/2, (p.H-d)/2
	r := float64(d) / 2
	for y := range d {
		for x := range d {
			// coverage of the pixel by the circle, its edge a pixel wide
			cov := r - math.Hypot(float64(x)+0.5-r, float64(y)+0.5-r) + 0.5
			if cov <= 0 {
				continue
			}
			cov = min(cov, 1)
			yy, cb, cr := blank(x, y, d)
			if img != nil {
				b := img.Bounds()
				c := color.RGBAModel.Convert(img.At(b.Min.X+x*b.Dx()/d, b.Min.Y+y*b.Dy()/d)).(color.RGBA)
				yy, cb, cr = color.RGBToYCbCr(c.R, c.G, c.B)
			}
			i := (y0+y)*p.W + x0 + x
			p.Y[i] = mix(p.Y[i], yy, cov)
			p.Cb[i] = mix(p.Cb[i], cb, cov)
			p.Cr[i] = mix(p.Cr[i], cr, cov)
		}
	}
}

// figure is a person's outline in a circle d across, at x, y: a head and
// shoulders, light on grey.
func figure(x, y, d int) (yy, cb, cr byte) {
	fx, fy := (float64(x)+0.5)/float64(d), (float64(y)+0.5)/float64(d)
	head := math.Hypot(fx-0.5, fy-0.38) < 0.17
	shoulders := fy > 0.62 && math.Hypot((fx-0.5)/0.32, (fy-0.95)/0.33) < 1
	if head || shoulders {
		return 210, 128, 128
	}
	return 110, 128, 128
}

func mix(a, b byte, t float64) byte { return byte(float64(a)*(1-t) + float64(b)*t + 0.5) }

// PictureTextFrame is a person's picture alone (a menu's item of its own)
// in the terminal's cells, drawn as video is: a circle as wide as cols
// cells (rows tall enough), on back; img (as wide; nil: a disc of fill,
// the initials for its middle).
func pictureTextFrame(cols, rows int, img image.Image, back, fill [3]int) *codec.TextFrame {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	w, h := cols*4, rows*8
	p := &codec.Pixels{W: w, H: h, Y: make([]byte, w*h), Cb: make([]byte, w*h), Cr: make([]byte, w*h)}
	by, bcb, bcr := color.RGBToYCbCr(uint8(back[0]), uint8(back[1]), uint8(back[2]))
	for i := range p.Y {
		p.Y[i], p.Cb[i], p.Cr[i] = by, bcb, bcr
	}
	fy, fcb, fcr := color.RGBToYCbCr(uint8(fill[0]), uint8(fill[1]), uint8(fill[2]))
	circleIn(p, img, min(w, h), func(int, int, int) (byte, byte, byte) { return fy, fcb, fcr })
	return cellsOf(p, cols, rows)
}

// PortraitTextFrame is the no-signal noise with a person's picture
// (drawPortrait) in the terminal's cells, as the noise alone is.
func portraitTextFrame(cols, rows int, img image.Image) *codec.TextFrame {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	p := api.NoisePixels(cols*4, rows*8)
	drawPortrait(p, img)
	return cellsOf(p, cols, rows)
}

// pictures is the encoder making the pictures cells: one of its own that
// holds nothing, every cell new.
var pictures struct {
	sync.Mutex
	enc *codec.Encoder
}

// cellsOf is a picture made cells as video is.
func cellsOf(p *codec.Pixels, cols, rows int) *codec.TextFrame {
	pictures.Lock()
	defer pictures.Unlock()
	if pictures.enc == nil {
		pictures.enc = codec.NewEncoder(false, 0, 0, false)
	}
	return pictures.enc.Cells(p, cols, rows)
}
