// Package surface connects a native content view to the Classic renderer.
// All methods of Host run on the native UI thread.
package surface

import (
	"image"
	"time"
)

type Event struct {
	GPU         bool
	Kind, Text  string
	X, Y, Scale int
}

type Driver struct {
	Draw                func(int, *Scene)
	Mount               func(func(Event)) int
	Show, Hide, Release func(int)
	// Paint shows the picture; dirty: the only parts changed since the
	// last one, none: all of it.
	Paint func(id int, img *image.RGBA, dirty []image.Rectangle)
	// Tick, where the native view has its display's beat (nil: a timer
	// paints the glints): the view asks next on its main thread for the
	// glints' picture. after: when to ask again (0: when a picture is
	// painted next); show false: nothing new.
	Tick func(id int, next func(now time.Time) (img *image.RGBA, dirty []image.Rectangle, show bool, after time.Duration))
}

// Host stores no session state. A token belongs to one mounted consumer.
type Host struct {
	GPU                bool
	ID                 int
	Send               func(Event)
	Width, Height, DPI int
}

func (h *Host) Active(id int) bool { return h.Send != nil && h.ID == id }
func (h *Host) Emit(e Event) {
	if h.Send != nil {
		h.Send(e)
	}
}

// Layout uses logical points for the grid. At fractional DPI draw at the
// next integer font scale, then map the result to the same bounds as input.
func (h *Host) Layout(width, height, dpi int) {
	if width <= 0 || height <= 0 || dpi <= 0 || h.Width == width && h.Height == height && h.DPI == dpi {
		return
	}
	h.Width, h.Height, h.DPI = width, height, dpi
	h.Emit(Event{Kind: "resize", GPU: h.GPU, X: width * 96 / dpi, Y: height * 96 / dpi, Scale: (dpi + 95) / 96})
}

func (h Host) Bounds() image.Rectangle {
	if h.DPI <= 0 {
		return image.Rectangle{}
	}
	w, hgt := h.Width*96/h.DPI/8*8, h.Height*96/h.DPI/16*16
	w, hgt = (w*h.DPI+48)/96, (hgt*h.DPI+48)/96
	x, y := (h.Width-w)/2, (h.Height-hgt)/2
	return image.Rect(x, y, x+w, y+hgt)
}
func (h *Host) Mouse(kind string, x, y int) {
	r := h.Bounds()
	if !image.Pt(x, y).In(r) {
		if kind == "hover" {
			h.Emit(Event{Kind: kind})
		}
		return
	}
	h.Emit(Event{Kind: kind, X: 1 + (x-r.Min.X)*(h.Width*96/h.DPI/8)/r.Dx(), Y: 1 + (y-r.Min.Y)*(h.Height*96/h.DPI/16)/r.Dy()})
}

// Pack returns the picture's parts dirty (none: all of it) in opaque BGRA, row by
// row each, and their rects (x, y, width, height); nothing dirty in it:
// no bytes, no rects.
func Pack(img *image.RGBA, dirty []image.Rectangle) ([]byte, []int) {
	rects := make([]int, 0, 4*len(dirty))
	var out []byte
	if len(dirty) == 0 {
		out = make([]byte, 0, img.Rect.Dx()*img.Rect.Dy()*4)
		for y := img.Rect.Min.Y; y < img.Rect.Max.Y; y++ {
			out = appendBGRA(out, img, y, img.Rect)
		}
	} else {
		size := 0
		for _, r := range dirty {
			r = r.Intersect(img.Rect)
			size += 4 * r.Dx() * r.Dy()
		}
		out = make([]byte, 0, size)
		for _, r := range dirty {
			if r = r.Intersect(img.Rect); r.Empty() {
				continue
			}
			rects = append(rects, r.Min.X-img.Rect.Min.X, r.Min.Y-img.Rect.Min.Y, r.Dx(), r.Dy())
			for y := r.Min.Y; y < r.Max.Y; y++ {
				out = appendBGRA(out, img, y, r)
			}
		}
		if len(rects) == 0 {
			out = nil // nothing to show; a paint's answer (painted) still comes
		}
	}
	return out, rects
}

func appendBGRA(out []byte, img *image.RGBA, y int, r image.Rectangle) []byte {
	row := img.Pix[img.PixOffset(r.Min.X, y):img.PixOffset(r.Max.X, y)]
	for i := 0; i < len(row); i += 4 {
		out = append(out, row[i+2], row[i+1], row[i], 255)
	}
	return out
}

// Apply updates the tightly packed BGRA backing store on the UI thread.
func Apply(dst []byte, width int, data []byte, rects []int) {
	if len(rects) == 0 {
		copy(dst, data)
		return
	}
	for len(rects) > 0 {
		x, y, w, h := rects[0], rects[1], rects[2], rects[3]
		for row := 0; row < h; row++ {
			copy(dst[4*((y+row)*width+x):], data[:4*w])
			data = data[4*w:]
		}
		rects = rects[4:]
	}
}

// Viewport is Bounds in OpenGL's bottom-left window coordinates.
func (h Host) Viewport() image.Rectangle {
	r := h.Bounds()
	return image.Rect(r.Min.X, h.Height-r.Max.Y, r.Max.X, h.Height-r.Min.Y)
}

func (h *Host) Fallback() {
	if !h.GPU {
		return
	}
	h.GPU = false
	dpi := h.DPI
	h.DPI = 0
	h.Layout(h.Width, h.Height, dpi)
}
