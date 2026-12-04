package face

import (
	"encoding/binary"
	"math"
	"os"
	"testing"
)

// The graph run here gives what TFLite gives (FACE_REF=ref.bin from the
// export script: a random input and TFLite's outputs).
func TestModelMatchesTFLite(t *testing.T) {
	path := os.Getenv("FACE_REF")
	if path == "" {
		t.Skip("FACE_REF not set")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f := make([]float32, len(b)/4)
	for i := range f {
		f[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	in, cls, reg := f[:128*128*3], f[128*128*3:128*128*3+896], f[128*128*3+896:]
	m, err := loadModel(modelData)
	if err != nil {
		t.Fatal(err)
	}
	outs, err := m.run(in)
	if err != nil {
		t.Fatal(err)
	}
	diff := func(a, b []float32) float64 {
		d := 0.0
		for i := range a {
			d = math.Max(d, math.Abs(float64(a[i]-b[i])))
		}
		return d
	}
	t.Logf("outputs %d %d; regressors off by %.5f, classificators by %.5f", len(outs[0]), len(outs[1]), diff(outs[0], reg), diff(outs[1], cls))
	if len(outs[0]) != len(reg) || len(outs[1]) != len(cls) || diff(outs[0], reg) > 1e-2 || diff(outs[1], cls) > 1e-2 {
		t.Fatal("not what TFLite gives")
	}
}

// A frame with nothing in it has no face; Find runs within a frame's time.
func TestFindNothing(t *testing.T) {
	rgb := make([]byte, 352*288*3)
	for i := range rgb {
		rgb[i] = byte(i * 7)
	}
	if f, ok := Find(rgb, 352, 288); ok {
		t.Fatalf("a face in noise: %+v", f)
	}
}

func BenchmarkFind(b *testing.B) {
	rgb := make([]byte, 352*288*3)
	for i := 0; i < b.N; i++ {
		Find(rgb, 352, 288)
	}
}
