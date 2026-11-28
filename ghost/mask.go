// Package ghost is ghost mode's voice («режим призрак»): our voice replaced
// before the encoder, so the peer never gets it, and the voices to choose
// from, tuned in the settings.
//
// The mask is an LPC vocoder: it keeps what is said (the spectral envelope
// of each 40 ms window) and drops who says it. The envelope is driven by a
// buzz whose pitch, the formant shift, the chord of detuned voices and the
// breath all wander slowly in time, then a sweeping metallic comb, drive and
// a gentle low-pass; the level follows the voice's. The processing never
// stays the same, so it cannot be tuned back. Tried by ear and dropped: bit
// crushing, sample hold and stutters (they hissed or were not wanted), the
// film robot's ring modulation, a high android, formants lifted.
package ghost

import (
	"math"
	"math/rand"
	"sync/atomic"
)

// Rate is the mask's sample rate: a call's voice.
const Rate = 8000

const (
	order  = 10                    // LPC order for 8 kHz
	win    = Rate / 25             // 40 ms analysis window
	hop    = Rate / 100            // 10 ms
	pre    = 0.94                  // pre-emphasis
	follow = 1.0 / (Rate * 3 / 10) // level followers: ~0.3 s
	combN  = Rate*12/1000 + 2      // the comb's longest delay, samples
)

// Params are the ranges the mask wanders in (made from a voice's knobs,
// Voice.Params).
type Params struct {
	PitchLo, PitchHi float64 // the buzz, Hz
	WarpLo, WarpHi   float64 // the formant shift (<1 down, >1 up)
	ChordHi          float64 // how much of the detuned voices, 0..1
	Sub              float64 // a square an octave below the buzz (bass), 0..1
	CombLo, CombHi   float64 // the metallic comb's delay wanders in this range, ms
	CombFb           float64 // and its feedback
	FricZC           float64 // zero crossings per sample above which a window is a hiss (s, sh)
	FricMix          float64 // how much of such a window is whispered, 0..1
	Smooth           float64 // a one-pole low-pass on the output, 0..1 (1: none)
	Pace             float64 // seconds between the wandering's targets
	JumpP            float64 // the chance of a sudden snap of pitch or formants, every 0.3 s
	StutterP         float64 // the chance a 20 ms piece is followed by repeats of itself
	StutterMax       int     // up to this many repeats
	DropP            float64 // the chance a 20 ms piece drops out
	Source           int     // what the buzz is: SourceSaw, SourceSquare, SourcePulse, SourceNoise
	Steps            float64 // the pitch only in steps of this many semitones (0: gliding)
	Radio            float64 // a walkie-talkie's narrow band and grit, 0..1
	Echo             float64 // echoes 180 ms apart, 0..1
	Tremolo          float64 // the level trembling ~7 times a second, 0..1
}

// The buzz's waves (Params.Source).
const (
	SourceSaw = iota
	SourceSquare
	SourcePulse
	SourceNoise
)

// wave is one period's sample at phase ph of a buzz at f Hz, of unit power
// (near enough).
func wave(src int, ph, f float64) float64 {
	switch src {
	case SourceSquare:
		if ph < 0.5 {
			return 1
		}
		return -1
	case SourcePulse:
		if ph < f/Rate { // one sample a period
			return math.Sqrt(Rate / f)
		}
		return 0
	}
	return (2*ph - 1) * 1.73
}

// wander is a smooth random value in [lo,hi]: a new random target every
// `every` seconds (jittered), reached by a cosine curve; sometimes (jumpP)
// it snaps to a random value for 50–250 ms. Its range and pace may change
// as it goes: it carries on from where it is.
type wander struct {
	rng          *rand.Rand
	lo, hi       float64
	every        float64
	jumpP        float64
	a, b         float64
	pos, seg     int
	snap         float64
	snapLeft     int
	untilJumpTry int
}

func newWander(seed int64) *wander {
	w := &wander{rng: rand.New(rand.NewSource(seed)), every: 1}
	w.a, w.b = w.rng.Float64(), w.rng.Float64()
	w.seg = w.segment()
	return w
}

