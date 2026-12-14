package ui

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/term"
	"image/color"
	"image/png"
	"os"
	"strings"
	"sync"

	"github.com/svanichkin/say/hud"
)

// The HUD as an image, in terminals that show images over their text (the
// kitty graphics protocol: kitty, Ghostty). The layout is the frames' in
// characters (termHUD); instead of drawing them in characters, the screen
// collects what they frame (a scene: the panes, the chat, the brackets, the
// window's border), and package hud draws it as the window does, with the
// same geometry and glow. The image covers the whole screen, transparent but
// for the HUD, laid over the text as the window lays its frames over the
// cells. It is sent again only when the scene changes, or after the screen
// was cleared (which takes images with it).

// gfxHUD: the HUD goes as an image.
var gfxHUD bool

// kittyImageID is our image's id, and its placement's.
const kittyImageID = 7031

// kittyChunk is the most base64 one escape sequence of the protocol carries.
const kittyChunk = 4096

// kittyGraphics reports whether the terminal shows images by the kitty
// graphics protocol over its text. SAY_GRAPHICS=0 turns it off, =kitty
// forces it (for a terminal not recognised).
func kittyGraphics() bool {
	switch os.Getenv("SAY_GRAPHICS") {
	case "0", "off", "no":
		return false
	case "kitty":
		return true
	}
	if os.Getenv("TMUX") != "" || strings.HasPrefix(os.Getenv("TERM"), "screen") {
		return false // a multiplexer passes no images on
	}
	return os.Getenv("KITTY_WINDOW_ID") != "" || os.Getenv("TERM") == "xterm-kitty" ||
		strings.EqualFold(os.Getenv("TERM_PROGRAM"), "ghostty")
}

// setGraphics turns the HUD image on or off (with the frames' layout only:
// after setTermHUD, which sets the lines' margins).
func setGraphics(on bool) {
	gfxHUD = on && termHUD
	if gfxHUD {
		// A row more under the captions than the lines take: the chat's
		// frame has plates over its line, as in the window.
		termSeparator = hud.WindowCall.Separator
		// Leaving, the image goes: the terminal might keep it.
		term.SetExitSequence(kittyDelete())
	} else {
		term.SetExitSequence("")
	}
}

// kittyDelete deletes every image on the screen, and their data.
func kittyDelete() string { return "\x1b_Ga=d,d=A,q=2\x1b\\" }

// gfxScene is the scene of the screen being drawn (the render goroutine's);
// gfxCam, the frame of our camera over the menu in it: an image of its own,
// small and soon drawn, its shape chosen under it (none: no panes).
var gfxScene, gfxCam hud.Scene

// gfxBegin starts collecting a screen's scene.
func gfxBegin() { gfxScene, gfxCam, gfxMenus = hud.Scene{}, hud.Scene{}, nil }

// gfxPane is a video pane's frame (1-based cells, without its frame), as the
// window's: its corners round of 100 round; a form no rectangle, or with a
// neon, it goes round the form, the neon's in its colour.
func gfxPane(in hud.Rect, remote bool, round int, edge look.Edge, shine look.Shine) hud.Pane {
	self, peer := look.Self(), look.Peer()
	selfSeed, peerSeed, _ := look.Seeds()
	c, seed := self, selfSeed
	if remote {
		c, seed = peer, peerSeed
	}
	p := hud.Pane{
		Rect: hud.Rect{Row: in.Row - 1, Col: in.Col - 1, Cols: in.Cols, Rows: in.Rows}, Remote: remote,
		Colour: rgba(c), Seed: seed, Round: round,
	}
	if shine.Neon > 0 || edge.Shaped() {
		p.Form = edge.Bare()
	}
	if shine.Neon > 0 {
		p.Neon, p.Colour = true, look.HueColour(shine.Hue)
	}
	return p
}

// gfxChat frames the chat (or the status) round its content (1-based cells,
// without its frame), half a row out, as the window; divider: the content's
// row (1-based) a line goes across (0: none).
func gfxChat(in hud.Rect, divider int) {
	_, _, seed := look.Seeds()
	gfxScene.Panes = append(gfxScene.Panes, hud.Pane{
		Rect: hud.Rect{Row: in.Row - 1, Col: in.Col - 1, Cols: in.Cols, Rows: in.Rows}, Chat: true, Content: true,
		Colour: rgba(look.Chat()), Seed: seed, Divider: divider, OwnRows: true,
	})
}

