//go:build darwin || windows || ((linux || freebsd || netbsd) && cgo)

package gui

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/svanichkin/say/cells"
)

// drawGround draws the window's background into its layer: the waves, black
// inside the frames.
func (g *game) drawGround(w, h int, panes []cells.Pane) {
	r := &g.r
	if r.waves == nil || r.wavesOf != g.cw {
		if r.waves != nil {
			r.waves.Deallocate()
		}
		tw, th, grey := waveTile(g.cw)
		pix := make([]byte, 0, 4*len(grey))
		for _, v := range grey {
			pix = append(pix, v, v, v, 255)
		}
		r.waves, r.wavesOf = ebiten.NewImage(tw, th), g.cw
		r.waves.WritePixels(pix)
	}
	r.ground = grown(r.ground, w, h)
	var vs []ebiten.Vertex
	for _, p := range [4][2]float32{{0, 0}, {float32(w), 0}, {float32(w), float32(h)}, {0, float32(h)}} {
		vs = append(vs, ebiten.Vertex{DstX: p[0], DstY: p[1], SrcX: p[0], SrcY: p[1], ColorR: 1, ColorG: 1, ColorB: 1, ColorA: 1})
	}
	r.ground.DrawTriangles(vs, []uint16{0, 1, 2, 0, 2, 3}, r.waves, &ebiten.DrawTrianglesOptions{Filter: ebiten.FilterNearest, Address: ebiten.AddressRepeat})
	var in shapeBatch
	for _, p := range panes {
		in.add(g.paneFrame(p).Outer, 1)
	}
	in.draw(r.ground, cells.DefaultBg, r.white)
}
