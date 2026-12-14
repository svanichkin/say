//go:build darwin || windows || ((linux || freebsd || netbsd) && cgo)

package gui

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// The colours' shader builds (it is made as a picture first needs it).
func TestSplitShader(t *testing.T) {
	if _, err := ebiten.NewShader([]byte(splitSource)); err != nil {
		t.Fatal(err)
	}
}

// A mask is made no larger than it is worth, its margin with it.
func TestFitted(t *testing.T) {
	if w, h, m := fitted(image.Pt(200, 100), 10, 720); w != 200 || h != 100 || m != 10 {
		t.Errorf("small: %d x %d, %d", w, h, m)
	}
	if w, h, m := fitted(image.Pt(1440, 720), 40, 720); w != 720 || h != 360 || m != 20 {
		t.Errorf("large: %d x %d, %d", w, h, m)
	}
}