func (w *wander) set(lo, hi, every, jumpP float64) {
	w.lo, w.hi, w.every, w.jumpP = lo, hi, max(0.05, every), jumpP
}

func (w *wander) segment() int {
	return max(1, int(w.every*Rate*(0.6+0.8*w.rng.Float64())))
}

func (w *wander) next() float64 {
	if w.pos >= w.seg {
		w.a, w.b = w.b, w.rng.Float64()
		w.seg, w.pos = w.segment(), 0
	}
	t := 0.5 - 0.5*math.Cos(math.Pi*float64(w.pos)/float64(w.seg))
	w.pos++
	v := w.lo + (w.hi-w.lo)*(w.a+(w.b-w.a)*t)
	if w.jumpP <= 0 {
		return v
	}
	if w.snapLeft > 0 {
		w.snapLeft--
		return w.lo + (w.hi-w.lo)*w.snap
	}
	if w.untilJumpTry--; w.untilJumpTry <= 0 {
		w.untilJumpTry = Rate * 3 / 10
		if w.rng.Float64() < w.jumpP {
			w.snap = w.rng.Float64()
			w.snapLeft = int(Rate * (0.05 + 0.2*w.rng.Float64()))
		}
	}
	return v
}

// Mask is one stream's voice mask. Process is for one goroutine; SetParams
// may be called from any, and is heard from the next 10 ms on.
type Mask struct {
	next atomic.Pointer[Params]
	p    Params

	rng                                *rand.Rand
	pitch, warp, breath, chord, combMs *wander

	in      [win]float64 // pre-emphasised input, newest last
	inPrev  float64
	fill    int // input samples since the last analysis
	out     [win + hop]float64
	outPos  int
	hann    [win]float64
	frame   [win]float64
	warped  [win]float64
	r, a, t [order + 1]float64
	mem     [order]float64
	ph      [4]float64
	deemph  float64
	comb    [combN]float64
	combPos int
	lp      float64
	inPow   float64 // the voice's power, followed over ~0.3 s
	outPow  float64 // and the mask's
	level   float64 // the gain that makes them equal

	// the glitch: 20 ms pieces, sometimes repeated or dropped
	piece    [piece]int16
	piecePos int
	repeat   int  // repeats of the last piece left
	drop     bool // this piece drops out

	bp      [5]float64 // the radio's band-pass (b0 b1 b2 a1 a2)
	bpX     [2]float64
	bpY     [2]float64
	tremPh  float64
	echo    [echoN]float64
	echoPos int
}

const (
	echoN     = Rate * 35 / 100 // the echo's line: 0.35 s
	echoDelay = Rate * 18 / 100 // 180 ms
)

// piece is the glitch's unit: 20 ms.
const piece = Rate / 50

// NewMask makes a mask with p; seed makes its wandering its own.
func NewMask(seed int64, p Params) *Mask {
	m := &Mask{
		rng:    rand.New(rand.NewSource(seed)),
		level:  1,
		pitch:  newWander(seed + 11),
		warp:   newWander(seed + 12),
		breath: newWander(seed + 13),
		chord:  newWander(seed + 14),
		combMs: newWander(seed + 15),
	}
	// the radio's band: 1.2 kHz, about 500 Hz to 2.8 kHz (RBJ, 0 dB peak)
	w := 2 * math.Pi * 1200 / Rate
	alpha := math.Sin(w) / (2 * 0.9)
	a0 := 1 + alpha
	m.bp = [5]float64{alpha / a0, 0, -alpha / a0, -2 * math.Cos(w) / a0, (1 - alpha) / a0}
	for i := range m.hann {
		m.hann[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(win))
	}
	m.apply(p)
	return m
}

// SetParams changes the voice as it plays.
func (m *Mask) SetParams(p Params) { m.next.Store(&p) }

