package main

import (
	"math"
	"math/rand"
)

// wander is a smooth random value in [lo,hi]: new random targets every
// `every` seconds (jittered), joined by cosine interpolation. Never repeats.
func wander(seed int64, lo, hi, every float64, n int) []float64 {
	rng := rand.New(rand.NewSource(seed))
	o := make([]float64, n)
	a, b := rng.Float64(), rng.Float64()
	seg := int(every * sr * (0.6 + 0.8*rng.Float64()))
	pos := 0
	for i := range o {
		if pos >= seg {
			a, b = b, rng.Float64()
			seg = int(every * sr * (0.6 + 0.8*rng.Float64()))
			pos = 0
		}
		t := 0.5 - 0.5*math.Cos(math.Pi*float64(pos)/float64(seg))
		o[i] = lo + (hi-lo)*(a+(b-a)*t)
		pos++
	}
	return o
}

// jumpy is like wander but sometimes snaps (a glitch in the mask itself).
func jumpy(seed int64, lo, hi, every float64, n int) []float64 {
	rng := rand.New(rand.NewSource(seed))
	o := wander(seed+100, lo, hi, every, n)
	for i := 0; i < n; {
		if rng.Float64() < 0.15 {
			v := lo + (hi-lo)*rng.Float64()
			l := int(sr * (0.05 + 0.2*rng.Float64()))
			for j := i; j < i+l && j < n; j++ {
				o[j] = v
			}
			i += l
		} else {
			i += int(sr * 0.3)
		}
	}
	return o
}

// vocodeVar: the LPC vocoder with everything moving in time.
//
//	pitch[n]  - buzz frequency, Hz
//	warp[n]   - formant shift
//	breath[n] - 0 buzz .. 1 whisper
//	chord[n]  - 0 one voice .. 1 three detuned voices
func vocodeVar(x, pitch, warp, breath, chord []float64) []float64 {
	N, H := 640, 160
	win := make([]float64, N)
	for i := range win {
		win[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(N))
	}
	pre := make([]float64, len(x))
	for i := range x {
		pre[i] = x[i]
		if i > 0 {
			pre[i] -= 0.94 * x[i-1]
		}
	}
	out := make([]float64, len(x)+N)
	mem := make([]float64, order+1)
	rng := rand.New(rand.NewSource(1))
	var ph [3]float64
	det := [3]float64{1, 1.0137, 1.4983}
	for s := 0; s+N <= len(pre); s += H {
		fr := make([]float64, N)
		zc := 0
		for i := range fr {
			fr[i] = pre[s+i] * win[i]
			if i > 0 && (pre[s+i] >= 0) != (pre[s+i-1] >= 0) {
				zc++
			}
		}
		a, g := lpc(warpFrame(fr, warp[s]))
		fric := zc > N/5
		for i := 0; i < H; i++ {
			n := s + i
			noise := (rng.Float64()*2 - 1) * 1.7
			var buzz float64
			for k := 0; k < 3; k++ {
				ph[k] += pitch[n] * det[k] / sr
				ph[k] -= math.Floor(ph[k])
			}
			buzz = (2*ph[0] - 1) * 1.73
			c := chord[n]
			buzz = buzz*(1-c*0.4) + c*((2*ph[1]-1)+(2*ph[2]-1))*1.2
			br := breath[n]
			if fric {
				br = 1
			}
			e := buzz*(1-br) + noise*br
			y := g * e
			for j := 1; j <= order; j++ {
				y -= a[j] * mem[j-1]
			}
			copy(mem[1:], mem[:order])
			mem[0] = y
			out[n+N/2] += y
		}
	}
	for i := 1; i < len(out); i++ {
		out[i] += 0.94 * out[i-1]
	}
	return out[:len(x)]
}

func ringVar(x, f []float64) []float64 {
	o := make([]float64, len(x))
	ph := 0.0
	for i, v := range x {
		ph += 2 * math.Pi * f[i] / sr
		o[i] = v * math.Sin(ph)
	}
	return o
}

func mix(x, y, m []float64) []float64 { // m: 0 → x, 1 → y
	o := make([]float64, len(x))
	for i := range x {
		o[i] = x[i]*(1-m[i]) + y[i]*m[i]
	}
	return o
}

