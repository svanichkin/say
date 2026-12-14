//go:build (darwin && !ios) || windows || (((linux && !android) || freebsd || netbsd) && cgo)

package gui

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"

	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/ui"
)

func TestSurfaceGlints(t *testing.T) {
	w, err := NewSoftSurface(Input{}, 40, 20, 8, 16)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	g := cells.New(40, 20)
	g.MarkPane(cells.Pane{Row: 4, Col: 8, Cols: 16, Rows: 8, Menu: true, Colour: color.RGBA{0, 255, 255, 255}})
	base, _ := w.Present(ui.GridFrame{Grid: g})
	original := bytes.Clone(base.Pix)
	var motion SurfaceMotion
	start := time.Unix(100, 0)
	motion.Animate(w, true, start)
	if motion.loading == nil || len(motion.sets) != 1 {
		t.Fatal("missing effect")
	}
	motion.images[motion.key] = <-motion.loading
	motion.loading = nil
	for _, set := range motion.sets {
		set.next = start.Add(time.Hour)
		set.live = []glint{{at: .25, dir: 1, speed: 16, born: start, life: time.Second}}
	}
	a, show, delay := motion.Animate(w, false, start.Add(100*time.Millisecond))
	if !show || delay != animateEvery || bytes.Equal(a.Pix, original) {
		t.Fatal("effect missing")
	}
	// The native side keeps the last picture: only the parts dirty, laid
	// on it, must give the picture shown.
	shown := image.NewRGBA(base.Rect)
	copy(shown.Pix, original)
	apply := func(img *image.RGBA) {
		t.Helper()
		if len(motion.Dirty()) == 0 {
			t.Fatal("a glint's move sent the whole window")
		}
		for _, r := range motion.Dirty() {
			draw.Draw(shown, r, img, r.Min, draw.Src)
		}
		if !bytes.Equal(shown.Pix, img.Pix) {
			t.Fatal("dirty parts miss a change")
		}
	}
	apply(a)
	pixels := bytes.Clone(a.Pix)
	b, show, _ := motion.Animate(w, false, start.Add(250*time.Millisecond))
	if !show || bytes.Equal(pixels, b.Pix) || !bytes.Equal(base.Pix, original) {
		t.Fatal("motion or cache incorrect")
	}
	apply(b)
	c, show, delay := motion.Animate(w, false, start.Add(time.Second))
	if !show || !bytes.Equal(original, c.Pix) || delay != time.Hour-time.Second {
		t.Fatal("effect left traces or continued to tick")
	}
	apply(c)
	if motion.Animate(w, true, start.Add(time.Second)); len(motion.Dirty()) != 0 {
		t.Fatal("a changed window sent in parts")
	}
	w.Close()
	if _, visible, delay := motion.Animate(w, false, start); visible || delay != 0 {
		t.Fatal("closed surface animated")
	}
}

func TestGlintTextureBlend(t *testing.T) {
	steps := glintPictures(color.RGBA{0, 255, 255, 255}, color.RGBA{255, 64, 64, 255}, 8)
	for _, pair := range steps {
		size := pair[0].Rect
		dst := image.NewRGBA(size)
		for i := range dst.Pix {
			dst.Pix[i] = 128
		}
		blendGlint(dst, pair, float64(size.Dx())/2, float64(size.Dy())/2, 1, 0, 1)
		for i, v := range dst.Pix {
			want := 128
			if i%4 != 3 {
				want = min(255, max(0, 128-int(pair[0].Pix[i]))+int(pair[1].Pix[i]))
			}
			if int(v) != want {
				t.Fatalf("component %d got %d want %d", i, v, want)
			}
		}
	}
}
