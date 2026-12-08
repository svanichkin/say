package hud

import (
	"math"
	"testing"
)

// A square's frame with corners wholly round is a circle: the inner line on
// the video's edge, what is on the sides out of it, as far as on a straight
// side; the corners are the rest of the square.
func TestRoundFrameIsACircle(t *testing.T) {
	gr := Grid{CW: 10, CH: 20}
	p := Rect{Row: 2, Col: 4, Cols: 40, Rows: 20} // 400 x 400 from 40, 40
	for seed := uint64(0); seed < 50; seed++ {
		for _, remote := range []bool{false, true} {
			f := FrameOf(gr, p, remote, "", Generate(seed, false), 100)
			from := func(q Pt) float64 { return math.Hypot(q[0]-240, q[1]-240) }
			for _, q := range f.Inner {
				if math.Abs(from(q)-200) > 0.01 {
					t.Fatalf("seed %d: the inner line %.2f from the middle", seed, from(q))
				}
			}
			for _, group := range [][][]Pt{{f.Outer}, f.Plates, f.Rails, f.Teeth, f.Traces} {
				for _, ps := range group {
					for _, q := range ps {
						if d := from(q); d < 199.9 || d > 200+1.6*10 {
							t.Fatalf("seed %d: a shape %.2f from the middle", seed, d)
						}
					}
				}
			}
			lost := 0.0
			for _, ps := range f.Corners {
				a := 0.0
				for i, q := range ps {
					r := ps[(i+1)%len(ps)]
					a += q[0]*r[1] - r[0]*q[1]
				}
				lost += math.Abs(a) / 2
			}
			if want := 400*400 - math.Pi*200*200; len(f.Corners) != 4 || math.Abs(lost-want) > want/50 {
				t.Fatalf("seed %d: %d corners, %.0f pixels of them, want %.0f", seed, len(f.Corners), lost, want)
			}
		}
	}
}
