package ui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/svanichkin/say/hud"
)

// The menus' frames as images, each column's its own: sent once, then only
// placed, so that a column slides and its list moves under the chosen line
// without an image drawn or sent again.

// gfxMenu is a menu's frame on the screen being drawn: its pane, and the
// rows (0-based) the menus are in.
type gfxMenu struct {
	pane        hud.Pane
	top, bottom int
}

// gfxMenus are the menus' frames of the screen being drawn (the render
// goroutine's).
var gfxMenus []gfxMenu

// The room round a frame's content for its lines, plates and glow (cells),
// and how many frames are kept, the terminal having them.
const (
	menuSide, menuOver = 3, 2
	menuImages         = 24
)

// menuImage is a menu's frame drawn, wherever it stands.
type menuImage struct {
	key   string
	id    int
	seed  uint64 // whose frame: the menu's
	png   []byte // nil: being drawn
	w, h  int    // in pixels
	sent  bool   // the terminal has it
	shown string // how it is placed ("": not shown)
}

// gfxPutMenus places the menus' frames (gfx.mu held). One not drawn yet is
// drawn at once, or while the same menu's frame before it (another colour,
// another width) stands in, stretched, on a goroutine of its own.
func gfxPutMenus(b *strings.Builder, cols, rows int, gr hud.Grid) {
	placed := map[*menuImage]bool{}
	for _, m := range gfxMenus {
		im := gfxMenuImage(m.pane, gr, placed)
		if im == nil {
			continue
		}
		at := hud.Rect{Row: m.pane.Row - menuOver, Col: m.pane.Col - menuSide, Cols: m.pane.Cols + 2*menuSide, Rows: m.pane.Rows + 2*menuOver}
		// The part on the screen, a row over the menus' rows at most.
		left, right := max(0, at.Col), min(cols, at.Col+at.Cols)
		top, bottom := max(0, m.top-1, at.Row), min(rows, m.bottom+2, at.Row+at.Rows)
		if left >= right || top >= bottom {
			continue
		}
		placed[im] = true
		x0, x1 := (left-at.Col)*im.w/at.Cols, (right-at.Col)*im.w/at.Cols
		y0, y1 := (top-at.Row)*im.h/at.Rows, (bottom-at.Row)*im.h/at.Rows
		if !im.sent {
			b.WriteString(kittySend(fmt.Sprintf("a=t,f=100,t=d,i=%d,q=2", im.id), im.png))
			im.sent = true
		}
		place := fmt.Sprintf("\x1b7\x1b[%d;%dH\x1b_Ga=p,i=%d,p=1,q=2,C=1,z=1,x=%d,y=%d,w=%d,h=%d,c=%d,r=%d\x1b\\\x1b8",
			top+1, left+1, im.id, x0, y0, max(1, x1-x0), max(1, y1-y0), right-left, bottom-top)
		if im.shown != place {
			b.WriteString(place)
			im.shown = place
		}
	}
	for _, im := range gfx.menus {
		if im.shown != "" && !placed[im] {
			fmt.Fprintf(b, "\x1b_Ga=d,d=i,i=%d,q=2\x1b\\", im.id) // its picture kept
			im.shown = ""
		}
	}
	for i := 0; len(gfx.menus) > menuImages && i < len(gfx.menus); {
		im := gfx.menus[i]
		if im.shown != "" || im.png == nil {
			i++
			continue
		}
		if im.sent {
			b.WriteString(kittyDeleteID(im.id))
		}
		gfx.menus = slices.Delete(gfx.menus, i, i+1)
	}
}

// gfxMenuImage is p's frame, or what stands in for it (nil: none).
func gfxMenuImage(p hud.Pane, gr hud.Grid, placed map[*menuImage]bool) *menuImage {
	p.Row, p.Col = menuOver, menuSide
	job := gfxJob{scene: hud.Scene{Panes: []hud.Pane{p}}, grid: gr, at: hud.Rect{Cols: p.Cols + 2*menuSide, Rows: p.Rows + 2*menuOver}}
	key := fmt.Sprintf("%+v %+v", gr, p)
	i := slices.IndexFunc(gfx.menus, func(im *menuImage) bool { return im.key == key })
	var im *menuImage
	if i >= 0 {
		im = gfx.menus[i]
		gfx.menus = append(slices.Delete(gfx.menus, i, i+1), im)
		if im.png != nil && !placed[im] {
			return im
		}
	}
	var before *menuImage
	for _, was := range slices.Backward(gfx.menus) {
		if was.seed == p.Seed && was.png != nil && !placed[was] {
			before = was
			break
		}
	}
	if im != nil {
		return before
	}
	gfx.menuID++
	im = &menuImage{key: key, id: gfxMenuID + gfx.menuID%1000, seed: p.Seed, w: job.at.Cols * gr.CW, h: job.at.Rows * gr.CH}
	gfx.menus = append(gfx.menus, im)
	if before != nil {
		go im.draw(job)
		return before
	}
	if im.png = job.draw(); im.png == nil {
		return nil
	}
	return im
}

// draw draws the frame; then the screen is drawn again, with it.
func (im *menuImage) draw(job gfxJob) {
	p := job.draw()
	gfx.mu.Lock()
	im.png = p
	gfx.mu.Unlock()
	RequestRedraw()
}
