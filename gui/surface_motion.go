//go:build (darwin && !ios) || windows || (((linux && !android) || freebsd || netbsd) && cgo)

package gui

import (
	"image"
	"image/draw"
	"math"
	"time"

	"github.com/svanichkin/say/internal/surface"
	"github.com/svanichkin/say/internal/uiprobe"
	"github.com/svanichkin/say/ui"
)

// SurfaceMotion belongs to one attached Classic view. Only the last
// presentation is decorated, never the cached window image or its grid.
type SurfaceMotion struct {
	layers    *sceneLayers
	lights    bool
	base, out *image.RGBA
	patches   []image.Rectangle
	dirty     []image.Rectangle
	refresh   bool
	sets      map[int]*glintSet
	images    map[glintKey][][2]*image.RGBA
	loading   chan [][2]*image.RGBA
	key       glintKey
}

// Animate schedules the next visible change. A zero delay means that
// no timer is needed. At most one sprite set is prepared at a time.
func (m *SurfaceMotion) Animate(s *SoftSurface, changed bool, now time.Time) (*image.RGBA, bool, time.Duration) {
	if s.window == nil || s.window.rgba == nil {
		return nil, false, 0
	}
	w := s.window
	if m.base != w.rgba {
		*m = SurfaceMotion{base: w.rgba, sets: make(map[int]*glintSet), images: make(map[glintKey][][2]*image.RGBA)}
		changed = true
	}
	old := len(m.patches) > 0
	m.dirty = append(m.dirty[:0], m.patches...)
	if changed {
		m.refresh = true
	} else {
		for _, r := range m.patches {
			draw.Draw(m.out, r, m.base, r.Min, draw.Src)
		}
	}
	m.patches = m.patches[:0]
	delay := m.each(w, now, func(pair [2]*image.RGBA, x, y, dx, dy, a float64) {
		if m.out == nil {
			m.out = image.NewRGBA(m.base.Rect)
		}
		if m.refresh {
			copy(m.out.Pix, m.base.Pix)
			m.refresh = false
		}
		r := blendGlint(m.out, pair, x, y, dx, dy, a)
		m.patches = append(m.patches, r)
	})
	if changed {
		m.dirty = m.dirty[:0]
	} else {
		m.dirty = append(m.dirty, m.patches...)
	}
	if len(m.patches) == 0 {
		return m.base, changed || old, delay
	}
	return m.out, true, delay
}

// Dirty is where the last Animate's picture differs from the one before
// it: the glints gone and the glints drawn. Empty: the whole picture.
func (m *SurfaceMotion) Dirty() []image.Rectangle { return m.dirty }

// Inverse rotation and bilinear sampling of the same subtract/add
// textures as drawGlints. Alpha remains that of the underlying image.
func blendGlint(dst *image.RGBA, pair [2]*image.RGBA, x, y, dx, dy, a float64) image.Rectangle {
	sub, add := pair[0], pair[1]
	w, h := sub.Rect.Dx(), sub.Rect.Dy()
	radius := int(math.Ceil(math.Hypot(float64(w), float64(h))/2)) + 1
	r := image.Rect(int(x)-radius, int(y)-radius, int(x)+radius, int(y)+radius).Intersect(dst.Rect)
	for j := r.Min.Y; j < r.Max.Y; j++ {
		for i := r.Min.X; i < r.Max.X; i++ {
			u, v := float64(i)+.5-x, float64(j)+.5-y
			sx, sy := dx*u+dy*v+float64(w-1)/2, -dy*u+dx*v+float64(h-1)/2
			if sx < 0 || sy < 0 || sx >= float64(w-1) || sy >= float64(h-1) {
				continue
			}
			ix, iy := int(sx), int(sy)
			fx, fy := sx-float64(ix), sy-float64(iy)
			off := iy*sub.Stride + ix*4
			pos := dst.PixOffset(i, j)
			for k := 0; k < 3; k++ {
				sample := func(buf []byte) float64 {
					t := off + k
					top := float64(buf[t])*(1-fx) + float64(buf[t+4])*fx
					t += sub.Stride
					return a * (top*(1-fy) + (float64(buf[t])*(1-fx)+float64(buf[t+4])*fx)*fy)
				}
				val := max(0, float64(dst.Pix[pos+k])-sample(sub.Pix)) + sample(add.Pix)
				dst.Pix[pos+k] = byte(min(255, math.Round(val)))
			}
		}
	}
	return r
}

