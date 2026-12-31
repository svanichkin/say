package look

import (
	"image"
	"math"
	"math/rand/v2"
	"sync"
)

// The blue noise of Settings → Appearance (Face.Noise): a picture, or a
// video's frame, in black and white points, as large as chosen
// (Face.NoiseSize). Only what is shown: what is sent and kept stays as
// it is.

const (
	noiseFewest = 80 // at least so many points across a picture: a small one has them finer than chosen
	noiseTile   = 64 // the thresholds repeat after so many points
)

// NoiseStep is how much of Face.NoiseSize makes a point a pixel larger: from
// one pixel (0) to six (100).
const NoiseStep = 20

// NoiseDot is how many pixels, each way, a point of size (Shine.Noise) is in
// a picture shown w by h pixels: the same in every shape.
func NoiseDot(w, h, size int) int { return max(1, min(min(w, h)/noiseFewest, size)) }

// Noised is src (opaque) in blue noise with points of size, w by h pixels,
// as it is shown.
func Noised(src *image.RGBA, w, h, size int) *image.RGBA {
	return NoisedBy(src, w, h, NoiseDot(w, h, size))
}

// NoisedBy is Noised with points of dot pixels.
func NoisedBy(src *image.RGBA, w, h, dot int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, max(0, w), max(0, h)))
	if src.Rect.Empty() || w <= 0 || h <= 0 || dot <= 0 {
		return out
	}
	cols, rows := (w+dot-1)/dot, (h+dot-1)/dot
	l := lightness(src, cols, rows, float64(w)/float64(dot), float64(h)/float64(dot))
	tone := noiseTone(l, cols, rows)
	thr := noiseThresholds()
	row := make([]byte, w*4)
	for y := range rows {
		up, down := max(0, y-1)*cols, min(rows-1, y+1)*cols
		for x := range cols {
			a, b := max(0, x-1), min(cols-1, x+1)
			v := int(tone[l[y*cols+x]])
			// its edges a little sharper: by how it differs from the mean round it
			m := 0
			for _, o := range [3]int{up, y * cols, down} {
				m += int(tone[l[o+a]]) + int(tone[l[o+x]]) + int(tone[l[o+b]])
			}
			v = max(0, min(255, v+(9*v-m)*4/45))
			c := byte(0)
			if noiseCurve[v] > thr[y%noiseTile*noiseTile+x%noiseTile] {
				c = 255
			}
			for p := x * dot * 4; p < min(w, (x+1)*dot)*4; p += 4 {
				row[p], row[p+1], row[p+2], row[p+3] = c, c, c, 255
			}
		}
		for q := y * dot; q < min(h, (y+1)*dot); q++ {
			copy(out.Pix[q*out.Stride:], row)
		}
	}
	return out
}

// lightness is src's, 0 to 255, at cols by rows points, wide by high of
// which cover it.
func lightness(src *image.RGBA, cols, rows int, wide, high float64) []byte {
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	// A point takes the pixels under it; smaller than a pixel, what is
	// between the two nearest.
	type span struct {
		from, to int // the pixels
		part     int // of 256, the second's (to = from + 1)
		mixed    bool
	}
	spans := func(n, sn int, size float64) []span {
		k := float64(sn) / size
		s := make([]span, n)
		for i := range s {
			if k >= 1.5 {
				from := min(sn-1, int(float64(i)*k))
				s[i] = span{from: from, to: max(from+1, min(sn, int(float64(i+1)*k)))}
				continue
			}
			at := max(0, min(float64(sn-1), (float64(i)+.5)*k-.5))
			from := int(at)
			s[i] = span{from: from, to: min(sn-1, from+1), part: int((at - float64(from)) * 256), mixed: true}
		}
		return s
	}
	across, along := spans(cols, sw, wide), spans(rows, sh, high)
	luma := func(row []byte, x int) int {
		p := row[x*4 : x*4+3]
		return (77*int(p[0]) + 150*int(p[1]) + 29*int(p[2])) >> 8
	}
	in := func(row []byte, s span) int { // of 256 each
		if s.mixed {
			return luma(row, s.from)*(256-s.part) + luma(row, s.to)*s.part
		}
		sum := 0
		for x := s.from; x < s.to; x++ {
			sum += luma(row, x)
		}
		return sum * 256 / (s.to - s.from)
	}
	line := func(y int) []byte { return src.Pix[y*src.Stride:] }
	out := make([]byte, cols*rows)
	for y, v := range along {
		for x, s := range across {
			sum := 0
			if v.mixed {
				sum = (in(line(v.from), s)*(256-v.part) + in(line(v.to), s)*v.part) >> 8
			} else {
				for q := v.from; q < v.to; q++ {
					sum += in(line(q), s)
				}
				sum /= v.to - v.from
			}
			out[y*cols+x] = byte(min(255, sum>>8))
		}
	}
	return out
}

