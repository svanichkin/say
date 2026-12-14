//go:build darwin && !ios && sayintegration

package gui

import (
	"image/color"
	"os"
	"testing"
	"time"

	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/internal/surface"
	"github.com/svanichkin/say/ui"
	"github.com/svanichkin/saycore/codec"
)

func TestClassicGPU(t *testing.T) {
	if os.Getenv("SAY_CLASSIC_GPU") == "" {
		t.Skip("requires accelerated CGL")
	}
	gl, err := surface.NewCGL()
	if err != nil {
		t.Fatal(err)
	}
	defer gl.Close()
	for _, scale := range []int{1, 2} {
		in := Input{FrameRGB: func(y, cb, cr byte) (byte, byte, byte) { return y, cb, cr }}
		gpu, err := NewSoftSurface(in, 64, 24, scale*8, scale*16)
		if err != nil {
			t.Fatal(err)
		}
		soft, err := NewSoftSurface(in, 64, 24, scale*8, scale*16)
		if err != nil {
			t.Fatal(err)
		}
		g := cells.New(64, 24)
		g.MarkPane(cells.Pane{Row: 3, Col: 4, Cols: 26, Rows: 16, Menu: true, Colour: color.RGBA{0, 255, 128, 255}})
		g.MarkPane(cells.Pane{Row: 3, Col: 34, Cols: 26, Rows: 16, Frame: 1, Round: 75})
		g.Caption(3, 34, "Say 30fps")
		g.Cells[8*64+10] = cells.Cell{Text: "Ю", Fg: color.RGBA{0, 255, 128, 255}, Bg: cells.DefaultBg}
		var motion SurfaceMotion
		for i := range 3 {
			f := ui.GridFrame{Grid: g, Frames: map[uint64]*codec.TextFrame{1: testFrame(26, 16, byte(40+i*80))}}
			if i == 2 {
				f.Frames = nil
			}
			ref, _ := soft.Present(f)
			if !gpu.PresentScene(f) || gpu.window.rgba != nil || gpu.window.px.out != nil {
				t.Fatal("GPU presentation used software output")
			}
			scene, _ := motion.Scene(gpu, true, time.Unix(100, 0))
			if _, err := gl.Draw(scene); err != nil {
				t.Fatal(err)
			}
			got := gl.Readback()
			total, worst := 0, 0
			for k, v := range ref.Pix {
				d := int(v) - int(got[k])
				d = max(d, -d)
				total += d
				worst = max(worst, d)
			}
			mean := float64(total) / float64(len(got))
			t.Logf("scale %d frame %d mean %.3f max %d", scale, i, mean, worst)
			if mean > 1 || worst > 18 {
				t.Error("GPU mismatch")
			}
		}
		// Freeze two effects over the same base and compare the rotated
		// subtract/add quads with the independent CPU sampler.
		start := time.Unix(100, 0)
		var cpu SurfaceMotion
		cpu.Animate(soft, true, start)
		for key := range motion.sets {
			for _, m := range []*SurfaceMotion{&cpu, &motion} {
				m.sets[key] = &glintSet{next: start.Add(time.Hour), live: []glint{{at: .21, dir: 1, speed: 16, born: start, life: time.Second}}}
				m.loading = nil
				for _, p := range soft.window.px.panes {
					k := glintKey{p.colour, p.colour, scale * 8}
					if m.images[k] == nil {
						m.images[k] = glintPictures(k.colour, k.frame, float64(k.cw))
					}
				}
			}
		}
		for i := 1; i <= 8; i++ {
			now := start.Add(time.Duration(i) * 100 * time.Millisecond)
			scene, _ := motion.Scene(gpu, false, now)
			if scene == nil {
				t.Fatal("missing GPU glints")
			}
			if _, err := gl.Draw(scene); err != nil {
				t.Fatal(err)
			}
			got := gl.Readback()
			ref, _, _ := cpu.Animate(soft, false, now)
			for k, v := range ref.Pix {
				d := int(v) - int(got[k])
				if max(d, -d) > 18 {
					t.Fatalf("glint %d at %d differs by %d", i, k, d)
				}
			}
		}
		soft.Close()
		gpu.Close()
	}
}
