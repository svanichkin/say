// Package dots writes a face in some 500 bytes: a black and white picture,
// 160 by 160, its middle circle, in blue noise. Its points are taken along a
// spiral, each guessed from the ones before it by a small net that goes on
// learning as it reads, and come back to the pixel. It is the picture in an
// invitation (menus/invite.go), read there by docs/me/face.js, and ours in
// Say.
package dots

import (
	"image"
	"image/color"
	"sync"
	"sync/atomic"
)

// Write is the picture's middle circle in blue noise as bytes, by workers at
// once; nil: the picture is no picture. The spiral is laid every way, the
// lightest taken.
func Write(img image.Image, workers int) []byte {
	if img == nil || img.Bounds().Dx() < 2 || img.Bounds().Dy() < 2 {
		return nil
	}
	w, l := spiral(), lightOfPhoto(img)
	var (
		all  [turns][]byte
		wg   sync.WaitGroup
		next atomic.Int32
	)
	for range max(1, min(turns, workers)) {
		wg.Go(func() {
			for t := int(next.Add(1)) - 1; t < turns; t = int(next.Add(1)) - 1 {
				r := newEnc()
				newLive(w.put(w.under(l, t)), t).code(r, nil)
				all[t] = r.end()
			}
		})
	}
	wg.Wait()
	best := 0
	for t, z := range all {
		if len(z) < len(all[best]) {
			best = t
		}
	}
	c := check(best, all[best])
	return append([]byte{byte(best<<5 | c>>8), byte(c)}, all[best]...)
}

// check is 13 bits that tell a picture come whole from one cut short.
func check(t int, z []byte) int {
	c := t + 1
	for _, b := range z {
		c = (c*193 + int(b) + 1) % 8191
	}
	return c
}

// read is the points of what Write gave, and the way they lie; nil: not
// that, or not whole.
func read(z []byte) (b []int, t int) {
	if len(z) < 3 {
		return nil, 0
	}
	if t = int(z[0] >> 5); check(t, z[2:]) != int(z[0]&31)<<8|int(z[1]) {
		return nil, 0
	}
	b = make([]int, many)
	newLive(b, t).code(newDec(z[2:]), nil)
	return b, t
}

// Read is the picture of what Write gave, side pixels a side, a point a
// pixel, clear outside the circle; nil: not that, or not whole.
func Read(z []byte) image.Image {
	b, t := read(z)
	if b == nil {
		return nil
	}
	o := image.NewNRGBA(image.Rect(0, 0, side, side))
	for k, s := range &spiral().at {
		x, y := s.turn(t)
		v := uint8(255 * b[k])
		o.SetNRGBA(x, y, color.NRGBA{v, v, v, 255})
	}
	return o
}
