//go:build darwin && !ios && cgo

package ui

import (
	"github.com/skip2/go-qrcode"
	"github.com/svanichkin/say/menus"
	"image"
	"testing"
)

func TestScanMirroredPair(t *testing.T) {
	const link = "say://pair/201:abcd:1234:5678:abcd:abcd:abcd:1234#ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	for _, s := range []string{link, "https://example.org"} {
		q, err := qrcode.New(s, qrcode.Medium)
		if err != nil {
			t.Fatal(err)
		}
		src := q.Image(240)
		img := image.NewRGBA(image.Rect(0, 0, 352, 288))
		for y := range 240 {
			for x := range 240 {
				img.Set(56+239-x, 24+y, src.At(x, y))
			}
		}
		got := scanPair(352, 288, img.Pix)
		if s == link && (got != s || !menus.PairingCode(got)) || s != link && got != "" {
			t.Fatalf("scan %q: %q", s, got)
		}
	}
}

func TestTerminalPairQR(t *testing.T) {
	const link = "say://pair/201:abcd:1234:5678:abcd:abcd:abcd:1234#ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	code, err := qrcode.New(link, qrcode.Medium)
	if err != nil {
		t.Fatal(err)
	}
	modules := code.Bitmap()
	for _, width := range []int{len(modules) + 20, len(modules)} {
		q := sizeTerminalQR(modules, width, 80, 70)
		cv := newCanvas(q.cols, q.rows)
		q.draw(cv, 1, 1, q.cols, q.rows, 1, q.rows)
		w, h := q.cols*12, q.rows*24
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				cell := cv.g.Cells[y/24*q.cols+x/12]
				mask := blockMask(cell.Text)
				c := cell.Bg
				if mask&(1<<((y%24/12)*2+x%12/6)) != 0 {
					c = cell.Fg
				}
				img.SetRGBA(x, y, c)
			}
		}
		if got := scanPair(w, h, img.Pix); got != link {
			t.Errorf("%dx%d terminal QR did not scan", q.cols, q.rows)
		}
	}
}
