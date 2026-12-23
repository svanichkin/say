package paint

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
)

// LogoSide is Say's icon over the welcome's name, in points.
const LogoSide = 128

// Logo is the icon in data (a PNG), side pixels wide, its alpha multiplied
// in (nil: none there).
func Logo(data []byte, side int) *image.RGBA {
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	img := image.NewRGBA(image.Rectangle{Max: src.Bounds().Size()})
	draw.Draw(img, img.Rect, src, src.Bounds().Min, draw.Src)
	return Stretched(img, side, side)
}
