//go:build darwin || windows || ((linux || freebsd || netbsd) && cgo)

package gui

import (
	"image"
	"log"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/svanichkin/say/look"
)

// suit is what a picture is shown in: its shape's edge (its corners round
// of 100 round) and its effects.
type suit struct {
	edge  look.Edge
	round int
	shine look.Shine
	whole bool          // the picture comes uncut: its round corners are cut here too
	scan  *ebiten.Image // the effect's pattern over the picture, to repeat (nil: none)
	at    image.Point   // where the picture is on the screen: the pattern is tied to it
}

// dressed is a picture in its suit, in this order: the effect's pattern on
// it, its colours moved apart, cut to the shape with the edge's fading; the
// neon apart (laid over it, wider than it). Each is drawn
// again only as it changes; in motion, the shape and the neon are, small
// and stretched.
type dressed struct {
	as         suit
	size, box  image.Point // the picture's pixels; its place's
	margin     int         // the neon's room round it
	frame      uint64
	at         float64
	mask, neon *ebiten.Image
	scanned    *ebiten.Image // the picture as large as its place, the pattern on it
	made       *ebiten.Image // the picture cut and its colours apart
}

// The longer side of a mask or a neon, at most: standing still, in motion.
const (
	suitStill  = 720
	suitMoving = 256
)

func (d *dressed) free() {
	for _, im := range []*ebiten.Image{d.mask, d.neon, d.scanned, d.made} {
		if im != nil {
			im.Deallocate()
		}
	}
	*d = dressed{}
}

// put is src (frame: its content's number) in the suit as; box is how large
// it is shown, margin the room its neon has round it (neon: nil, none).
func (d *dressed) put(src *ebiten.Image, frame uint64, as suit, box image.Point, margin int) (shown, neon *ebiten.Image) {
	size := src.Bounds().Size()
	if as.scan != nil {
		size = box // the pattern is in the screen's pixels
	}
	if d.as != as || d.size != size || d.box != box || d.margin != margin {
		d.free()
		d.as, d.size, d.box, d.margin = as, size, box, margin
	}
	at := as.shine.At(time.Now())
	moved := at != d.at
	d.at = at
	most := suitStill
	if at != 0 {
		most = suitMoving
	}
	fresh := d.made == nil && d.scanned == nil || d.frame != frame
	if (as.edge.On() || as.whole && as.round > 0) && (d.mask == nil || moved) {
		w, h, _ := fitted(size, 0, most)
		d.mask = filled(d.mask, w, h, func(pix []byte) { as.edge.Mask(pix, w, h, as.round, at) })
		fresh = true
	}
	if as.shine.Neon > 0 && (d.neon == nil || moved) {
		w, h, m := fitted(box.Add(image.Pt(2*margin, 2*margin)), margin, most)
		d.neon = filled(d.neon, w, h, func(pix []byte) { as.edge.Glow(pix, w, h, m, as.round, as.shine.Hue, as.shine.Neon, at) })
	}
	if as.scan != nil {
		if fresh {
			d.scan(src, box)
		}
		src = d.scanned
	}
	by := as.shine.By(size.X)
	if by == 0 && d.mask == nil {
		d.frame = frame
		return src, d.neon
	}
	if !fresh {
		return d.made, d.neon
	}
	if d.made == nil {
		d.made = newLayer(size.X, size.Y)
	}
	d.frame = frame
	if sh := splitShader(); by > 0 && sh != nil {
		c := look.SplitColours(as.shine.SplitHue)
		light := func(i int) []float32 { return []float32{float32(c[i][0]), float32(c[i][1]), float32(c[i][2])} }
		d.made.DrawRectShader(size.X, size.Y, sh, &ebiten.DrawRectShaderOptions{Blend: ebiten.BlendCopy, Images: [4]*ebiten.Image{src},
			Uniforms: map[string]any{"By": float32(by), "Left": light(0), "Stay": light(1), "Right": light(2)}})
	} else {
		d.made.DrawImage(src, &ebiten.DrawImageOptions{Blend: ebiten.BlendCopy})
	}
	if d.mask != nil {
		op := &ebiten.DrawImageOptions{Blend: ebiten.BlendDestinationIn, Filter: ebiten.FilterLinear}
		m := d.mask.Bounds().Size()
		op.GeoM.Scale(float64(size.X)/float64(m.X), float64(size.Y)/float64(m.Y))
		d.made.DrawImage(d.mask, op)
	}
	return d.made, d.neon
}