// gfxLines puts a menu's lines across into the frame of the pane it is in,
// on these rows of it (1-based): divider whole (0: none), dashes dashed.
func gfxLines(remote bool, divider int, dashes []int) {
	for i := range gfxScene.Panes {
		if p := &gfxScene.Panes[i]; p.Remote == remote && !p.Chat {
			p.Divider, p.Dashes, p.OwnRows = divider, dashes, true
		}
	}
}

// gfxBracket brackets a row (as writePixelBracket's arguments).
func gfxBracket(row, left, width int, spans ...[2]int) {
	gfxScene.Brackets = append(gfxScene.Brackets, hud.Bracket{Row: row - 1, Col: left - 1, Cols: width, Spans: append([][2]int(nil), spans...)})
}

// gfxBorder draws the window's own border in the scene.
func gfxBorder() {
	self, _, _ := look.Seeds()
	gfxScene.Border, gfxScene.BorderSeed = true, self
}

func rgba(c [3]int) color.RGBA { return color.RGBA{uint8(c[0]), uint8(c[1]), uint8(c[2]), 255} }

// gfxGrid is the terminal's cell grid in pixels for cols x rows cells: what
// it reports, or a guess (the terminal scales the image to the cells it is
// laid on anyway).
func gfxGrid(cols, rows int) hud.Grid {
	w, h := term.TermPixelSize()
	cw, ch := 10, 20
	if w > 0 && h > 0 && cols > 0 && rows > 0 {
		cw, ch = max(4, w/cols), max(8, h/rows)
	}
	return hud.Grid{CW: cw, CH: ch}
}

// gfxVideoMask is the cells of the video panes of sc wholly outside their frames'
// inner line (their corners), which the video leaves to the HUD; of those the
// line goes through, the image covers what is outside.
func gfxVideoMask(sc hud.Scene, gr hud.Grid) *hudCanvas {
	mask := newHUDCanvas()
	for _, p := range sc.Panes {
		if p.Chat {
			continue
		}
		inner := p.Frame(gr).Inner
		for r := p.Row; r < p.Row+p.Rows; r++ {
			for c := p.Col; c < p.Col+p.Cols; c++ {
				in := false
				for _, q := range [4][2]float64{{0.02, 0.02}, {0.98, 0.02}, {0.02, 0.98}, {0.98, 0.98}} { // its corners
					in = in || insidePolygon(inner, (float64(c)+q[0])*float64(gr.CW), (float64(r)+q[1])*float64(gr.CH))
				}
				if !in {
					mask.set(r+1, c+1, ' ', hudFg)
				}
			}
		}
	}
	return mask
}

// insidePolygon reports whether x, y is inside poly (even-odd).
func insidePolygon(poly []hud.Pt, x, y float64) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a[1] > y) != (b[1] > y) && x < (b[0]-a[0])*(y-a[1])/(b[1]-a[1])+a[0] {
			in = !in
		}
	}
	return in
}

// The image goes in parts: the border, the frames, the menus'. They change
// only with the layout: a small one is drawn at once, with its text; a large
// one on another goroutine (a few hundred ms for a large screen), and until
// it is ready the screen goes without it, which also passes over the sizes a
// window goes through while dragged.
// The brackets' row changes with the captions' widths, every few seconds:
// it is a strip of its own, one row high, drawn at once.
var gfx struct {
	mu     sync.Mutex
	border gfxLayer // the screen's: the same whatever is in it
	frames gfxLayer
	cam    gfxLayer // our camera's frame over the menu
	strips []string
	menus  []*menuImage // the menus' frames (graphicsmenu.go), the last used last
	menuID int          // the images numbered so far
}

// gfxLayer is an image drawn on a goroutine of its own.
type gfxLayer struct {
	want  gfxJob
	busy  bool   // a goroutine draws it
	ready gfxPNG // the last drawn
	shown gfxJob // the one on the screen (no key: none)
}

