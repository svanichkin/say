package classic

import "image"

// iconCells is what a call's icon takes after an item's text: a blank cell
// and its character, two cells wide.
const iconCells = 3

// iconRunes are the icons, the font's own: a handset ("phone": a voice
// call), a projector ("video": a video call), a ghost ("ghost": a call in
// ghost mode), two squares ("copy": it copies, menu.Clipboard).
var iconRunes = map[string]rune{"phone": '📞', "video": '📽', "ghost": '👻', "copy": '⧉'}

// iconOn draws the call's icon name in the row at y, its right side at
// right, in c, inside mask.
func iconOn(img *image.RGBA, mask *image.Alpha, f *face, name string, right, y, cw int, c [3]int) {
	r, ok := iconRunes[name]
	if !ok {
		return
	}
	if g := f.glyph(r); g != nil && g.mask != nil {
		glyphOn(img, mask, g, right-g.cells*cw, y, c)
	}
}

// iconInMiddle draws a lone icon in the middle of its row, by the ink as
// lone signs under the line are: no blank cell reserved for a label.
func iconInMiddle(img *image.RGBA, mask *image.Alpha, f *face, name string, left, y, cols, cw int, c [3]int) {
	r, ok := iconRunes[name]
	if !ok {
		return
	}
	g := f.glyph(r)
	if g == nil || g.mask == nil {
		return
	}
	lo, hi, ok := f.ink(string(r))
	if !ok {
		return
	}
	x := left + cols*cw/2 - (lo+hi+1)/2
	glyphOn(img, mask, g, x, y, c)
}