// scan draws src as large as its place, the effect's pattern over it.
func (d *dressed) scan(src *ebiten.Image, box image.Point) {
	if d.scanned == nil {
		d.scanned = newLayer(box.X, box.Y)
	}
	from := src.Bounds().Size()
	op := &ebiten.DrawImageOptions{Blend: ebiten.BlendCopy, Filter: ebiten.FilterLinear}
	op.GeoM.Scale(float64(box.X)/float64(from.X), float64(box.Y)/float64(from.Y))
	d.scanned.DrawImage(src, op)
	var vs []ebiten.Vertex
	for _, p := range [4]image.Point{{}, {X: box.X}, box, {Y: box.Y}} {
		vs = append(vs, ebiten.Vertex{DstX: float32(p.X), DstY: float32(p.Y), SrcX: float32(p.X + d.as.at.X), SrcY: float32(p.Y + d.as.at.Y),
			ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1})
	}
	d.scanned.DrawTriangles(vs, []uint16{0, 1, 2, 0, 2, 3}, d.as.scan, &ebiten.DrawTrianglesOptions{Filter: ebiten.FilterNearest, Address: ebiten.AddressRepeat})
}

// fitted is size and a margin in it made smaller together, the longer side most.
func fitted(size image.Point, margin, most int) (w, h, m int) {
	k := min(1, float64(most)/float64(max(size.X, size.Y, 1)))
	scaled := func(v int) int { return int(float64(v)*k + 0.5) }
	return max(1, scaled(size.X)), max(1, scaled(size.Y)), scaled(margin)
}

// filled is im (made when there is none of this size) with the pixels fill gives.
func filled(im *ebiten.Image, w, h int, fill func(pix []byte)) *ebiten.Image {
	if im != nil && im.Bounds().Size() != image.Pt(w, h) {
		im.Deallocate()
		im = nil
	}
	if im == nil {
		im = newLayer(w, h)
	}
	pix := make([]byte, w*h*4)
	fill(pix)
	im.WritePixels(pix)
	return im
}

// drawNeon lays a picture's neon over its place: box at x, y, the margin round it.
func drawNeon(dst, neon *ebiten.Image, x, y float64, box image.Point, margin int) {
	if neon == nil {
		return
	}
	n := neon.Bounds().Size()
	op := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(float64(box.X+2*margin)/float64(n.X), float64(box.Y+2*margin)/float64(n.Y))
	op.GeoM.Translate(x-float64(margin), y-float64(margin))
	dst.DrawImage(neon, op)
}

// look.Split on the GPU.
const splitSource = `//kage:unit pixels
package main

var By float
var Left vec3
var Stay vec3
var Right vec3

func at(p vec2) vec3 {
	s := imageSrc0Size()
	return imageSrc0At(imageSrc0Origin() + vec2(clamp(p.x, 0.5, s.x-0.5), p.y)).rgb
}

func Fragment(dstPos vec4, srcPos vec2, color vec4) vec4 {
	p := srcPos - imageSrc0Origin()
	return vec4(at(p+vec2(By, 0))*Left+at(p)*Stay+at(p-vec2(By, 0))*Right, 1)
}
`

// splitShader is nil where it does not build: the colours stay together.
var splitShader = sync.OnceValue(func() *ebiten.Shader {
	sh, err := ebiten.NewShader([]byte(splitSource))
	if err != nil {
		log.Printf("[gui] the colours' shader: %v", err)
		return nil
	}
	return sh
})