// PresentScene prepares only textures, without composing a software frame.
func (s *SoftSurface) PresentScene(f ui.GridFrame) bool {
	w := s.window
	if w == nil || f.Grid == nil {
		return false
	}
	cols, rows := w.Screen.Size()
	if cols != f.Grid.Cols || rows != f.Grid.Rows {
		return false
	}
	if w.px.layers == nil {
		w.px.layers = new(sceneLayers)
	}
	s.frames = f.Frames
	grid := *f.Grid
	w.Screen.Set(&grid)
	changed := len(w.update()) > 0
	s.frames = nil
	return changed
}

// Scene adds only the two textured quads per moving glint.
func (m *SurfaceMotion) Scene(s *SoftSurface, changed bool, now time.Time) (*surface.Scene, time.Duration) {
	w := s.window
	if w == nil || w.px.layers == nil {
		return nil, 0
	}
	if m.layers != w.px.layers {
		*m = SurfaceMotion{layers: w.px.layers, sets: make(map[int]*glintSet), images: make(map[glintKey][][2]*image.RGBA)}
		changed = true
	}
	scene := m.layers.scene
	scene.Layers = scene.Layers[:len(scene.Layers):len(scene.Layers)]
	old := m.lights
	m.lights = false
	delay := m.each(w, now, func(pair [2]*image.RGBA, x, y, dx, dy, a float64) {
		m.lights = true
		t := &surface.LightTransform{X: float32(x), Y: float32(y), DX: float32(dx), DY: float32(dy), Intensity: float32(a)}
		for i, op := range []surface.Operation{surface.Subtract, surface.Add} {
			scene.Layers = append(scene.Layers, surface.Layer{Image: rgbaTexture(pair[i]), Box: pair[i].Rect, Op: op, Light: t})
		}
	})
	if !changed && !old && !m.lights {
		return nil, delay
	}
	uiprobe.Draw.Inc()
	return &scene, delay
}

func (m *SurfaceMotion) each(w *SoftWindow, now time.Time, draw func([2]*image.RGBA, float64, float64, float64, float64, float64)) time.Duration {
	if m.loading != nil {
		select {
		case steps := <-m.loading:
			if len(m.images) >= 16 {
				clear(m.images)
			}
			m.images[m.key] = steps
			m.loading = nil
		default:
		}
	}
	var next time.Time
	for _, p := range w.px.panes {
		length := outlineLength(p.outer)
		if length == 0 {
			continue
		}
		index := paneIndex(p.p)
		set := m.sets[index]
		if set == nil {
			set = &glintSet{next: now.Add(randDuration(0, glintEvery))}
			m.sets[index] = set
		}
		set.spawn(now)
		due := set.next
		if len(set.live) > 0 {
			due = now.Add(animateEvery)
		}
		if next.IsZero() || due.Before(next) {
			next = due
		}
		c := p.colour
		if f := w.px.in.Brick; f != nil {
			c = rgb(f([3]int{int(c.R), int(c.G), int(c.B)}))
		}
		key := glintKey{c, p.colour, w.cw}
		steps := m.images[key]
		if steps == nil {
			if m.loading == nil {
				done := make(chan [][2]*image.RGBA, 1)
				m.key, m.loading = key, done
				go func() { done <- glintPictures(key.colour, key.frame, float64(key.cw)) }()
			}
			continue
		}
		for _, gl := range set.live {
			at, a := gl.phase(now, float64(w.cw), length)
			if a == 0 {
				continue
			}
			x, y, dx, dy, ok := alongOutline(p.outer, at)
			if !ok {
				continue
			}
			step := min(glintSteps, int(math.Ceil(a*glintSteps)))
			draw(steps[step-1], x, y, dx, dy, a*glintSteps/float64(step))
		}
	}
	var delay time.Duration
	if !next.IsZero() {
		delay = next.Sub(now)
	}
	return delay
}
