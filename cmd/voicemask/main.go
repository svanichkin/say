// Command voicemask is the prototype of the incognito voice: it reads
// DIR/src.raw (16 kHz mono s16le, as G.722 hears it) and writes one WAV per
// mask into DIR. The chosen mask is B-glitch-cyborg (drift.go): an LPC
// vocoder whose pitch, formants, breath, comb and bit depth wander in time.
//
//	/usr/bin/say -v Milena -o DIR/src.aiff "..."
//	ffmpeg -i DIR/src.aiff -ac 1 -ar 16000 -f s16le DIR/src.raw
//	go run ./cmd/voicemask DIR          # the fixed masks 1–6
//	go run ./cmd/voicemask DIR drift    # the drifting masks A–D
package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/rand"
	"os"
)

const sr = 16000.0

func readRaw(p string) []float64 {
	b, err := os.ReadFile(p)
	if err != nil {
		panic(err)
	}
	x := make([]float64, len(b)/2)
	for i := range x {
		x[i] = float64(int16(binary.LittleEndian.Uint16(b[2*i:]))) / 32768
	}
	return x
}

func writeWav(p string, x []float64) {
	// normalise to -1 dBFS peak
	pk := 1e-9
	for _, v := range x {
		pk = math.Max(pk, math.Abs(v))
	}
	g := 0.89 / pk
	f, _ := os.Create(p)
	defer f.Close()
	n := len(x)
	hdr := []any{[]byte("RIFF"), uint32(36 + 2*n), []byte("WAVEfmt "), uint32(16), uint16(1), uint16(1),
		uint32(sr), uint32(sr * 2), uint16(2), uint16(16), []byte("data"), uint32(2 * n)}
	for _, h := range hdr {
		binary.Write(f, binary.LittleEndian, h)
	}
	buf := make([]byte, 2*n)
	for i, v := range x {
		binary.LittleEndian.PutUint16(buf[2*i:], uint16(int16(math.Max(-1, math.Min(1, v*g))*32767)))
	}
	f.Write(buf)
}

// ---------- LPC vocoder: the spectral envelope of the voice (what is said),
// excited by a source we choose (who seems to say it).

const order = 18

func lpc(fr []float64) ([]float64, float64) {
	r := make([]float64, order+1)
	for k := 0; k <= order; k++ {
		for i := k; i < len(fr); i++ {
			r[k] += fr[i] * fr[i-k]
		}
	}
	r[0] *= 1.0001
	a := make([]float64, order+1)
	a[0] = 1
	e := r[0] + 1e-12
	for i := 1; i <= order; i++ {
		acc := r[i]
		for j := 1; j < i; j++ {
			acc += a[j] * r[i-j]
		}
		k := -acc / e
		na := append([]float64(nil), a...)
		for j := 1; j < i; j++ {
			na[j] = a[j] + k*a[i-j]
		}
		na[i] = k
		a = na
		e *= 1 - k*k
	}
	return a, math.Sqrt(math.Max(e, 0) / float64(len(fr)))
}

// warp moves the formants: >1 up (smaller head), <1 down (bigger, darker).
// Done by resampling the analysis frame before LPC.
func warpFrame(fr []float64, w float64) []float64 {
	if w == 1 {
		return fr
	}
	o := make([]float64, len(fr))
	for i := range o {
		p := float64(i) * w
		j := int(p)
		if j+1 >= len(fr) {
			break
		}
		t := p - float64(j)
		o[i] = fr[j]*(1-t) + fr[j+1]*t
	}
	return o
}

type source func(i int) float64

func vocode(x []float64, src source, warp float64, unvoicedNoise bool) []float64 {
	N, H := 640, 160 // 40 ms window, 10 ms hop
	win := make([]float64, N)
	for i := range win {
		win[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(N))
	}
	pre := make([]float64, len(x))
	for i := range x { // pre-emphasis
		pre[i] = x[i]
		if i > 0 {
			pre[i] -= 0.94 * x[i-1]
		}
	}
	out := make([]float64, len(x)+N)
	mem := make([]float64, order+1)
	rng := rand.New(rand.NewSource(1))
	for s := 0; s+N <= len(pre); s += H {
		fr := make([]float64, N)
		zc := 0
		for i := range fr {
			fr[i] = pre[s+i] * win[i]
			if i > 0 && (pre[s+i] >= 0) != (pre[s+i-1] >= 0) {
				zc++
			}
		}
		a, g := lpc(warpFrame(fr, warp))
		noisy := unvoicedNoise && zc > N/5 // fricatives: hiss, not buzz
		for i := 0; i < H; i++ {
			n := s + i
			var e float64
			if noisy {
				e = (rng.Float64()*2 - 1) * 1.7
			} else {
				e = src(n)
			}
			y := g * e
			for j := 1; j <= order; j++ {
				y -= a[j] * mem[j-1]
			}
			copy(mem[1:], mem[:order])
			mem[0] = y
			out[n+N/2] += y
		}
	}
	// de-emphasis
	for i := 1; i < len(out); i++ {
		out[i] += 0.94 * out[i-1]
	}
	return out[:len(x)]
}

// ---------- sources

