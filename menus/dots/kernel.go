//go:build (arm64 || amd64) && !purego

package dots

import "math"

// sum96 adds to acc the rows of w (96 numbers each) named in rows, each times
// its x, one after another; sum24, rows of 24.
//
//go:noescape
func sum96(acc, w *float32, rows *int32, xs *float32, n int)

//go:noescape
func sum24(acc, w *float32, rows *int32, xs *float32, n int)

// sub96 takes rate·(v·x) from those rows of w, x each row's; sub24.
//
//go:noescape
func sub96(w *float32, rows *int32, xs, v, rate *float32, n int)

//go:noescape
func sub24(w *float32, rows *int32, xs, v, rate *float32, n int)

// dots96 gives of each of n rows of w its sum of products with v.
//
//go:noescape
func dots96(out, w, v *float32, n int)

// tells is what lightOf adds up for each of n points: q = sq(a/s),
// e = w·(v−q)/s, c = w·max(.02, q·(1−q))/s/s, to the bit as Go would, for a/s
// within ±700; k: tellsBy. It goes by twos: one after the last is written.
//
//go:noescape
func tells(e, c, a, v, w, s, k *float64, n int)

// tellsBy are exp's numbers, and 1, .02, the exponent's 1023 and the sign,
// each twice.
var tellsBy = func() (o [18][2]float64) {
	k := append([]float64{1 / math.Ln2, .5, ln2hi, ln2lo, 1. / 39916800}, factors[:9]...)
	for i, v := range append(k, 1, .02, math.Float64frombits(1023), math.Float64frombits(1<<63)) {
		o[i] = [2]float64{v, v}
	}
	return
}()
