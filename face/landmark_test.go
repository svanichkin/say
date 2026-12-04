package face

import (
	"encoding/binary"
	"math"
	"os"
	"testing"
	"time"
)

// The landmarks model run here gives what TFLite gives (LANDMARK_REF).
func TestLandmarksMatchTFLite(t *testing.T) {
	path := os.Getenv("LANDMARK_REF")
	if path == "" {
		t.Skip("LANDMARK_REF not set")
	}
	b, _ := os.ReadFile(path)
	f := make([]float32, len(b)/4)
	for i := range f {
		f[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	n := 256 * 256 * 3
	in, pts, presence := f[:n], f[n:n+1434], f[n+1434]
	m, err := loadModel(landmarkData)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Now()
	outs, err := m.run(in)
	if err != nil {
		t.Fatal(err)
	}
	took := time.Since(t0)
	var got []float32
	var gotP float32
	for _, o := range outs {
		if len(o) == 1434 {
			got = o
		}
	}
	gotP = outs[1][0]
	d := 0.0
	for i := range pts {
		d = math.Max(d, math.Abs(float64(got[i]-pts[i])))
	}
	t.Logf("points off by %.4f (of 256), presence %.4f vs %.4f; %v", d, gotP, presence, took)
	if d > 0.05 {
		t.Fatal("not what TFLite gives")
	}
}