// noiseTone evens out the lightness l, by what is in the picture and in its
// middle (menus/dots' lightOfPhoto); a picture almost all of one light
// stays so, or its noise would be all there is to see.
func noiseTone(l []byte, cols, rows int) (tone [256]byte) {
	var all, mid [256]int
	n := 0
	for i, v := range l {
		all[v]++
		if x, y := i%cols, i/cols; x >= cols/4 && x < cols-cols/4 && y >= rows/4 && y < rows-rows/4 {
			mid[v]++
			n++
		}
	}
	under := func(h *[256]int, most int) float64 { // the light so many are not over
		for v, c := range h {
			if most -= c; most < 0 {
				return float64(v)
			}
		}
		return 255
	}
	lo, hi := under(&all, len(l)*2/100), under(&all, len(l)*98/100)
	if wide := 64.; hi-lo < wide {
		c := (lo + hi) / 2
		lo = max(0, min(255-wide, c-wide/2))
		hi = lo + wide
	}
	half := max(.02, min(.98, (under(&mid, n/2)-lo)/(hi-lo)))
	g := max(.55, min(1.2, math.Log(.62)/math.Log(half)))
	for v := range tone {
		tone[v] = byte(255*math.Pow(max(0, min(1, (float64(v)-lo)/(hi-lo))), g) + .5)
	}
	return tone
}

// noiseCurve: almost white is white, and the light is taken as the eye sees
// points.
var noiseCurve = func() (t [256]byte) {
	for v := range t {
		c := float64(v) / 255
		if c > .84 {
			c += (1 - c) * min(1, (c-.84)/.08)
		}
		t[v] = byte(255*math.Pow(min(1, c), 1.6) + .5)
	}
	return t
}()

// noiseThresholds are blue noise: a point is white where the light is over
// its own, 0 to 254. Void and cluster: the points are put one by one, each
// where there is most room, the tile going on into itself.
var noiseThresholds = sync.OnceValue(func() *[noiseTile * noiseTile]byte {
	const n = noiseTile * noiseTile
	const reach = 7
	var pull [2*reach + 1][2*reach + 1]float64
	for y := range pull {
		for x := range pull[y] {
			dx, dy := float64(x-reach), float64(y-reach)
			pull[y][x] = math.Exp(-(dx*dx + dy*dy) / (2 * 1.5 * 1.5))
		}
	}
	var full [n]float64
	var on [n]bool
	put := func(at int, sign float64) {
		on[at] = sign > 0
		for y := range pull {
			for x, p := range pull[y] {
				i := (at/noiseTile+y-reach+noiseTile)%noiseTile*noiseTile + (at%noiseTile+x-reach+noiseTile)%noiseTile
				full[i] += sign * p
			}
		}
	}
	// the one put with least room (put), or the empty place with most
	find := func(put bool) int {
		best := -1
		for i, v := range full {
			if on[i] == put && (best < 0 || put && v > full[best] || !put && v < full[best]) {
				best = i
			}
		}
		return best
	}
	rng := rand.New(rand.NewPCG(1, 2))
	first := n / 10
	for _, i := range rng.Perm(n)[:first] {
		put(i, 1)
	}
	for range 4 * n { // moved about until they lie evenly
		from := find(true)
		put(from, -1)
		to := find(false)
		put(to, 1)
		if to == from {
			break
		}
	}
	began, was := full, on
	var rank [n]int
	for k := first - 1; k >= 0; k-- {
		i := find(true)
		rank[i] = k
		put(i, -1)
	}
	full, on = began, was
	for k := first; k < n; k++ {
		i := find(false)
		rank[i] = k
		put(i, 1)
	}
	thr := new([n]byte)
	for i, k := range rank {
		thr[i] = byte(k * 255 / n)
	}
	return thr
})
