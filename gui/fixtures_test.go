package gui_test

import (
	"bytes"
	"testing"
	"testing/synctest"

	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/gui"
	"github.com/svanichkin/say/internal/uitest"
	"github.com/svanichkin/say/ui"
)

// TestBackendConformance compares one mounted surface through all the
// scene transitions with the reference renderer, freshly created for each
// snapshot.
func TestBackendConformance(t *testing.T) {
	if uitest.Isolate(t, "surface") == "" {
		return
	}
	synctest.Test(t, func(t *testing.T) {
		ui.SetPixelMode()
		in := gui.SayInput()
		surface, err := gui.NewSoftSurface(in, 100, 32, 8, 16)
		if err != nil {
			t.Fatal(err)
		}
		defer surface.Close()
		uitest.Walk(t, 100, 32, func(name string, g *cells.Grid) {
			got, _ := surface.Present(ui.RetainGrid(g))
			want, err := gui.Shot(g, g.Cols, g.Rows, 8, 16, in, true)
			if err != nil {
				t.Fatal(err)
			}
			if got == nil || !got.Bounds().Eq(want.Bounds()) {
				t.Fatalf("%s: invalid size", name)
			}
			if !bytes.Equal(got.Pix, want.Pix) {
				for i, v := range want.Pix {
					if got.Pix[i] != v {
						t.Errorf("%s: first mismatch at (%d,%d), channel %d = %d want %d", name, i%want.Stride/4, i/want.Stride, i%4, got.Pix[i], v)
						break
					}
				}
			}
		})
	})
}
