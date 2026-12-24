package dots

import "math"

// The reader is a page in any browser and the writer any device, and both
// must guess every point alike to the last bit. So: every product that is
// added to something is rounded first (mul, mul32: else some processors
// multiply and add in one rounding), and the exponent, the logarithm and the
// sine are our own, of + − × / alone. docs/me/face.js does the same steps in
// the same order.

func mul(a, b float64) float64   { return float64(a * b) }
func mul32(a, b float32) float32 { return float32(a * b) }

const (
	ln2hi = 6.93147180369123816490e-01
	ln2lo = 1.90821492927058770002e-10
	twoPi = 2 * math.Pi
)

// factors are 1/n!, the series' from the tenth down.
var factors = [...]float64{1. / 3628800, 1. / 362880, 1. / 40320, 1. / 5040, 1. / 720, 1. / 120, 1. / 24, 1. / 6, 1. / 2, 1, 1}

// exp is e^x, x held to ±700.
func exp(x float64) float64 {
	x = max(-700, min(700, x))
	k := math.Floor(mul(x, 1/math.Ln2) + .5)
	r := x - mul(k, ln2hi) - mul(k, ln2lo)
	v := 1. / 39916800
	for _, c := range &factors {
		v = c + mul(v, r)
	}
	return v * math.Float64frombits(uint64(1023+int(k))<<52)
}

// log is x's natural logarithm, x > 0 and not among the least.
func log(x float64) float64 {
	b := math.Float64bits(x)
	k := float64(int(b>>52) - 1023)
	m := math.Float64frombits(b&(1<<52-1) | 1023<<52)
	if m > math.Sqrt2 {
		m, k = m/2, k+1
	}
	s := (m - 1) / (m + 1)
	q, v := mul(s, s), 0.0
	for i := 23.0; i > 0; i -= 2 {
		v = 1/i + mul(v, q)
	}
	return mul(k, math.Ln2) + mul(2*s, v)
}

// sincos: x from 0 up, some hundreds at most.
func sincos(x float64) (s, c float64) {
	k := math.Floor(mul(x, 2/math.Pi) + .5)
	r := x - mul(k, 1.5707963267341256) - mul(k, 6.077100506506192e-11)
	q := mul(r, r)
	s, c = 1, 1
	for i := 16.0; i > 0; i -= 2 {
		s = 1 - mul(s, q)/((i+1)*i)
		c = 1 - mul(c, q)/(i*(i-1))
	}
	s = mul(s, r)
	switch int(k) & 3 {
	case 1:
		return c, -s
	case 2:
		return -s, -c
	case 3:
		return -c, s
	}
	return s, c
}

func sq(x float64) float64 { return 1 / (1 + exp(-x)) }
func st(p float64) float64 {
	p = min(.999, max(.001, p))
	return log(p / (1 - p))
}
func within(v, most float64) float64 { return max(-most, min(most, v)) }