type gfxJob struct {
	key   string
	scene hud.Scene
	grid  hud.Grid
	at    hud.Rect // the cells it covers (0-based)
	place string   // where it and its panes are
}

// wanted makes sc over the cells at.
func wanted(sc hud.Scene, gr hud.Grid, at hud.Rect) gfxJob {
	gr.OX, gr.OY = -at.Col*gr.CW, -at.Row*gr.CH
	place := fmt.Sprint(at, sc.Border)
	for _, p := range sc.Panes {
		place += fmt.Sprint(p.Rect)
	}
	return gfxJob{key: fmt.Sprintf("%+v %+v %+v", at, gr, sc), scene: sc, grid: gr, at: at, place: place}
}

// gfxSmall is how large an image (pixels) is drawn at once, the screen
// waiting for it: some milliseconds.
const gfxSmall = 600_000

// panes puts the frames of ps as image id, the size of what they and their
// glow take (gfx.mu held).
func (l *gfxLayer) panes(b *strings.Builder, id int, ps []hud.Pane, gr hud.Grid, cols, rows int) {
	if len(ps) == 0 {
		l.drop(b, id)
		return
	}
	left, top, right, bottom := cols, rows, 0, 0
	for _, p := range ps {
		left, top = min(left, max(0, p.Col-3)), min(top, max(0, p.Row-2))
		right, bottom = max(right, min(cols, p.Col+p.Cols+3)), max(bottom, min(rows, p.Row+p.Rows+2))
	}
	at := hud.Rect{Row: top, Col: left, Cols: max(1, right-left), Rows: max(1, bottom-top)}
	l.put(b, id, wanted(hud.Scene{Panes: ps}, gr, at), at.Cols*gr.CW*at.Rows*gr.CH <= gfxSmall)
}

// put writes job as image id, once it is drawn (now: at once, here); until
// then one before it stays, if its panes are at the same places, or goes
// (gfx.mu held).
func (l *gfxLayer) put(b *strings.Builder, id int, job gfxJob, now bool) {
	if now && l.ready.key != job.key {
		if p := job.draw(); p != nil {
			l.want, l.ready = job, gfxPNG{key: job.key, png: p}
		}
	}
	if l.want.key != job.key {
		l.want = job
		if !l.busy {
			l.busy = true
			go l.draw()
		}
	}
	switch {
	case l.shown.key == job.key:
	case l.ready.key == job.key:
		b.WriteString(kittyPlace(id, l.ready.png, job.at.Row+1, job.at.Col+1, job.at.Cols, job.at.Rows))
		l.shown = job
	case l.shown.key != "" && l.shown.place != job.place:
		l.drop(b, id)
	}
}

// drop takes the layer's image off the screen.
func (l *gfxLayer) drop(b *strings.Builder, id int) {
	if l.shown.key != "" {
		b.WriteString(kittyDeleteID(id))
		l.shown = gfxJob{}
	}
}

// draw is the job's picture (nil: none).
func (job gfxJob) draw() []byte {
	var buf bytes.Buffer
	img := hud.Render(job.scene, job.grid, job.at.Cols*job.grid.CW, job.at.Rows*job.grid.CH)
	if (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img) != nil {
		return nil
	}
	return buf.Bytes()
}

type gfxPNG struct {
	key string
	png []byte
}

// gfxFramesID is the frames' image; the brackets' strips follow it; gfxCamID,
// our camera's frame's.
const (
	gfxFramesID = kittyImageID
	gfxCamID    = kittyImageID - 1
	gfxBorderID = kittyImageID - 2
	gfxMenuID   = kittyImageID - 1032 // and up to 1000 over it: the menus' frames, under the others
)

