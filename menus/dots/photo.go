package dots

import (
	"image"
	"math"
	"slices"
)

// A photo's light is taken as the eye sees points: gamma.
const gamma = 1.6

func clamp(v float64) float64 { return math.Max(0, math.Min(1, v)) }

// shrunk is the picture's middle square, n by n, grey, 0..1.
func shrunk(img image.Image, n int) []float64 {
	b := img.Bounds()
	w := min(b.Dx(), b.Dy())
	x0, y0 := b.Min.X+(b.Dx()-w)/2, b.Min.Y+(b.Dy()-w)/2
	k := float64(w) / float64(n)
	o := make([]float64, n*n)
	for i := range o {
		x, y := float64(i%n), float64(i/n)
		sum, all := 0., 0.
		for q := int(y * k); float64(q) < (y+1)*k && q < w; q++ {
			h := math.Min(float64(q+1), (y+1)*k) - math.Max(float64(q), y*k)
			for p := int(x * k); float64(p) < (x+1)*k && p < w; p++ {
				a := h * (math.Min(float64(p+1), (x+1)*k) - math.Max(float64(p), x*k))
				r, g, b, _ := img.At(x0+p, y0+q).RGBA()
				sum += a * (.299*float64(r) + .587*float64(g) + .114*float64(b)) / 65535
				all += a
			}
		}
		if all > 0 {
			o[i] = sum / all
		}
	}
	return o
}

// lightOfPhoto is the light the points are to give together: the photo's
// lightness evened out, its edges a little sharper.
func lightOfPhoto(img image.Image) []float64 {
	const n = side
	a := shrunk(img, n)
	v, m := slices.Clone(a), []float64(nil)
	for i, l := range a {
		if x, y := i%n, i/n; x >= n/4 && x < n*3/4 && y >= n/4 && y < n*3/4 {
			m = append(m, l)
		}
	}
	slices.Sort(v)
	slices.Sort(m)
	lo, hi := v[len(v)*2/100], v[len(v)*98/100]
	half := math.Max(.02, math.Min(.98, (m[len(m)/2]-lo)/math.Max(.05, hi-lo)))
	g := math.Max(.55, math.Min(1.2, math.Log(.62)/math.Log(half)))
	for i, l := range a {
		a[i] = math.Pow(clamp((l-lo)/math.Max(.05, hi-lo)), g)
	}
	at := func(x, y int) float64 { return a[max(0, min(n-1, y))*n+max(0, min(n-1, x))] }
	o := make([]float64, n*n)
	for i, l := range a {
		m := 0.
		for j := -1; j <= 1; j++ {
			for q := -1; q <= 1; q++ {
				m += at(i%n+q, i/n+j) / 9
			}
		}
		c := l * math.Min(math.Max(0, l+.8*(l-m))/math.Max(.02, l), 1/math.Max(.02, l))
		if c > .84 { // almost white: white
			c += (1 - c) * clamp((c-.84)/.08)
		}
		o[i] = math.Pow(clamp(c), gamma)
	}
	return o
}

// under is the light l at the pixels of the spiral's points, lying the way t.
func (w *wound) under(l []float64, t int) []float64 {
	o := make([]float64, many)
	for k, s := range &w.at {
		x, y := s.turn(t)
		o[k] = l[y*side+x]
	}
	return o
}

// Eyes are a face's in a picture, in shares of its side: the one on the left
// of the picture, then the other.
type Eyes [2][2]float64

// worth is how much each pixel counts: the eyes and the mouth 1, the rest of
// the face half, the hair and what is behind a tenth; without a face all alike.
func worth(e *Eyes) []float64 {
	o := make([]float64, side*side)
	if e == nil || *e == (Eyes{}) || e[0] == e[1] {
		for i := range o {
			o[i] = 1
		}
		return o
	}
	ax, ay, bx, by := e[0][0]*side, e[0][1]*side, e[1][0]*side, e[1][1]*side
	ed := math.Hypot(bx-ax, by-ay)
	ux, uy := (bx-ax)/ed, (by-ay)/ed
	cx, cy := (ax+bx)/2, (ay+by)/2
	spot := func(x, y, sx, sy float64) func(px, py float64) float64 {
		return func(px, py float64) float64 {
			dx, dy := px-x, py-y
			a, b := (dx*ux+dy*uy)/sx, (-dx*uy+dy*ux)/sy
			// flat inside, soft at the edge
			return 1 / (1 + math.Exp((math.Hypot(a, b)-1)*6))
		}
	}
	down := func(d float64) (float64, float64) { return cx - uy*d*ed, cy + ux*d*ed }
	mx, my := down(1.1)
	fx, fy := down(.5)
	left, right := spot(ax, ay, .42*ed, .32*ed), spot(bx, by, .42*ed, .32*ed)
	mouth, face := spot(mx, my, .55*ed, .32*ed), spot(fx, fy, 1.05*ed, 1.4*ed)
	for i := range o {
		x, y := float64(i%side), float64(i/side)
		o[i] = max(left(x, y), right(x, y), mouth(x, y), .1+.4*face(x, y))
	}
	return o
}
