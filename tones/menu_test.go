package tones

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// Every menu sound is short, not silent and not loud.
func TestMenuSounds(t *testing.T) {
	for _, s := range MenuSounds {
		pcm := s.Make()
		if n := len(pcm); n == 0 || n > Rate/4 {
			t.Errorf("%s: %d samples", s.Name, n)
		}
		peak := 0
		for _, v := range pcm {
			peak = max(peak, abs(int(v)))
		}
		if peak < 300 || peak > 32767/10 {
			t.Errorf("%s: peak %d", s.Name, peak)
		}
	}
}

// TONES_OUT=<folder> go test -run TestMenuSoundsFiles ./tones: each as a WAV.
func TestMenuSoundsFiles(t *testing.T) {
	dir := os.Getenv("TONES_OUT")
	if dir == "" {
		t.Skip("TONES_OUT not set")
	}
	for i, s := range MenuSounds {
		pcm := s.Make()
		f, err := os.Create(filepath.Join(dir, fmt2(i+1)+"-"+s.Name+".wav"))
		if err != nil {
			t.Fatal(err)
		}
		n := len(pcm)
		for _, h := range []any{[]byte("RIFF"), uint32(36 + 2*n), []byte("WAVEfmt "), uint32(16), uint16(1), uint16(1),
			uint32(Rate), uint32(Rate * 2), uint16(2), uint16(16), []byte("data"), uint32(2 * n)} {
			_ = binary.Write(f, binary.LittleEndian, h)
		}
		_ = binary.Write(f, binary.LittleEndian, pcm)
		f.Close()
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func fmt2(i int) string { return string(rune('0'+i/10)) + string(rune('0'+i%10)) }
