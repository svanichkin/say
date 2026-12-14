package surface

import (
	"bytes"
	"image"
	"testing"
)

func TestHostInputRouting(t *testing.T) {
	for _, dpi := range []int{96, 120, 144, 192} {
		var events []Event
		h := Host{ID: 2, Send: func(e Event) { events = append(events, e) }}
		h.Layout(891*dpi/96, 595*dpi/96, dpi)
		h.Layout(h.Width, h.Height, dpi)
		r := h.Bounds()
		h.Mouse("click", r.Min.X-1, r.Min.Y)
		h.Mouse("click", r.Min.X, r.Min.Y)
		h.Mouse("click", r.Max.X-1, r.Max.Y-1)
		h.Mouse("click", r.Max.X, r.Max.Y-1)
		if len(events) != 3 || events[0].Scale != (dpi+95)/96 || events[1].X != 1 || events[1].Y != 1 || events[2].X != 111 || events[2].Y != 37 || !h.Active(2) || h.Active(1) {
			t.Fatalf("DPI %d: %+v", dpi, events)
		}
	}
}
func TestNativePixels(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 2, 1))
	copy(src.Pix, []byte{1, 2, 3, 255, 10, 20, 30, 255})
	got, _ := Pack(src, nil)
	clear(src.Pix)
	if !bytes.Equal(got, []byte{3, 2, 1, 255, 30, 20, 10, 255}) {
		t.Fatalf("BGRA %v", got)
	}
}

func TestPartialFrame(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 10, 10)).SubImage(image.Rect(2, 3, 8, 7)).(*image.RGBA)
	for i := range src.Pix {
		src.Pix[i] = byte(i)
	}
	want := make([]byte, 6*4*4)
	for y := 3; y < 7; y++ {
		for x := 2; x < 8; x++ {
			i, j := src.PixOffset(x, y), 4*((y-3)*6+x-2)
			copy(want[j:], []byte{src.Pix[i+2], src.Pix[i+1], src.Pix[i], 255})
		}
	}
	dst, rects := Pack(src, nil)
	if len(rects) != 0 || !bytes.Equal(dst, want) {
		t.Fatal("full frame stride")
	}
	dirty := []image.Rectangle{image.Rect(0, 2, 4, 5), image.Rect(7, 5, 10, 10), image.Rect(10, 10, 12, 12)}
	for _, r := range dirty {
		for p := r.Intersect(src.Rect); !p.Empty(); p.Min.Y++ {
			src.Pix[src.PixOffset(p.Min.X, p.Min.Y)]++
		}
	}
	data, rects := Pack(src, dirty)
	full, _ := Pack(src, nil)
	clear(src.Pix)
	if len(data) != 24 || len(rects) != 8 {
		t.Fatalf("unexpected patch %d %v", len(data), rects)
	}
	Apply(dst, 6, data, rects)
	if !bytes.Equal(dst, full) {
		t.Fatal("patch differs from full frame")
	}
}
