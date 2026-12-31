package paint

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/say/photo"
	"github.com/svanichkin/saycore/api"
)

// People's faces as the Mac's system look shows them (AvatarView,
// PictureView, Portrait): the card's picture, else their initials on a
// muted blue, else (none known) a figure; in the shape people are shown in
// (Settings → Face shape, look.FaceShape: its sides' ratio, its corners'
// roundness of 100), until one is chosen each place's own: a circle.

// PictureSide is the square a person's picture is in on their card, dialled,
// calling, and our video over a column (the Mac's PictureView.side), in points.
const PictureSide = 240

// FaceColour is behind the white initials.
var FaceColour = color.RGBA{0x4c, 0x69, 0x91, 0xff}

// Mark writes on img (filled with FaceColour), white, in its middle: the
// initials, letters high; with none, the figure, figure high (0: nothing).
// The system's font writes it.
var Mark func(img *image.RGBA, initials string, letters, figure int)

// Shape is the shape faces are drawn in, kept with what was drawn: another
// now (ShapeNow), and it is drawn again.
type Shape struct {
	ratio float64
	round int
	edge  look.Edge
	shine look.Shine
}

// FaceOf is how the person with that picture is shown (nil: as everyone).
func FaceOf(a *api.Avatar) look.Face {
	if a == nil {
		return look.FaceNow()
	}
	if a.UID == menus.PairingQR {
		return look.Face{Chosen: true, Form: look.FormSquare}
	}
	return look.FaceOf(a.UID)
}

// ShapeNow is the one chosen now for a.
func ShapeNow(a *api.Avatar) Shape {
	f := FaceOf(a)
	ratio, round := f.Shape(1, 100)
	return Shape{ratio, round, f.Edge(), f.Shine()}
}

// RowFace is a face in a page's row, in a square of side, in the shape people
// are shown in, letters its initials' height.
func RowFace(a *api.Avatar, side, letters int) *image.RGBA {
	ratio, round := FaceOf(a).Shape(1, 100)
	w, h := look.FaceIn(float64(side), ratio)
	return Face(a, int(w), int(h), round, letters, 0)
}

// ListFace keeps a fixed slot, centring the chosen shape inside it.
func ListFace(a *api.Avatar, side, letters int) *image.RGBA {
	ratio, round := FaceOf(a).Shape(1, 28)
	w, h := look.FaceIn(float64(side), ratio)
	img := Face(a, int(w), int(h), round, letters, 0)
	if img.Rect.Dx() == side && img.Rect.Dy() == side {
		return img
	}
	slot := image.NewRGBA(image.Rect(0, 0, side, side))
	offset := image.Pt((side-img.Rect.Dx())/2, (side-img.Rect.Dy())/2)
	draw.Draw(slot, img.Rect.Add(offset), img, image.Point{}, draw.Src)
	return slot
}

// CardFace is a card's picture, not cut yet (Dressed), in a square of
// side in the shape people are shown in, and how round it is; with no initials, the figure.
func CardFace(a *api.Avatar, side int) (*image.RGBA, int) {
	ratio, round := FaceOf(a).Shape(1, 100)
	w, h := look.FaceIn(float64(side), ratio)
	return Face(a, int(w), int(h), -1, int(h)*35/100, int(h)*45/100), round
}

// portrait is the face of who a call is with: as large as size whatever its
// shape (the Mac's Portrait); no one: the figure.
func portrait(a *api.Avatar, size int) *image.RGBA {
	k := portraitKey{size: size, shape: ShapeNow(a)}
	if a != nil {
		k.a = *a
	}
	if img, ok := portraits[k]; ok {
		return img // drawn with each frame of the snow: made once
	}
	ratio, round := FaceOf(a).Shape(1, 100)
	q := math.Sqrt(ratio)
	img := Face(a, int(float64(size)*q), int(float64(size)/q), round, size*2/5, size*9/20)
	if len(portraits) >= 16 {
		clear(portraits)
	}
	portraits[k] = img
	return img
}

type portraitKey struct {
	a     api.Avatar
	size  int
	shape Shape
}

var portraits = map[portraitKey]*image.RGBA{} // the UI thread's

// inNoise puts img (opaque) in blue noise, where one shown as f is.
func inNoise(img *image.RGBA, f look.Face) {
	if n := f.Shine().Noise; n > 0 {
		copy(img.Pix, look.Noised(img, img.Rect.Dx(), img.Rect.Dy(), n).Pix)
	}
}

// Face is a's face w x h, its corners round (of 100: half the shorter side;
// -1: not cut), outside them clear; no picture: the initials, letters high,
// or with none the figure (0: none).
func Face(a *api.Avatar, w, h, round, letters, figure int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if p := photo.Of(a, w, h); p != nil {
		b := p.Bounds()
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				r, g, bl, _ := p.At(b.Min.X+x, b.Min.Y+y).RGBA()
				o := img.PixOffset(x, y)
				img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = byte(r>>8), byte(g>>8), byte(bl>>8), 0xff
			}
		}
	} else {
		c := FaceColour
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = c.R, c.G, c.B, 0xff
		}
		initials := ""
		if a != nil {
			initials = a.Initials
		}
		if Mark != nil && (initials != "" || figure > 0) {
			Mark(img, initials, letters, figure)
		}
	}
	if round >= 0 {
		f := FaceOf(a)
		inNoise(img, f)
		if edge := f.Edge(); edge.On() {
			edge.Each(w, h, round, func(x, y int, a byte) { img.Pix[img.PixOffset(x, y)+3] = a })
		} else {
			Cut(img, round)
		}
	}
	return img
}

// NoVideo is a call's view with none, as the Mac's (Picture): the face of
// who it is of in the middle of the snow, half as large; with an edge of the
// shape's, the face filling it: the view is cut to it, once.
func NoVideo(a *api.Avatar, w, h int) *image.RGBA {
	if FaceOf(a).Edge().On() {
		k := filledKey{w: w, h: h}
		if a != nil {
			k.a = *a
		}
		if filled.key != k || filled.img == nil {
			size := int(math.Sqrt(float64(w) * float64(h)))
			filled.key, filled.img = k, Face(a, w, h, -1, size*2/5, size*9/20)
		}
		img := *filled.img
		img.Pix = append([]byte(nil), img.Pix...) // the effects are drawn in it
		return &img
	}
	base := image.NewRGBA(image.Rect(0, 0, w, h))
	Snow(base)
	face := portrait(a, min(w, h)/2)
	Over(base, face, (w-face.Bounds().Dx())/2, (h-face.Bounds().Dy())/2)
	return base
}

type filledKey struct {
	a    api.Avatar
	w, h int
}

var filled struct { // the last one made
	key filledKey
	img *image.RGBA
}

// Snow fills img with the core's snow as it is now.
func Snow(img *image.RGBA) {
	if n := api.Noise(api.VideoWidth, api.VideoHeight); len(n) >= api.VideoWidth*api.VideoHeight*4 {
		Fill(img, n, api.VideoWidth, api.VideoHeight)
	}
}
