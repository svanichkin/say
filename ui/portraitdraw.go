package ui

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"sync"

	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/api"
	"github.com/svanichkin/saycore/codec"
)

// portraitSize is the size of the portrait of one shown as face put on a picture w x h
// (drawPortrait). Soft edges use the entire pane. A sharp portrait sits
// in the middle of the snow, half the shorter side.
func portraitSize(face look.Face, w, h int) (pw, ph int) {
	if face.Edge().On() {
		return w, h
	}
	ratio, _ := face.Shape(1, 100)
	side := float64(min(w, h)) / 2
	return int(side * math.Sqrt(ratio)), int(side / math.Sqrt(ratio)) // as large whatever its shape
}

// drawPortrait puts a person's picture in the middle of p (a pane with no
// video: its snow), as large as portraitSize: img (nil: a figure's outline,
// as a contact without a picture has), its edge smooth.
func drawPortrait(p *codec.Pixels, face look.Face, img image.Image) {
	if p == nil {
		return
	}
	_, round := face.Shape(1, 100)
	w, h := portraitSize(face, p.W, p.H)
	faceIn(p, img, w, h, round, face.Edge(), figure)
}

// faceIn puts img w x h in the middle of p, its corners round of 100 round,
// its edge smooth; nil: blank's colours.
func faceIn(p *codec.Pixels, img image.Image, w, h, round int, edge look.Edge, blank func(x, y, w, h int) (yy, cb, cr byte)) {
	if min(w, h) < 4 {
		return
	}
	w, h = min(w, p.W), min(h, p.H)
	x0, y0 := (p.W-w)/2, (p.H-h)/2
	r := hud.Radius(float64(w), float64(h), round)
	var mask []byte
	if edge.On() {
		mask = make([]byte, w*h)
		edge.Each(w, h, round, func(x, y int, a byte) { mask[y*w+x] = a })
	}
	for y := range h {
		for x := range w {
			// coverage of the pixel by the shape, its edge a pixel wide
			fx, fy := float64(x)+0.5, float64(y)+0.5
			cx, cy := min(max(r, fx), float64(w)-r), min(max(r, fy), float64(h)-r)
			cov := 1.0
			if mask != nil {
				cov = float64(mask[y*w+x]) / 255
			} else if r > 0 && fx != cx && fy != cy || round == 100 && w == h {
				cov = r - math.Hypot(fx-cx, fy-cy) + 0.5
			}
			if cov <= 0 {
				continue
			}
			cov = min(cov, 1)
			yy, cb, cr := blank(x, y, w, h)
			if img != nil {
				b := img.Bounds()
				c := color.RGBAModel.Convert(img.At(b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h)).(color.RGBA)
				yy, cb, cr = color.RGBToYCbCr(c.R, c.G, c.B)
			}
			i := (y0+y)*p.W + x0 + x
			p.Y[i] = mix(p.Y[i], yy, cov)
			p.Cb[i] = mix(p.Cb[i], cb, cov)
			p.Cr[i] = mix(p.Cr[i], cr, cov)
		}
	}
}

// figure is a person's outline in the middle of a picture w x h, at x, y: a
// head and shoulders, light on grey.
func figure(x, y, w, h int) (yy, cb, cr byte) {
	d := float64(h) // as tall as the picture, whatever its width
	fx, fy := 0.5+(float64(x)+0.5-float64(w)/2)/d, (float64(y)+0.5)/d
	head := math.Hypot(fx-0.5, fy-0.38) < 0.17
	shoulders := fy > 0.62 && math.Hypot((fx-0.5)/0.32, (fy-0.95)/0.33) < 1
	if head || shoulders {
		return 210, 128, 128
	}
	return 110, 128, 128
}

func mix(a, b byte, t float64) byte { return byte(float64(a)*(1-t) + float64(b)*t + 0.5) }

// PictureTextFrame is a person's picture alone (a menu's item of its own)
// in the terminal's cells, drawn as video is: as wide as cols cells, tall
// pixels tall (rows hold it), dressed in s, on back; img (nil: fill, the
// initials for its middle).
func pictureTextFrame(cols, rows int, img image.Image, tall int, s suit, back, fill [3]int) *codec.TextFrame {
	if cols <= 0 || rows <= 0 || tall <= 0 {
		return nil
	}
	w, h := cols*4, rows*8
	tall = min(h, tall)
	pic := image.NewRGBA(image.Rect(0, 0, w, tall))
	draw.Draw(pic, pic.Rect, image.NewUniform(rgb(fill)), image.Point{}, draw.Src)
	if img != nil {
		draw.Draw(pic, pic.Rect, img, img.Bounds().Min, draw.Over)
	}
	s.dress(pic.Pix, w, tall, back)
	whole := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(whole, whole.Rect, image.NewUniform(rgb(back)), image.Point{}, draw.Src)
	draw.Draw(whole, pic.Rect.Add(image.Pt(0, (h-tall)/2)), pic, image.Point{}, draw.Src)
	return cellsOf(pixelsOf(whole.Pix, w, h), cols, rows)
}

// PortraitTextFrame is the no-signal noise with a person's picture
// (drawPortrait) in the terminal's cells, as the noise alone is.
func portraitTextFrame(cols, rows int, face look.Face, img image.Image) *codec.TextFrame {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	p := api.NoisePixels(cols*4, rows*8)
	drawPortrait(p, face, img)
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
