package gui

import (
	"github.com/svanichkin/say/cells"
	"image"

	builtin "github.com/svanichkin/say/fonts"
)

// SoftWindow is Say's window drawn by the CPU, as it looks everywhere: the
// cells (Unifont), the video panes as pictures at their own resolution in
// their frames, the HUD and the captions. Plan 9's window, a phone's
// classic look and the documentation's shots are one. Say draws into
// Screen as into a terminal (device.SetScreen); Draw makes its picture.
type SoftWindow struct {
	Screen *Screen
	cw, ch int
	base   *softRenderer
	px     *softPixels // nil: the cells alone, as a terminal shows them
	rgba   *image.RGBA
}

// NewSoftWindow makes a window of cols x rows cells, cw x ch pixels each
// (a whole multiple of Unifont's 8x16), in taking what it shows (the
// frames, the colours). pixel: as the window draws it; else the cells
// alone, as a terminal does.
func NewSoftWindow(in Input, cols, rows, cw, ch int, pixel bool) (*SoftWindow, error) {
	font, err := newSoftFont(ch, builtin.Unifont, builtin.UnifontUpper)
	if err != nil {
		return nil, err
	}
	w := &SoftWindow{Screen: NewScreen(cols, rows), cw: cw, ch: ch, base: newSoftRenderer(font, cw, ch)}
	if pixel {
		w.px = newSoftPixels(in, font, cw, ch)
	}
	return w, nil
}

// Cell is the cell's size in pixels.
func (w *SoftWindow) Cell() (cw, ch int) { return w.cw, w.ch }

// Resize makes the screen cols x rows cells; false: it was that already.
func (w *SoftWindow) Resize(cols, rows int) bool { return w.Screen.Resize(cols, rows) }

// Invalidate draws everything again next time (the picture under it was
// lost).
func (w *SoftWindow) Invalidate() {
	w.base.valid = false
	if w.px != nil {
		w.px.key = ""
	}
}

// update brings the picture up to the screen and returns where it
// changed.
func (w *SoftWindow) update() []image.Rectangle {
	var rects []image.Rectangle
	brackets, avatars := w.Screen.Brackets(), w.Screen.Avatars() // not under View: they take the screen's lock
	w.Screen.View(func(cols, rows int, cs []cells.Cell, panes []cells.Pane, _ uint64) {
		rects = w.base.draw(cols, rows, cs)
		if w.px != nil { // the pictures change without the cells: every time
			rects = w.px.update(w.base, append([]cells.Pane(nil), panes...), brackets, avatars, rects)
		}
	})
	return rects
}

// size and pix are the picture's pixels (softBytes each: blue, green, red).
func (w *SoftWindow) size() (int, int, []byte) {
	if w.px != nil {
		return w.px.w, w.px.h, w.px.out
	}
	return w.base.w, w.base.h, w.base.pix
}

// rowsOf is the picture's pixels in rect, row after row.
func (w *SoftWindow) rowsOf(rect image.Rectangle) []byte {
	if w.px != nil {
		return w.px.rowsOf(rect)
	}
	return w.base.rowsOf(rect)
}

// Draw brings the picture up to the screen: the screen's cells x their
// pixels, opaque RGBA, kept from one Draw to the next (only what changed
// is drawn again). changed: whether anything did.
func (w *SoftWindow) Draw() (img *image.RGBA, changed bool) {
	rects := w.update()
	pw, ph, pix := w.size()
	if w.rgba == nil || w.rgba.Rect.Dx() != pw || w.rgba.Rect.Dy() != ph {
		w.rgba = image.NewRGBA(image.Rect(0, 0, pw, ph))
		rects = []image.Rectangle{w.rgba.Rect}
	}
	for _, r := range rects {
		r = r.Intersect(w.rgba.Rect)
		for y := r.Min.Y; y < r.Max.Y; y++ {
			i, o := (y*pw+r.Min.X)*softBytes, w.rgba.PixOffset(r.Min.X, y)
			for x := r.Min.X; x < r.Max.X; x, i, o = x+1, i+softBytes, o+4 {
				w.rgba.Pix[o], w.rgba.Pix[o+1], w.rgba.Pix[o+2], w.rgba.Pix[o+3] = pix[i+2], pix[i+1], pix[i], 255
			}
		}
	}
	return w.rgba, len(rects) > 0
}

// Shot draws a screen of Say's output (what the window or a terminal is
// sent), cols x rows cells of cw x ch pixels, into a picture by the
// software renderer: the documentation's screenshots (shots_test.go).
// pixel: as the window draws it (the video panes, their frames, the HUD
// over the cells); else as a terminal does (the cells alone).
func Shot(data string, cols, rows, cw, ch int, in Input, pixel bool) (*image.RGBA, error) {
	w, err := NewSoftWindow(in, cols, rows, cw, ch, pixel)
	if err != nil {
		return nil, err
	}
	w.Screen.Write([]byte(data))
	img, _ := w.Draw()
	return img, nil
}
