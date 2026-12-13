package model

// Place is where Say's window stands, one for both looks' windows: its
// content's rectangle, in points from its screen's top left. Max: it fills
// the screen; the rectangle is then the one it goes back to.
type Place struct {
	X, Y, W, H int
	Max        bool `json:",omitempty"`
}