func saw(f float64) source { // band-limited-ish saw, unit power
	ph := 0.0
	return func(int) float64 {
		ph += f / sr
		ph -= math.Floor(ph)
		return (2*ph - 1) * 1.73
	}
}

func pulse(f float64) source { // buzzy glottal-like pulse train
	ph := 0.0
	return func(int) float64 {
		ph += f / sr
		if ph >= 1 {
			ph -= 1
			return math.Sqrt(sr / f)
		}
		return 0
	}
}

func chord(fs ...float64) source {
	ss := make([]source, len(fs))
	for i, f := range fs {
		ss[i] = saw(f)
	}
	return func(n int) float64 {
		v := 0.0
		for _, s := range ss {
			v += s(n)
		}
		return v / math.Sqrt(float64(len(ss)))
	}
}

// ---------- simple effects

func pitchShift(x []float64, ratio float64) []float64 { // granular OLA, 50 ms grains
	G := 800
	out := make([]float64, len(x))
	for s := 0; s+G < len(x); s += G / 2 {
		for i := 0; i < G; i++ {
			p := float64(s) + float64(i)*ratio
			j := int(p)
			if j+1 >= len(x) {
				break
			}
			t := p - float64(j)
			w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(G))
			out[s+i] += w * (x[j]*(1-t) + x[j+1]*t)
		}
	}
	return out
}

func ring(x []float64, f float64) []float64 {
	o := make([]float64, len(x))
	for i, v := range x {
		o[i] = v * math.Sin(2*math.Pi*f*float64(i)/sr)
	}
	return o
}

func comb(x []float64, ms, fb, mix float64) []float64 { // metallic resonance
	d := int(ms * sr / 1000)
	o := make([]float64, len(x))
	buf := make([]float64, len(x))
	for i, v := range x {
		y := v
		if i >= d {
			y += fb * buf[i-d]
		}
		buf[i] = y
		o[i] = (1-mix)*v + mix*y
	}
	return o
}

func crush(x []float64, bits int, hold int) []float64 {
	q := math.Pow(2, float64(bits-1))
	o := make([]float64, len(x))
	var h float64
	for i, v := range x {
		if i%hold == 0 {
			h = math.Round(v*q) / q
		}
		o[i] = h
	}
	return o
}

func drive(x []float64, k float64) []float64 {
	o := make([]float64, len(x))
	for i, v := range x {
		o[i] = math.Tanh(k*v) / math.Tanh(k)
	}
	return o
}

func norm(x []float64) []float64 {
	pk := 1e-9
	for _, v := range x {
		pk = math.Max(pk, math.Abs(v))
	}
	o := make([]float64, len(x))
	for i, v := range x {
		o[i] = v / pk
	}
	return o
}

func stutter(x []float64, seed int64) []float64 { // occasional 30 ms repeats: glitchy net
	return stutterP(x, seed, 0.06, 2)
}

// stutterP repeats a 30 ms piece reps times with probability p per piece.
func stutterP(x []float64, seed int64, p float64, reps int) []float64 {
	rng := rand.New(rand.NewSource(seed))
	o := append([]float64(nil), x...)
	L := 480
	for s := 0; s+4*L < len(x); s += L {
		if rng.Float64() < p {
			for r := 1; r <= reps; r++ {
				copy(o[s+r*L:s+(r+1)*L], x[s:s+L])
			}
			s += reps * L
		}
	}
	return o
}

func main() {
	dir := os.Args[1]
	x := readRaw(dir + "/src.raw")
	w := func(name string, y []float64) {
		writeWav(dir+"/"+name+".wav", y)
		fmt.Println(dir + "/" + name + ".wav")
	}
	if len(os.Args) > 2 && os.Args[2] == "drift" {
		driftMain(dir, x, w)
		return
	}
	w("0-original", x)
	// 1: plain pitch shift down, formants follow (the "simple" option)
	w("1-pitch-down", pitchShift(x, 0.72))
	// 2: monotone robot: the words on a fixed 95 Hz buzz, formants lowered
	w("2-robot-monotone", vocode(x, pulse(95), 0.85, true))
	// 3: cyberpunk android: monotone saw 110 Hz + metallic comb + ring 40 Hz
	{
		y := vocode(x, saw(110), 0.9, true)
		y = comb(norm(y), 7, 0.55, 0.6)
		y = ring(y, 40)
		w("3-cyber-android", y)
	}
	// 4: netrunner: chord excitation (two detuned low voices + fifth), bitcrush, drive
	{
		y := vocode(x, chord(73, 74.2, 110), 0.8, true)
		y = crush(drive(norm(y), 2.5), 6, 2)
		w("4-netrunner-chord", y)
	}
	// 5: corpo AI: high cold formants, 140 Hz saw, light comb, no noise
	w("5-corpo-ai", comb(norm(vocode(x, saw(140), 1.15, true)), 3, 0.4, 0.5))
	// 6: glitch ghost: whisper (noise-only) vocoder + ring + stutter
	{
		rng := rand.New(rand.NewSource(7))
		y := vocode(x, func(int) float64 { return (rng.Float64()*2 - 1) * 1.7 }, 0.8, false)
		y = stutter(ring(norm(y), 60), 3)
		w("6-glitch-whisper", y)
	}
}
