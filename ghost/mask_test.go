package ghost

import (
	"encoding/binary"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

// voiceLike is a vowel-ish test signal: a 120 Hz buzz with a wobbling
// pitch through two formant-like resonances, with pauses.
func voiceLike(n int) []int16 {
	out := make([]int16, n)
	var ph, y1, y2, z1, z2 float64
	for i := range out {
		t := float64(i) / Rate
		ph += (120 + 20*math.Sin(2*math.Pi*1.3*t)) / Rate
		ph -= math.Floor(ph)
		x := 2*ph - 1
		if math.Mod(t, 1.5) > 1.1 {
			x = 0 // a pause
		}
		y := x + 1.8*math.Cos(2*math.Pi*700/Rate)*0.97*y1 - 0.97*0.97*y2
		y2, y1 = y1, y
		z := y + 1.8*math.Cos(2*math.Pi*1200/Rate)*0.95*z1 - 0.95*0.95*z2
		z2, z1 = z1, z
		out[i] = int16(max(-1, min(1, z*0.004)) * 32767)
	}
	return out
}

func TestGhostMask(t *testing.T) {
	const frame = Rate / 50
	in := voiceLike(Rate * 6)
	out := append([]int16(nil), in...)
	m := NewMask(1, builtin["ghost"].Params())
	for i := 0; i+frame <= len(out); i += frame {
		m.Process(out[i : i+frame])
	}
	if rms(out) < rms(in)/10 {
		t.Fatalf("masked voice is near silent: rms %.0f vs %.0f in", rms(out), rms(in))
	}
	if rms(out) > 30000 {
		t.Fatalf("masked voice is clipping: rms %.0f", rms(out))
	}
	same := 0
	for i := range in {
		if in[i] == out[i] {
			same++
		}
	}
	if same > len(in)/4 {
		t.Fatalf("%d of %d samples unchanged", same, len(in))
	}
	// Silence stays (nearly) silent: no hum of its own between words.
	quiet := make([]int16, frame*50)
	m2 := NewMask(2, builtin["ghost"].Params())
	for i := 0; i+frame <= len(quiet); i += frame {
		m2.Process(quiet[i : i+frame])
	}
	if r := rms(quiet); r > 100 {
		t.Fatalf("silence came out at rms %.0f", r)
	}
}

// GHOST_IN=src.raw (8 kHz mono s16le) GHOST_OUT=out.raw go test -run
// TestGhostMaskFile ./ghost: the mask exactly as a call sends it.
func TestGhostMaskFile(t *testing.T) {
	inPath, outPath := os.Getenv("GHOST_IN"), os.Getenv("GHOST_OUT")
	if inPath == "" || outPath == "" {
		t.Skip("GHOST_IN and GHOST_OUT not set")
	}
	b, err := os.ReadFile(inPath)
	if err != nil {
		t.Fatal(err)
	}
	s := make([]int16, len(b)/2)
	for i := range s {
		s[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	const frame = Rate / 50
	p := builtin["ghost"].Params()
	if v, ok := builtin[os.Getenv("GHOST_VOICE")]; ok { // GHOST_VOICE=robot
		p = v.Params()
	}
	if set := os.Getenv("GHOST_SET"); set != "" { // GHOST_SET=echo=0.5,radio=1: the ghost with these knobs
		v, _ := Factory("ghost")
		for _, kv := range strings.Split(set, ",") {
			k, x, _ := strings.Cut(kv, "=")
			v[k], _ = strconv.ParseFloat(x, 64)
		}
		p = v.Params()
	}
	m := NewMask(5, p)
	for i := 0; i+frame <= len(s); i += frame {
		m.Process(s[i : i+frame])
	}
	for i, v := range s {
		binary.LittleEndian.PutUint16(b[2*i:], uint16(v))
	}
	if err := os.WriteFile(outPath, b, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("rms %.0f", rms(s))
}

func rms(s []int16) float64 {
	var e float64
	for _, v := range s {
		e += float64(v) * float64(v)
	}
	return math.Sqrt(e / float64(max(len(s), 1)))
}

// Glitch at its most repeats some 20 ms pieces; at none, never.
func TestGlitch(t *testing.T) {
	repeats := func(glitch float64) int {
		v, _ := Factory("ghost")
		v["glitch"] = glitch
		m := NewMask(3, v.Params())
		s := voiceLike(Rate * 20)
		for i := 0; i+piece <= len(s); i += piece {
			m.Process(s[i : i+piece])
		}
		n := 0
		for i := 2 * piece; i+piece <= len(s); i += piece {
			same := true
			for j := 0; j < piece; j++ {
				if s[i+j] != s[i-piece+j] {
					same = false
					break
				}
			}
			if same && rms(s[i:i+piece]) > 50 {
				n++
			}
		}
		return n
	}
	if n := repeats(0); n != 0 {
		t.Fatalf("no glitch, yet %d pieces repeated", n)
	}
	if n := repeats(1); n < 20 {
		t.Fatalf("the most glitch repeated only %d pieces in 20 s", n)
	}
}