func combVar(x, ms []float64, fb float64) []float64 {
	o := make([]float64, len(x))
	for i, v := range x {
		d := ms[i] * sr / 1000
		j := float64(i) - d
		y := v
		if j >= 1 {
			k := int(j)
			t := j - float64(k)
			y += fb * (o[k]*(1-t) + o[k+1]*t)
		}
		o[i] = y
	}
	return o
}

func crushVar(x, bits []float64, hold int) []float64 {
	o := make([]float64, len(x))
	var h float64
	for i, v := range x {
		if i%hold == 0 {
			q := math.Pow(2, bits[i]-1)
			h = math.Round(v*q) / q
		}
		o[i] = h
	}
	return o
}

func driftMain(dir string, x []float64, w func(string, []float64)) {
	n := len(x)
	// A: glitch whisper that drifts: formants wander, ring frequency
	// wanders, sometimes a buzz shows through the whisper.
	{
		y := vocodeVar(x, wander(1, 70, 160, 1.5, n), wander(2, 0.72, 1.18, 1.2, n),
			wander(3, 0.5, 1, 2, n), wander(4, 0, 1, 2.5, n))
		y = ringVar(norm(y), wander(5, 25, 90, 1.0, n))
		w("A-glitch-drift", stutter(y, 3))
	}
	// B: glitch cyborg: buzz and whisper trade places, pitch and formants
	// jump now and then, metallic comb sweeps, the bits drop.
	{
		y := vocodeVar(x, jumpy(11, 60, 190, 1.0, n), jumpy(12, 0.7, 1.2, 0.9, n),
			wander(13, 0, 1, 1.3, n), wander(14, 0, 1, 1.8, n))
		y = combVar(norm(y), wander(15, 2, 9, 1.1, n), 0.5)
		y = crushVar(drive(norm(y), 2), wander(16, 5, 9, 1.4, n), 2)
		w("B-glitch-cyborg", stutter(y, 5))
	}
	// B1–B4: B made clearer — fewer stutters, less whisper, finer bits.
	cy := func(name string, breathHi, stutP float64, reps int, bitsLo, bitsHi, fb float64) {
		y := vocodeVar(x, jumpy(11, 60, 190, 1.0, n), jumpy(12, 0.7, 1.2, 0.9, n),
			wander(13, 0, breathHi, 1.3, n), wander(14, 0, 1, 1.8, n))
		y = combVar(norm(y), wander(15, 2, 9, 1.1, n), fb)
		y = crushVar(drive(norm(y), 2), wander(16, bitsLo, bitsHi, 1.4, n), 2)
		if stutP > 0 {
			y = stutterP(y, 5, stutP, reps)
		}
		w(name, y)
	}
	cy("B1-cyborg-less", 0.5, 0.03, 2, 5, 9, 0.5)
	cy("B2-cyborg-clearer", 0.3, 0.015, 1, 6, 10, 0.5)
	cy("B3-cyborg-clean", 0.15, 0.008, 1, 7, 11, 0.4)
	cy("B4-cyborg-words", 0.05, 0, 0, 8, 12, 0.35)
	// C: fast drift: everything changes several times a second — a voice
	// that never settles (hardest to recognise, harder to listen to).
	{
		y := vocodeVar(x, wander(21, 55, 200, 0.35, n), wander(22, 0.68, 1.25, 0.3, n),
			wander(23, 0.3, 1, 0.5, n), wander(24, 0, 1, 0.6, n))
		y = mix(norm(y), ringVar(norm(y), wander(25, 20, 120, 0.4, n)), wander(26, 0.2, 1, 0.7, n))
		w("C-glitch-fast", stutter(y, 9))
	}
	// D: slow drift: the mask turns into another one over ~4 s (calmer,
	// clearer words, still never the same voice twice).
	{
		y := vocodeVar(x, wander(31, 65, 150, 4, n), wander(32, 0.75, 1.15, 4, n),
			wander(33, 0.4, 1, 5, n), wander(34, 0, 1, 6, n))
		y = ringVar(norm(y), wander(35, 30, 70, 3, n))
		w("D-glitch-slow", stutter(y, 3))
	}
}