func (m *Mask) apply(p Params) {
	m.p = p
	m.pitch.set(p.PitchLo, p.PitchHi, 1.0*p.Pace, p.JumpP)
	m.warp.set(p.WarpLo, p.WarpHi, 0.9*p.Pace, p.JumpP)
	m.breath.set(0, 0.15, 1.3*p.Pace, 0)
	m.chord.set(0, p.ChordHi, 1.8*p.Pace, 0)
	m.combMs.set(p.CombLo, p.CombHi, 1.1*p.Pace, 0)
}

// Process masks 8 kHz mono samples in place. The output lags the input by
// half a window (20 ms).
func (m *Mask) Process(pcm []int16) {
	for i, s := range pcm {
		x := float64(s) / 32768
		p := x - pre*m.inPrev
		m.inPrev = x
		m.inPow += follow * (x*x - m.inPow)
		copy(m.in[:], m.in[1:])
		m.in[win-1] = p
		if m.fill++; m.fill == hop {
			m.fill = 0
			if np := m.next.Swap(nil); np != nil {
				m.apply(*np)
			}
			m.synthesise()
		}
		y := m.out[m.outPos]
		m.out[m.outPos] = 0
		m.outPos = (m.outPos + 1) % len(m.out)
		pcm[i] = m.glitch(m.post(y))
	}
}

// glitch is a bad link: now and then the last 20 ms comes again (1..
// StutterMax times) instead of what follows, or a piece drops out (2 ms
// edges: a gap, not a click). The output keeps time: what a repeat covers
// is not sent.
func (m *Mask) glitch(v int16) int16 {
	p := m.piecePos
	if m.piecePos++; m.piecePos == piece {
		m.piecePos = 0
	}
	switch {
	case m.repeat > 0:
		v = m.piece[p]
	case m.drop:
		const edge = 16
		g := 0.0
		if p < edge {
			g = 1 - float64(p)/edge
		} else if p >= piece-edge {
			g = float64(p-(piece-edge)) / edge
		}
		v = int16(float64(v) * g)
	default:
		m.piece[p] = v
	}
	if m.piecePos == 0 { // a piece done: what the next one is
		if m.repeat > 0 {
			m.repeat--
			return v
		}
		m.drop = false
		switch x := m.rng.Float64(); {
		case x < m.p.StutterP:
			m.repeat = 1 + m.rng.Intn(max(1, m.p.StutterMax))
		case x < m.p.StutterP+m.p.DropP:
			m.drop = true
		}
	}
	return v
}

// synthesise analyses the last window and adds one hop of vocoded sound,
// half a window ahead in the output ring.
func (m *Mask) synthesise() {
	zc := 0
	for i := range m.frame {
		m.frame[i] = m.in[i] * m.hann[i]
		if i > 0 && (m.in[i] >= 0) != (m.in[i-1] >= 0) {
			zc++
		}
	}
	gain := m.lpc(m.warp.next())
	fric := float64(zc) > float64(win)*m.p.FricZC
	det := [4]float64{1, 1.0137, 1.4983, 0.5}
	for i := 0; i < hop; i++ {
		f, c, br := m.pitch.next(), m.chord.next(), m.breath.next()
		if m.p.Steps > 0 { // to the nearest step above 55 Hz
			n := math.Round(12*math.Log2(f/55)/m.p.Steps) * m.p.Steps
			f = 55 * math.Pow(2, n/12)
		}
		for k := range m.ph {
			m.ph[k] += f * det[k] / Rate
			m.ph[k] -= math.Floor(m.ph[k])
		}
		src := m.p.Source
		buzz := wave(src, m.ph[0], f)*(1-c*0.4) +
			c*(wave(src, m.ph[1], f*det[1])+wave(src, m.ph[2], f*det[2]))*0.7
		if m.p.Sub > 0 {
			sq := 1.0
			if m.ph[3] >= 0.5 {
				sq = -1
			}
			buzz = buzz*(1-m.p.Sub*0.5) + sq*m.p.Sub
		}
		if fric {
			br = max(br, m.p.FricMix)
		}
		if src == SourceNoise {
			br = 1
		}
		e := buzz*(1-br) + (m.rng.Float64()*2-1)*1.7*br
		y := gain * e
		for j := 1; j <= order; j++ {
			y -= m.a[j] * m.mem[j-1]
		}
		copy(m.mem[1:], m.mem[:order-1])
		m.mem[0] = y
		m.out[(m.outPos+win/2+i)%len(m.out)] += y
	}
}

