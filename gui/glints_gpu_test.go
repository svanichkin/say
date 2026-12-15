//go:build sayintegration && ((darwin && !ios) || windows || (((linux && !android) || freebsd || netbsd) && cgo))

package gui

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/ui"
)

// A standalone test process owns the only Ebitengine loop. Both paths
// receive the same clock, initial scene and glints, but rasterize independently.
type glintProbe struct{ report []string }

func (*glintProbe) Layout(int, int) (int, int) { return 320, 240 }
func (*glintProbe) Draw(*ebiten.Image)         {}
func (p *glintProbe) Update() error {
	for _, scale := range []int{1, 2} {
		if err := p.compare(scale); err != nil {
			return err
		}
	}
	return ebiten.Termination
}
func (p *glintProbe) compare(scale int) error {
	cw, ch := 8*scale, 16*scale
	view, err := NewSoftSurface(Input{}, 40, 20, cw, ch)
	if err != nil {
		return err
	}
	defer view.Close()
	grid := cells.New(40, 20)
	pane := cells.Pane{Menu: true, Row: 4, Col: 8, Cols: 22, Rows: 10, Seed: 31, Colour: color.RGBA{0, 255, 255, 255}}
	grid.MarkPane(pane)
	base, _ := view.Present(ui.GridFrame{Grid: grid})
	start := time.Unix(100, 0)
	var m SurfaceMotion
	m.Animate(view, true, start)
	steps := <-m.loading
	m.loading = nil
	m.images[m.key] = steps
	gpu := game{touch: touch{cw: cw, ch: ch}}
	defer gpu.r.freeGlints()
	made := make(chan [][2]*image.RGBA, 1)
	made <- steps
	gpu.r.glintsMade = map[glintKey]chan [][2]*image.RGBA{m.key: made}
	newSet := func() *glintSet {
		return &glintSet{next: start.Add(time.Hour), live: []glint{
			{at: .015, dir: 1, speed: 17, born: start, life: time.Second},
			{at: .52, dir: -1, speed: 15, born: start, life: time.Second, flicker: 4},
		}}
	}
	m.sets[paneIndex(pane)] = newSet()
	gpu.r.glints = map[int]*glintSet{paneIndex(pane): newSet()}
	dst := ebiten.NewImage(base.Rect.Dx(), base.Rect.Dy())
	defer dst.Deallocate()
	got := make([]byte, len(base.Pix))
	worst, total, count := 0, 0, 0
	for i := 1; i <= 32; i++ {
		now := start.Add(time.Duration(i) * time.Second / 33)
		dst.WritePixels(base.Pix)
		gpu.drawGlintsAt(dst, []cells.Pane{pane}, now)
		dst.ReadPixels(got)
		soft, _, _ := m.Animate(view, false, now)
		touched := 0
		for j, x := range got {
			if x == base.Pix[j] && soft.Pix[j] == x {
				continue
			}
			if x != base.Pix[j] {
				touched++
			}
			d := int(x) - int(soft.Pix[j])
			d = max(d, -d)
			total += d
			worst = max(worst, d)
			count++
		}
		if touched == 0 {
			return fmt.Errorf("missing GPU effect at %d", i)
		}
	}
	mean := float64(total) / float64(count)
	result := fmt.Sprintf("%dx 32 frames, changed channels=%d mean=%.3f max=%d /255", scale, count, mean, worst)
	// The existing glint texture test allows a peak error of 7% in one
	// channel. Also bound the mean over affected channels to one code value.
	if mean > 1 || float64(worst)/255 > 0.07 {
		return fmt.Errorf("effect mismatch: %s", result)
	}
	p.report = append(p.report, result)
	return nil
}

var probe glintProbe
var probeErr error

// AppKit requires the OS main thread, before the testing goroutine starts.
func TestMain(m *testing.M) {
	if os.Getenv("SAY_TEST_GPU") == "1" {
		ebiten.SetWindowSize(320, 240)
		probeErr = ebiten.RunGame(&probe)
	}
	os.Exit(m.Run())
}

func TestMovingBackendConformance(t *testing.T) {
	if os.Getenv("SAY_TEST_GPU") != "1" {
		t.Skip("requires standalone GPU process")
	}
	if probeErr != nil {
		t.Fatal(probeErr)
	}
	if len(probe.report) != 2 {
		t.Fatal("both scales required")
	}
	for _, r := range probe.report {
		t.Log(r)
	}
}
