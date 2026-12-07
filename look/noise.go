package look

import (
	"math"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	"github.com/svanichkin/say/codec"
)

var noiseRandSeed uint64

// StaticPixels is a w x h picture of a TV's snow (the window's no-signal
// noise, and a picture lost on a bad path): each grain a pixel, smeared a
// little along its row as an analog picture's; each row a little brighter
// or darker than the next, now and then one much brighter; a darker band
// rolling down slowly (the hum). Grey: the window's effects tone it as any
// picture.
func StaticPixels(w, h int, now time.Time) *codec.Pixels {
	if w <= 0 || h <= 0 {
		return nil
	}
	buf := make([]byte, 3*w*h)
	y, chroma := buf[:w*h:w*h], buf[w*h:]
	for i := range chroma {
		chroma[i] = 128
	}
	rng := rand.NewPCG(uint64(now.UnixNano()), uint64(nextNoiseSeed()))
	// The hum: a band of a third of the picture, once down in 3 s.
	t := float64(now.UnixMilli()%3000) / 3000
	for r := range h {
		row := y[r*w : (r+1)*w]
		bits := rng.Uint64()
		gain := 0.88 + float64(bits&63)/63*0.24 // the row's own
		if bits>>6&255 == 0 {
			gain = 1.6 // a bright streak
		}
		if d := math.Abs(float64(r)/float64(h) - t); min(d, 1-d) < 1.0/6 {
			gain *= 0.75
		}
		prev := 128.0
		for x := 0; x < w; x += 4 {
			bits = rng.Uint64()
			for k := 0; k < 4 && x+k < w; k++ {
				// Two uniforms summed: most grains grey, some black or white.
				v := float64(bits>>(16*k)&255) + float64(bits>>(16*k+8)&255) - 255
				v = 128 + v*0.9
				prev = 0.6*v + 0.4*prev                                // smeared along the row
				row[x+k] = byte(math.Min(255, math.Max(0, prev*gain))) // the package has its own int max
			}
		}
	}
	return &codec.Pixels{W: w, H: h, Y: y, Cb: chroma[:w*h], Cr: chroma[w*h:]}
}

// NoiseRows fills rows r0 to r1 of f with the no-signal noise: a band of the
// picture that hung (network/udp's video bands).
func NoiseRows(f *codec.TextFrame, r0, r1 int) {
	n := NoiseTextFrame(f.Cols, r1-r0)
	if n == nil || r1 > f.Rows {
		return
	}
	o := r0 * f.Cols
	copy(f.Glyphs[o:], n.Glyphs)
	copy(f.FgYCbCr[3*o:], n.FgYCbCr)
	copy(f.BgYCbCr[3*o:], n.BgYCbCr)
}

// NoiseTextFrame is the no-signal noise in the terminal's cells: the window's
// snow (StaticPixels) at the cells' pixels, so that both show the same.
func NoiseTextFrame(cols, rows int) *codec.TextFrame {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	return noiseCellsOf(StaticPixels(cols*4, rows*8, time.Now()), cols, rows)
}

var noiseCells struct {
	sync.Mutex
	enc *codec.Encoder
}

// noiseCellsOf is a picture of the snow made cells (CellsOf), by an encoder
// of its own that holds nothing: every cell is new.
func noiseCellsOf(p *codec.Pixels, cols, rows int) *codec.TextFrame {
	noiseCells.Lock()
	defer noiseCells.Unlock()
	if noiseCells.enc == nil {
		noiseCells.enc = codec.NewEncoder(false, 0, 0, false)
	}
	return CellsOf(noiseCells.enc, p, cols, rows)
}

// CellsOf is a picture made cells as video is (codec.Encoder.SelfView); nil
// when it cannot be.
func CellsOf(enc *codec.Encoder, p *codec.Pixels, cols, rows int) *codec.TextFrame {
	data := make([]byte, 3*p.W*p.H)
	for i := range p.W * p.H {
		data[3*i], data[3*i+1], data[3*i+2] = p.Y[i], p.Cb[i], p.Cr[i]
	}
	f, err := enc.SelfView(codec.Frame{Data: data, Width: p.W, Height: p.H}, cols, rows)
	if err != nil {
		return nil
	}
	return f
}

func nextNoiseSeed() int64 {
	now := uint64(time.Now().UnixNano())
	seed := atomic.AddUint64(&noiseRandSeed, now+1)
	return int64(seed ^ now)
}
