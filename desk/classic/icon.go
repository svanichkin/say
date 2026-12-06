package classic

import "image"

// iconCells is what a call's icon takes after an item's text: a blank cell
// and its character, two cells wide.
const iconCells = 3

// iconRunes are the icons, the font's own: a handset ("phone": a call), a
// ghost ("ghost": a call in ghost mode), a clipboard ("copy": it copies).
var iconRunes = map[string]rune{"phone": '📞', "ghost": '👻', "copy": '📋'}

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