// gfxOutput is what to write after a screen (cols x rows) for its HUD
// images: nothing when the terminal shows them already. cleared: the
// screen's output clears the terminal, images with it.
func gfxOutput(cols, rows int, cleared bool) string {
	if !gfxHUD {
		return ""
	}
	gr := gfxGrid(cols, rows)
	var b strings.Builder
	gfx.mu.Lock()
	if cleared {
		gfx.border.shown, gfx.frames.shown, gfx.cam.shown, gfx.strips = gfxJob{}, gfxJob{}, gfxJob{}, nil
		for _, m := range gfx.menus {
			m.sent, m.shown = false, ""
		}
	}
	gfxPutMenus(&b, cols, rows, gr)
	if gfxScene.Border {
		border := hud.Scene{Border: true, BorderSeed: gfxScene.BorderSeed}
		gfx.border.put(&b, gfxBorderID, wanted(border, gr, hud.Rect{Cols: cols, Rows: rows}), gfx.border.ready.key == "") // Say starts with it
	} else {
		gfx.border.drop(&b, gfxBorderID)
	}
	gfx.frames.panes(&b, gfxFramesID, gfxScene.Panes, gr, cols, rows)
	gfx.cam.panes(&b, gfxCamID, gfxCam.Panes, gr, cols, rows)
	// The brackets' strips.
	for i, br := range gfxScene.Brackets {
		strip := hud.Bracket{Cols: br.Cols, Spans: br.Spans}
		skey := fmt.Sprintf("%d,%d %+v %+v", br.Row, br.Col, gr, strip)
		if i < len(gfx.strips) && gfx.strips[i] == skey {
			continue
		}
		img := hud.Render(hud.Scene{Brackets: []hud.Bracket{strip}}, gr, br.Cols*gr.CW, gr.CH)
		var buf bytes.Buffer
		if (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img) != nil {
			continue
		}
		b.WriteString(kittyPlace(gfxFramesID+1+i, buf.Bytes(), br.Row+1, br.Col+1, br.Cols, 1))
		for len(gfx.strips) <= i {
			gfx.strips = append(gfx.strips, "")
		}
		gfx.strips[i] = skey
	}
	for i := len(gfxScene.Brackets); i < len(gfx.strips); i++ {
		if gfx.strips[i] != "" {
			b.WriteString(kittyDeleteID(gfxFramesID + 1 + i))
		}
	}
	gfx.strips = gfx.strips[:min(len(gfx.strips), len(gfxScene.Brackets))]
	gfx.mu.Unlock()
	return b.String()
}

// draw draws the image wanted, and again while newer ones are wanted
// meanwhile; then the screen is drawn again, with it.
func (l *gfxLayer) draw() {
	for {
		gfx.mu.Lock()
		job := l.want
		gfx.mu.Unlock()
		p := job.draw()
		gfx.mu.Lock()
		if p != nil && l.want.key == job.key {
			l.ready = gfxPNG{key: job.key, png: p}
		}
		if l.want.key == job.key {
			l.busy = false
			gfx.mu.Unlock()
			RequestRedraw()
			return
		}
		gfx.mu.Unlock()
	}
}

func kittyDeleteID(id int) string {
	return fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", id)
}

// kittyPlace sends a PNG as image id and lays it over cols x rows cells
// from row, col (1-based), above the text, replacing the one before; the
// cursor stays where it was. q=2: the terminal answers nothing (an answer
// would come as input).
func kittyPlace(id int, pngData []byte, row, col, cols, rows int) string {
	return fmt.Sprintf("\x1b7\x1b[%d;%dH", row, col) +
		kittySend(fmt.Sprintf("a=T,f=100,t=d,i=%d,p=1,q=2,C=1,z=1,c=%d,r=%d", id, cols, rows), pngData) + "\x1b8"
}

// kittySend sends a PNG with the protocol's command what.
func kittySend(what string, pngData []byte) string {
	data := base64.StdEncoding.EncodeToString(pngData)
	var b strings.Builder
	for i := 0; i < len(data) || i == 0; i += kittyChunk {
		chunk := data[i:min(len(data), i+kittyChunk)]
		more := 0
		if i+kittyChunk < len(data) {
			more = 1
		}
		if i == 0 {
			fmt.Fprintf(&b, "\x1b_G%s,m=%d;%s\x1b\\", what, more, chunk)
		} else {
			fmt.Fprintf(&b, "\x1b_Gm=%d;%s\x1b\\", more, chunk)
		}
	}
	return b.String()
}
