package face

import "math"

// Two nets in turn: the pupil finds the face on the whole frame, the eye
// finder then looks for the eyes only in a piece of the frame round it, at
// the frame's own size. No face, no eyes.

// A Pair finds the eyes in a frame by a pupil and an eye finder.
type Pair struct {
	Pupil *Pupil
	Eyes  *EyeNet
	// Least is the face's least score, Wide the piece's side in the face's
	// sizes.
	Least, Wide float64
}

// Find gives the eyes scored at least threshold, and the pixels of the piece
// looked at (0: no face).
func (n *Pair) Find(rgb []byte, w, h int, threshold float64) ([]Eye, int) {
	f, ok := n.Pupil.Find(rgb, w, h, n.Least)
	if !ok {
		return nil, 0
	}
	x, pw := piece(f.X+f.W/2, n.Wide*f.W, w)
	y, ph := piece(f.Y+f.H/2, n.Wide*f.H, h)
	if pw <= 0 || ph <= 0 {
		return nil, 0
	}
	cut := make([]byte, 3*pw*ph)
	for r := range ph {
		copy(cut[3*r*pw:3*(r+1)*pw], rgb[3*((y+r)*w+x):])
	}
	eyes := n.Eyes.findWhole(cut, pw, ph, threshold)
	for i := range eyes {
		e := &eyes[i]
		e.X0, e.X1, e.Y0, e.Y1 = e.X0+float64(x), e.X1+float64(x), e.Y0+float64(y), e.Y1+float64(y)
	}
	return eyes, pw * ph
}

// piece is a stretch of a line of n pixels, of at least side, its middle near
// mid: the start (by 8 pixels, the piece not to tremble with the face) and the
// length (by 32, as the net takes it).
func piece(mid, side float64, n int) (start, length int) {
	if math.IsNaN(mid) || math.IsNaN(side) || side < 1 {
		return 0, 0
	}
	length = min(n, (int(math.Min(side, float64(n)))+31)/32*32)
	start = int(math.Round((mid-float64(length)/2)/8)) * 8
	return max(0, min(n-length, start)), length
}
