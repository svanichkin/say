//go:build arm64 && !purego

package face

//go:noescape
func madd8NEON(acc, px, w *float32, n int)

//go:noescape
func pointRowNEON(out, px, w, bias *float32, in, eights, pixels, outStep int)

//go:noescape
func mulAddNEON(out, a, b *float32, n int)

// madd8 adds to acc the inputs px, each times its eight of w.
func madd8(acc *[8]float32, px, w []float32) {
	if len(px) > 0 {
		_ = w[8*len(px)-1]
		madd8NEON(&acc[0], &px[0], &w[0], len(px))
	}
}

// mulAddSIMD does out[i] += a[i]*b[i] for the first of out, and says how many.
func mulAddSIMD(out, a, b []float32) int {
	n := len(out) &^ 7
	if n > 0 {
		_, _ = a[n-1], b[n-1]
		mulAddNEON(&out[0], &a[0], &b[0], n)
	}
	return n
}

// pointRow is a row of a 1x1 convolution of in inputs and outs outputs to a
// pixel, w packed, bias of whole eights; false: not done here. out has room
// for seven values more than the row's.
func pointRow(out, px, w, bias []float32, in, outs int) bool {
	eights, pixels := (outs+7)/8, len(px)/in
	if in%4 != 0 || pixels == 0 || len(out) < outs*(pixels-1)+8*eights {
		return false
	}
	_, _ = w[8*eights*in-1], bias[8*eights-1]
	pointRowNEON(&out[0], &px[0], &w[0], &bias[0], in, eights, pixels, 4*outs)
	return true
}
