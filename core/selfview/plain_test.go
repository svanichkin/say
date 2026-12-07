package selfview

import (
	"testing"

	"github.com/svanichkin/say/codec"
)

// A picture being taken: the camera's frame as it is, what its middle
// square leaves out darker; Take holds the latest (shown instead of the
// camera's) until Release; SetPlain off lets it go.
func TestPlainTake(t *testing.T) {
	defer SetPlain(false)
	frame := func(y byte) codec.Frame {
		f := codec.Frame{Width: 6, Height: 4, Data: make([]byte, 6*4*3)}
		for i := 0; i < 6*4; i++ {
			f.Data[3*i], f.Data[3*i+1], f.Data[3*i+2] = y, 128, 128
		}
		return f
	}
	if _, ok := Take(); ok {
		t.Fatal("taken without SetPlain")
	}
	SetPlain(true)
	if _, ok := Take(); ok {
		t.Fatal("taken before any frame")
	}
	s := shown(frame(150))
	if s.Data[0] != 50 || s.Data[3*1] != 150 || s.Data[3*5] != 50 { // x 0 and 5 out of the square 1..4
		t.Fatalf("the sides not darker, the middle not kept: %v", s.Data[:18])
	}
	f, ok := Take()
	if !ok || f.Data[3] != 150 || !Taken() {
		t.Fatalf("take: %v %v", ok, f.Data[:6])
	}
	if s = shown(frame(90)); s.Data[3] != 150 {
		t.Fatalf("the frame held not shown: %d", s.Data[3])
	}
	Release()
	if s = shown(frame(90)); s.Data[3] != 90 || Taken() {
		t.Fatalf("released: %d", s.Data[3])
	}
	Take()
	SetPlain(false)
	if Taken() {
		t.Fatal("still held after SetPlain off")
	}
}
