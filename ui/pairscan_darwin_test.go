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
