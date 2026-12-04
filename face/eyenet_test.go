package face

import (
	"encoding/binary"
	"math"
	"os"
	"testing"
	"time"
)

// Say's own eye net (EYENET=eyes.blz, EYENET_REF=ref.bin from PyTorch: a
// random input and its output, NHWC) gives here what PyTorch gives.
func TestEyeNetMatchesTorch(t *testing.T) {
	mp, rp := os.Getenv("EYENET"), os.Getenv("EYENET_REF")
	if mp == "" || rp == "" {
		t.Skip("EYENET and EYENET_REF not set")
	}
	mb, err := os.ReadFile(mp)
	if err != nil {
		t.Fatal(err)
	}
	m, err := loadModel(mb)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(rp)
	f := make([]float32, len(b)/4)
	for i := range f {
		f[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	n := 1
	for _, d := range m.shapes[m.input] {
		n *= d
	}
	t0 := time.Now()
	outs, err := m.run(f[:n])
	if err != nil {
		t.Fatal(err)
	}
	took := time.Since(t0)
	want := f[n:]
	got := outs[0]
	for _, o := range outs[1:] {
		got = append(got, o...)
	}
	if len(got) != len(want) {
		t.Fatalf("%d outputs, want %d", len(got), len(want))
	}
	d := 0.0
	for i := range want {
		d = math.Max(d, math.Abs(float64(got[i]-want[i])))
	}
	t.Logf("off by %.6f; %v", d, took)
	if d > 1e-3 {
		t.Fatal("not what PyTorch gives")
	}
}
