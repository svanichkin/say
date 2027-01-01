package gui

import (
	"image"
	"image/color"
	"slices"

	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/internal/surface"
)

// sceneLayers reuses the software path's glyphs, pane geometry, masks and
// decoded frames. Scaling, clipping, lighting and composition run on the GPU.
type sceneLayers struct {
	scene                               surface.Scene
	cells, ground, overlay, light, glow *surface.Texture
	panes                               map[*softPane]paneTextures
}
type paneTextures struct {
	video, mask *surface.Texture
	fade        *image.Alpha
	box         image.Rectangle
}

func rgbaTexture(img *image.RGBA) *surface.Texture {
	return &surface.Texture{Width: img.Rect.Dx(), Height: img.Rect.Dy(), Pixels: img.Pix}
}

func (l *sceneLayers) update(s *softPixels, base *softRenderer, full, text bool) {
	w, h := s.w, s.h
	all := image.Rect(0, 0, w, h)
	if full {
		l.panes = make(map[*softPane]paneTextures)
		ground := make([]byte, w*h*3)
		for i, v := range s.ground {
			ground[i*3], ground[i*3+1] = v, 255
		}
		step, row, size := dotGrid(s.cw)
		for _, p := range s.panes {
			// Menu pictures can fill both half rows beyond the text grid.
			// Clip those pixels to the same inner contour as the software path.
			mask, bounds := p.mask, p.bounds
			if p.p.Menu && p.dotMask != nil {
				mask, bounds = p.dotMask, p.dotBox
			}
			r := bounds.Intersect(all)
			for y := r.Min.Y; y < r.Max.Y; y++ {
				for x := r.Min.X; x < r.Max.X; x++ {
					ground[3*(y*w+x)+1] = mask.AlphaAt(x-bounds.Min.X, y-bounds.Min.Y).A
				}
			}
			if p.dotMask == nil {
				continue
			}
			for y := p.dotBox.Min.Y; y < p.dotBox.Max.Y; y++ {
				for x := p.dotBox.Min.X; x < p.dotBox.Max.X; x++ {
					if dotAt(x, y, step, row, size) && p.dotMask.AlphaAt(x-p.dotBox.Min.X, y-p.dotBox.Min.Y).A == 255 {
						ground[3*(y*w+x)+2] = paneDotGrey(p.p)
					}
				}
			}
		}
		l.ground = &surface.Texture{Width: w, Height: h, Format: surface.RGB, Pixels: ground}
		l.overlay, l.light = nil, nil
		if s.overlay != nil {
			l.overlay = rgbaTexture(s.overlay)
		}
		if s.light != nil {
			l.light = &surface.Texture{Width: w, Height: h, Format: surface.RGB, Pixels: s.light}
		}
	}
	if full || text {
		l.cells = &surface.Texture{Width: w, Height: h, Format: surface.BGR, Pixels: slices.Clone(base.pix)}
		g := &s.glow
		pix := make([]byte, 3*g.gw*g.gh)
		for k, ch := range g.ch {
			for i, v := range ch {
				pix[3*i+k] = byte(min(255, v*hud.WindowGlow*255+0.5))
			}
		}
		l.glow = &surface.Texture{Width: g.gw, Height: g.gh, Format: surface.RGB, Pixels: pix}
	}
	l.scene = surface.Scene{Width: w, Height: h}
	draw := func(t *surface.Texture, r image.Rectangle, op surface.Operation) *surface.Layer {
		if t == nil || r.Empty() {
			return nil
		}
		l.scene.Layers = append(l.scene.Layers, surface.Layer{Image: t, Box: r, Op: op})
		return &l.scene.Layers[len(l.scene.Layers)-1]
	}
	draw(l.cells, all, surface.Cells).Mask = l.ground
	for _, p := range s.panes {
		if p.video == nil || p.place.Empty() || p.p.Menu {
			delete(l.panes, p)
			continue
		}
		t := l.panes[p]
		if t.video == nil || &t.video.Pixels[0] != &p.video[0] {
			t.video = &surface.Texture{Width: p.vw, Height: p.vh, Pixels: p.video}
		}
		if t.box != p.place || t.fade != p.fade {
			t.box, t.fade = p.place, p.fade
			mask := image.NewAlpha(p.place)
			for y := p.place.Min.Y; y < p.place.Max.Y; y++ {
				for x := p.place.Min.X; x < p.place.Max.X; x++ {
					m := int(p.mask.AlphaAt(x-p.bounds.Min.X, y-p.bounds.Min.Y).A)
					if p.fade != nil {
						m = (m*int(p.fade.AlphaAt(x, y).A) + 127) / 255
					}
					mask.Pix[mask.PixOffset(x, y)] = byte(m)
				}
			}
			t.mask = &surface.Texture{Width: p.place.Dx(), Height: p.place.Dy(), Format: surface.Alpha, Pixels: mask.Pix}
		}
		l.panes[p] = t
		v := draw(t.video, p.place, surface.Video)
		v.Mask, v.CellWidth = t.mask, s.cw
		if sc, ok := currentScan(); ok && !p.scanned {
			v.Scan = [4]float32{float32(sc.period), float32(sc.dark), sc.alpha, sc.dots}
		}
	}
	neon := func(img *image.RGBA) {
		if img != nil {
			draw(rgbaTexture(img), img.Rect, surface.Over)
		}
	}
	for _, p := range s.panes {
		neon(p.neon)
	}
	for _, a := range s.avatars {
		layer := draw(rgbaTexture(a.pic), a.box, surface.Over)
		for _, p := range s.panes {
			if inPane(a.a, p.p) && layer != nil {
				layer.Mask = l.ground
				break
			}
		}
	}
	for i := len(s.avatars) - 1; i >= 0; i-- {
		neon(s.avatars[i].neon)
	}
	draw(l.overlay, all, surface.Over)
	for _, p := range s.panes {
		if p.label.Empty() || p.p.Caption == "" {
			continue
		}
		img := image.NewRGBA(p.label)
		s.captionPixels(p, p.label, func(x, y int, c color.RGBA, a int) {
			img.SetRGBA(x, y, color.RGBA{blend(0, c.R, a), blend(0, c.G, a), blend(0, c.B, a), byte(a)})
		})
		draw(rgbaTexture(img), p.label, surface.Over)
	}
	draw(l.light, all, surface.Add)
	draw(l.glow, all, surface.Add)
}
