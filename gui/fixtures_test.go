package gui_test

import (
	"bytes"
	"crypto/sha256"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"

	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/gui"
	"github.com/svanichkin/say/internal/uitest"
	"github.com/svanichkin/say/ui"
)

func TestClassicFixtures(t *testing.T) {
	uitest.Run(t, []string{"classic"}, func(t *testing.T, mode string, record func(string, []byte)) {
		ui.SetPixelMode()
		in := gui.SayInput()
		uitest.Walk(t, 100, 32, func(name string, g *cells.Grid) {
			img, err := gui.Shot(g, g.Cols, g.Rows, 8, 16, in, true)
			if err != nil {
				t.Fatal(err)
			}
			var b bytes.Buffer
			if err := png.Encode(&b, img); err != nil {
				t.Fatal(err)
			}
			record(name+".png", b.Bytes())
		})
	})
}

// The native reference set is captured separately on macOS. Validate the
// samples on every platform without launching a window or recording over them.
func TestVisualFixtures(t *testing.T) {
	classic, err := os.ReadFile("testdata/classic.sha256")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[[32]byte]string{}
	for _, scene := range []string{"contacts", "contact", "device", "appearance", "dialing", "call", "chat"} {
		name := scene + ".png"
		if !bytes.Contains(classic, []byte("  "+name+"\n")) {
			t.Errorf("missing Classic reference %s", name)
		}
		data, err := os.ReadFile(filepath.Join("testdata", "system", name))
		if err != nil {
			t.Fatal(err)
		}
		hash := sha256.Sum256(data)
		if other := seen[hash]; other != "" {
			t.Errorf("identical System scenes %s and %s", other, name)
		}
		seen[hash] = name
		im, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := im.Bounds(); got != image.Rect(0, 0, 890*2, 595*2) {
			t.Errorf("%s: wrong Retina dimensions %v", name, got)
		}
		if scene == "contacts" {
			// Native sidebar selection. Capturing the view instead of the window
			// leaves a blank strip where the system material should be.
			r, g, b, _ := im.At(300, 160).RGBA()
			if b <= r || b <= g {
				t.Error("missing selected contact in the system sidebar")
			}
		}
	}
}

// TestBackendConformance compares one mounted surface through all the
// scene transitions with the reference renderer, freshly created for each
// snapshot. TestClassicFixtures pins the latter to the saved PNG hashes.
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
