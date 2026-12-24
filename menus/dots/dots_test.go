package dots

import (
	"math"
	"testing"
)

func TestExact(t *testing.T) {
	off := func(a, b float64) bool { return math.Abs(a-b) > 1e-12*math.Max(1, math.Abs(b)) }
	for x := -40.; x < 40; x += .0137 {
		if off(exp(x), math.Exp(x)) {
			t.Fatalf("exp %v: %v, want %v", x, exp(x), math.Exp(x))
		}
	}
	for x := 1e-4; x < 1e4; x *= 1.0137 {
		if off(log(x), math.Log(x)) {
			t.Fatalf("log %v: %v, want %v", x, log(x), math.Log(x))
		}
	}
	for x := 0.; x < 600; x += .0137 {
		s, c := sincos(x)
		if S, C := math.Sincos(x); off(s, S) || off(c, C) {
			t.Fatalf("sincos %v: %v %v, want %v %v", x, s, c, S, C)
		}
	}
}
