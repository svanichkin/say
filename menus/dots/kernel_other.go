//go:build (!arm64 && !amd64) || purego

package dots

import "unsafe"

func sum96(acc, w *float32, rows *int32, xs *float32, n int) { sumRows(acc, w, rows, xs, n, 96) }
func sum24(acc, w *float32, rows *int32, xs *float32, n int) { sumRows(acc, w, rows, xs, n, 24) }
func sub96(w *float32, rows *int32, xs, v, rate *float32, n int) {
	subRows(w, rows, xs, v, *rate, n, 96)
}
func sub24(w *float32, rows *int32, xs, v, rate *float32, n int) {
	subRows(w, rows, xs, v, *rate, n, 24)
}

func rowOf(w *float32, r int32, wide int) []float32 {
	return unsafe.Slice((*float32)(unsafe.Add(unsafe.Pointer(w), int(r)*wide*4)), wide)
}

func sumRows(acc, w *float32, rows *int32, xs *float32, n, wide int) {
	a, x := unsafe.Slice(acc, wide), unsafe.Slice(xs, n)
	for i, r := range unsafe.Slice(rows, n) {
		for j, v := range rowOf(w, r, wide) {
			a[j] += mul32(v, x[i])
		}
	}
}

func subRows(w *float32, rows *int32, xs, v *float32, rate float32, n, wide int) {
	a, x := unsafe.Slice(v, wide), unsafe.Slice(xs, n)
	for i, r := range unsafe.Slice(rows, n) {
		o := rowOf(w, r, wide)
		for j := range o {
			o[j] -= mul32(rate, mul32(a[j], x[i]))
		}
	}
}

func dots96(out, w, v *float32, n int) {
	o, a := unsafe.Slice(out, n), unsafe.Slice(v, 96)
	for i := range o {
		s := float32(0)
		for j, x := range rowOf(w, int32(i), 96) {
			s += x * a[j]
		}
		o[i] = s
	}
}

var tellsBy [1][2]float64

func tells(e, c, a, v, w, s, _ *float64, n int) {
	eo, co, as, vs, ws := unsafe.Slice(e, n), unsafe.Slice(c, n), unsafe.Slice(a, n), unsafe.Slice(v, n), unsafe.Slice(w, n)
	for i := range eo {
		q := sq(as[i] / *s)
		eo[i] = ws[i] * (vs[i] - q) / *s
		co[i] = ws[i] * max(.02, q*(1-q)) / *s / *s
	}
}
