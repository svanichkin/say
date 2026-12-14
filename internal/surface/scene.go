package surface

import "image"

// Scene is borrowed by the native renderer until it acknowledges the frame.
// Textures stay immutable across frames. A new Texture replaces the old one.
type Scene struct {
	Width, Height int
	Layers        []Layer
}

type Format int

const (
	RGBA Format = iota
	BGR
	RGB
	Alpha
)

type Texture struct {
	Width, Height int
	Format        Format
	Pixels        []byte
}

type Operation int

const (
	Over  Operation = iota
	Cells           // mask contains wave grey, pane coverage and dot grey
	Video
	Add
	Subtract
)

type Layer struct {
	Image, Mask *Texture
	Box         image.Rectangle
	Op          Operation
	// Rotation around the texture centre and intensity for moving lights.
	Light     *LightTransform
	Scan      [4]float32 // period, dark rows, strength, dot strength
	CellWidth int
}

type LightTransform struct{ X, Y, DX, DY, Intensity float32 }
