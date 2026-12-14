//go:build darwin && !ios && sayintegration

package gui_test

import (
	"os"
	"testing"
	"testing/synctest"
	"time"

	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/gui"
	"github.com/svanichkin/say/internal/surface"
	"github.com/svanichkin/say/internal/uitest"
	"github.com/svanichkin/say/ui"
)

func TestGPUFixtures(t *testing.T) {
	if os.Getenv("SAY_CLASSIC_GPU") == "" {
		t.Skip("requires accelerated CGL")
	}
	if uitest.Isolate(t, "gpu") == "" {
		return
	}
	gl, err := surface.NewCGL()
	if err != nil {
		t.Fatal(err)
	}
	defer gl.Close()
	synctest.Test(t, func(t *testing.T) {
		ui.SetPixelMode()
		in := gui.SayInput()
		gpu, err := gui.NewSoftSurface(in, 100, 32, 8, 16)
		if err != nil {
			t.Fatal(err)
		}
		defer gpu.Close()
		var motion gui.SurfaceMotion
		uitest.Walk(t, 100, 32, func(name string, g *cells.Grid) {
			gpu.PresentScene(ui.RetainGrid(g))
			scene, _ := motion.Scene(gpu, true, time.Unix(100, 0))
			if _, err := gl.Draw(scene); err != nil {
				t.Fatal(err)
			}
			got := gl.Readback()
			want, err := gui.Shot(g, g.Cols, g.Rows, 8, 16, in, true)
			if err != nil {
				t.Fatal(err)
			}
			total, worst, pos := 0, 0, 0
			for k, v := range want.Pix {
				d := int(v) - int(got[k])
				d = max(d, -d)
				total += d
				if d > worst {
					worst, pos = d, k
				}
			}
			mean := float64(total) / float64(len(got))
			t.Logf("%s mean %.3f max %d at %d,%d", name, mean, worst, pos%want.Stride/4, pos/want.Stride)
			if mean > 1 || worst > 18 {
				t.Errorf("%s: GPU mismatch", name)
			}
		})
	})
}
