package face

import (
	"math"
	"math/rand"
	"testing"
)

// The kernels give what plain Go gives, for any count, and touch nothing
// past it.
func TestKernels(t *testing.T) {
	for n := range 70 {
		px, w := make([]float32, n), make([]float32, 8*n)
		for i := range px {
			px[i] = rand.Float32()*2 - 1
		}
		for i := range w {
			w[i] = rand.Float32()*2 - 1
		}
		var acc, want [8]float32
		for k := range acc {
			acc[k] = rand.Float32()
			want[k] = acc[k]
			for c := range px {
				want[k] += px[c] * w[8*c+k]
			}
		}
		madd8(&acc, px, w)
		for k := range acc {
			if math.Abs(float64(acc[k]-want[k])) > 1e-5*float64(n+1) {
				t.Fatal("madd8", n, k, acc[k], want[k])
			}
		}
		out, a := make([]float32, n+1), make([]float32, n)
		for i := range a {
			a[i], out[i] = rand.Float32(), 1
		}
		m := mulAddSIMD(out[:n], a, w[:n])
		for i := range out {
			want := float32(0)
			if i < n {
				want = 1
			}
			if i < m {
				want += a[i] * w[i]
			}
			if math.Abs(float64(out[i]-want)) > 1e-6 {
				t.Fatal("mulAdd", n, i, out[i], want)
			}
		}
	}
}

// A run's answer stays as it was when the next one uses its buffers, and
// several at once do not disturb each other.
func TestRunBuffers(t *testing.T) {
	once.Do(load)
	in := func(seed int64) []float32 {
		r := rand.New(rand.NewSource(seed))
		v := make([]float32, size*size*3)
		for i := range v {
			v[i] = r.Float32()*2 - 1
		}
		return v
	}
	var want [4][]float32
	for k := range want {
		o, err := net.run(in(int64(k)))
		if err != nil {
			t.Fatal(err)
		}
		want[k] = o[0]
	}
	done := make(chan bool)
	for k := range want {
		go func() {
			ok := true
			for range 5 {
				o, _ := net.run(in(int64(k)))
				for i := range o[0] {
					ok = ok && o[0][i] == want[k][i]
				}
			}
			done <- ok
		}()
	}
	for range want {
		if !<-done {
			t.Fatal("disturbed")
		}
	}
}

// A convolution of each shape gives what the plain sums give.
func TestConv(t *testing.T) {
	fill := func(n int) []float32 {
		v := make([]float32, n)
		for i := range v {
			v[i] = rand.Float32()*2 - 1
		}
		return v
	}
	for n := range 400 {
		H, W, C, oc := 1+rand.Intn(9), 1+rand.Intn(9), 1+rand.Intn(13), 1+rand.Intn(20)
		k, s, dw := 1+2*rand.Intn(3), 1+rand.Intn(2), n%2 == 0
		if n%4 == 1 {
			k, s, C = 1, 1, 4*(1+rand.Intn(4))
		}
		x := tensor{[]int{1, H, W, C}, fill(H * W * C)}
		w := tensor{[]int{oc, k, k, C}, nil}
		if dw {
			oc = C
			w.shape = []int{1, k, k, C}
		}
		w.data = fill(w.shape[0] * k * k * C)
		b := tensor{[]int{oc}, fill(oc)}
		var packed []float32
		if !dw {
			packed = pack(w)
		}
		y := conv(&arena{}, x, w, b, packed, s, s, true, dw)
		oh, ph := same(H, k, s)
		ow, pw := same(W, k, s)
		if len(y.data) != oh*ow*oc {
			t.Fatal("size")
		}
		for oy := range oh {
			for ox := range ow {
				for o := range oc {
					want := float64(b.data[o])
					for ky := range k {
						for kx := range k {
							iy, ix := oy*s+ky-ph, ox*s+kx-pw
							if iy < 0 || ix < 0 || iy >= H || ix >= W {
								continue
							}
							if dw {
								want += float64(x.data[(iy*W+ix)*C+o] * w.data[(ky*k+kx)*C+o])
								continue
							}
							for c := range C {
								want += float64(x.data[(iy*W+ix)*C+c] * w.data[((o*k+ky)*k+kx)*C+c])
							}
						}
					}
					if got := y.data[(oy*ow+ox)*oc+o]; math.Abs(float64(got)-want) > 1e-4 {
						t.Fatal(n, "H W C oc k s dw", H, W, C, oc, k, s, dw, "at", oy, ox, o, got, want)
					}
				}
			}
		}
	}
}
