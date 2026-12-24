package dots

import "slices"

// Every point of the spiral is one pixel of the picture, side pixels across:
// the circle's pixels are as many (two at its edge are left out), each given
// to the point about there. So what is written is a plain black and white
// picture, and it is read again to the pixel. The points are guessed and
// written as they lie on the spiral: only where they are seen is here.

// pixel's middle from the picture's, in halves of a pixel (odd).
type square struct{ x, y int32 }

// squares gives every point its pixel: by columns first, then two near ones
// change places while that brings them nearer.
func (w *wound) squares() {
	const n = side
	var all []square
	for y := int32(1 - n); y < n; y += 2 {
		for x := int32(1 - n); x < n; x += 2 {
			if x*x+y*y <= n*n {
				all = append(all, square{x, y})
			}
		}
	}
	slices.SortStableFunc(all, func(a, b square) int { return int(a.x*a.x + a.y*a.y - b.x*b.x - b.y*b.y) })
	all = all[:many]
	slices.SortFunc(all, func(a, b square) int { return int((a.x-b.x)*4*n + a.y - b.y) })
	ks := make([]int, many)
	for k := range ks {
		ks[k] = k
	}
	by := func(v *[many]float64) func(a, b int) int {
		return func(a, b int) int {
			if v[a] != v[b] {
				if v[a] < v[b] {
					return -1
				}
				return 1
			}
			return a - b
		}
	}
	slices.SortFunc(ks, by(&w.x))
	for i := 0; i < many; {
		j := i
		for j < many && all[j].x == all[i].x {
			j++
		}
		slices.SortFunc(ks[i:j], by(&w.y))
		for ; i < j; i++ {
			w.at[ks[i]] = all[i]
		}
	}
	off := func(k int, s square) float64 {
		dx, dy := w.x[k]-float64(s.x)/2, w.y[k]-float64(s.y)/2
		return mul(dx, dx) + mul(dy, dy)
	}
	for again := true; again; {
		again = false
		for k := range w.at {
			for i := range w.ties[k] {
				t := &w.ties[k][i]
				o := int(t.k)
				if o < k {
					continue
				}
				a, b := w.at[k], w.at[o]
				if off(k, b)+off(o, a) < off(k, a)+off(o, b)-1e-6 {
					w.at[k], w.at[o] = b, a
					again = true
				}
			}
		}
	}
}

// turn is the pixel on the photo of the one on the spiral, lying the way t.
func (s square) turn(t int) (x, y int) {
	a, b := s.x, s.y
	for range t % 4 {
		a, b = -b, a
	}
	if t >= 4 {
		a = -a
	}
	return int(a+side-1) / 2, int(b+side-1) / 2
}