// lpc fits the all-pole envelope of m.frame resampled by warp (formants up
// when warp > 1) into m.a and returns the excitation's gain.
func (m *Mask) lpc(warp float64) float64 {
	fr := m.frame[:]
	if warp != 1 {
		for i := range m.warped {
			p := float64(i) * warp
			j := int(p)
			if j+1 >= len(fr) {
				m.warped[i] = 0
				continue
			}
			t := p - float64(j)
			m.warped[i] = fr[j]*(1-t) + fr[j+1]*t
		}
		fr = m.warped[:]
	}
	for k := range m.r {
		var s float64
		for i := k; i < len(fr); i++ {
			s += fr[i] * fr[i-k]
		}
		m.r[k] = s
	}
	m.r[0] = m.r[0]*1.0001 + 1e-12
	clear(m.a[:])
	m.a[0] = 1
	e := m.r[0]
	for i := 1; i <= order; i++ {
		acc := m.r[i]
		for j := 1; j < i; j++ {
			acc += m.a[j] * m.r[i-j]
		}
		k := -acc / e
		m.t = m.a
		for j := 1; j < i; j++ {
			m.a[j] = m.t[j] + k*m.t[i-j]
		}
		m.a[i] = k
		e *= 1 - k*k
	}
	return math.Sqrt(max(e, 0) / float64(len(fr)))
}

// post: de-emphasis, the sweeping comb, drive, the low-pass, the level.
func (m *Mask) post(y float64) int16 {
	m.deemph = y + pre*m.deemph
	v := m.deemph * 0.5
	d := m.combMs.next() * Rate / 1000
	j := float64(m.combPos) - d
	for j < 0 {
		j += float64(len(m.comb))
	}
	k := int(j)
	t := j - float64(k)
	v += m.p.CombFb * (m.comb[k%len(m.comb)]*(1-t) + m.comb[(k+1)%len(m.comb)]*t)
	m.comb[m.combPos] = v
	m.combPos = (m.combPos + 1) % len(m.comb)
	v = math.Tanh(2*v) / math.Tanh(2)
	m.lp += m.p.Smooth * (v - m.lp)
	v = m.lp
	if m.p.Radio > 0 {
		b := m.bp
		y := b[0]*v + b[1]*m.bpX[0] + b[2]*m.bpX[1] - b[3]*m.bpY[0] - b[4]*m.bpY[1]
		m.bpX = [2]float64{v, m.bpX[0]}
		m.bpY = [2]float64{y, m.bpY[0]}
		v = v*(1-m.p.Radio) + m.p.Radio*math.Tanh(4*y)/2
	}
	if m.p.Tremolo > 0 {
		m.tremPh += 7.0 / Rate
		m.tremPh -= math.Floor(m.tremPh)
		v *= 1 - m.p.Tremolo*0.45*(1+math.Sin(2*math.Pi*m.tremPh))
	}
	if m.p.Echo > 0 {
		d := m.echo[(m.echoPos+echoN-echoDelay)%echoN]
		m.echo[m.echoPos] = v + m.p.Echo*0.4*d
		m.echoPos = (m.echoPos + 1) % echoN
		v += m.p.Echo * 0.6 * d
	}
	// As loud as the voice it replaces, whatever the voice: a low one comes
	// out of the vocoder quieter than a high one.
	m.outPow += follow * (v*v - m.outPow)
	if m.outPow > 1e-9 {
		want := min(4, max(0.25, math.Sqrt(m.inPow/m.outPow)))
		m.level += 0.0005 * (want - m.level)
	}
	return int16(max(-1, min(1, v*m.level)) * 32767)
}
