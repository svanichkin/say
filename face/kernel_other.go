//go:build (!arm64 && !amd64) || purego

package face

// madd8 adds to acc the inputs px, each times its eight of w.
func madd8(acc *[8]float32, px, w []float32) {
	for c, v := range px {
		q := w[8*c : 8*c+8 : 8*c+8]
		for k := range acc {
			acc[k] += v * q[k]
		}
	}
}

func mulAddSIMD(out, a, b []float32) int { return 0 }

func pointRow(out, px, w, bias []float32, in, outs int) bool { return false }
