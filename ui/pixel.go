package ui

import (
	"github.com/svanichkin/say/cells"
	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/say/internal/actions"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/api"
	"image/color"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/svanichkin/saycore/codec"
	"maps"
)

// The pixel window (package gui) shows this interface instead of a
// terminal. It takes the terminal output for the layout and text (in a
// monospaced font, a character a cell) and sends keys and clicks here. Video
// panes are not
// written as cells: writeChatPane marks the pane and hands the frame over
// (PixelFrame), and the window draws it at any resolution.

var pixelMode bool

// PixelMode reports whether Say draws into its window (SetPixelMode), not
// a terminal.
func PixelMode() bool { return pixelMode }

// SetPixelMode prepares the interface for the pixel window: 24-bit colour,
// no terminal input (the window sends it). Call it before the renderer
// starts.
func SetPixelMode() {
	pixelMode = true
	colorMode.Store(int32(ColorTrue))
	// The window's room round the call screen (hud.WindowCall, a tablet's
	// too): the panes' frames reach some 1.5 cells out, two cells between them.
	termBorder, termSeparator = hud.WindowCall.Border, hud.WindowCall.Separator
	termSide, termGap = hud.WindowCall.Side, hud.WindowCall.Gap
}

// writeChatFrame frames the chat, or the status, round its content in
// (1-based cells, without the frame): marked for the window, which frames
// it half a row out, as every frame round content (hud.ContentFrameOf);
// divider: the content's row (1-based) a line goes across the top of. In a
// terminal the lines go a cell out (hudBox), or into the image, as the
// window's.
func writeChatFrame(cv *canvas, h *hudCanvas, in hud.Rect, divider int) {
	if pixelMode {
		cv.g.MarkChat(cells.Pane{Row: in.Row - 1, Col: in.Col - 1, Cols: in.Cols, Rows: in.Rows, Content: true, Divider: divider})
		return
	}
	_, _, seed := look.Seeds()
	if !gfxHUD {
		hudBox(h, in, look.Chat(), seed, false, true)
		return
	}
	gfxChat(in, max(0, divider-1)) // the line has the row above to itself
	frame := newHUDCanvas()        // its lines' cells blank
	hudBox(frame, in, look.Chat(), seed, false, true)
	frame.blank()
	maps.Copy(h.cells, frame.cells)
}

// statusHeading puts what comes after the first ": " of the first line on
// the next one: the part before it is the heading ("Dial failed", "Error").
// Colons with no space after them (an address) do not count.
func statusHeading(msg string) string {
	first, rest, _ := strings.Cut(msg, "\n")
	head, tail, ok := strings.Cut(first, ": ")
	if !ok || strings.TrimSpace(head) == "" || strings.TrimSpace(tail) == "" {
		return msg
	}
	out := head + "\n" + strings.TrimSpace(tail)
	if rest != "" {
		out += "\n" + rest
	}
	return out
}

// statusPadCols is the room left and right of the status text in its frame.
const statusPadCols = 3

// writePixelStatusFrame puts the status lines (say "…", connecting and the
// like), nLines of them width wide from startRow, in a frame of the chat's
// kind: some room round the text, and no wider or taller than the window.
// It returns the content's place, inside the frame; divider is the line
// (0-based) a line goes across the top of in the window (-1 none; a terminal
// draws its own).
func writePixelStatusFrame(cv *canvas, h *hudCanvas, width, nLines, startRow, cols, rows, divider int) hud.Rect {
	const padCols, minCols = statusPadCols, 30
	in := hud.Rect{Cols: min(max(minCols, width+2*padCols), cols-2*termSide), Rows: min(nLines, rows-2*termBorder-2)}
	if in.Cols < 4 || in.Rows < 1 {
		return hud.Rect{}
	}
	in.Row, in.Col = max(2, startRow), 1+(cols-in.Cols)/2
	if !pixelMode { // the lines inside its width
		in.Col, in.Cols = in.Col+1, in.Cols-2
	}
	writeChatFrame(cv, h, in, divider+1)
	return in
}

// KeyInput types r, as a key in the terminal would ('\r' sends, 0x7f
// erases).
func KeyInput(r rune) { chatKey(r) }

// PasteInput pastes s into the chat input (or sends the file it names).
func PasteInput(s string) { chatPaste(s) }

// ClickAt clicks the cell at col, row (1-based, as terminal mouse reports).
func ClickAt(col, row int) {
	handleMouseEvent(mouseEvent{button: 0, col: col, row: row, pressed: true})
}

// Interrupt stops Say, as Ctrl+C in the terminal does.
func Interrupt() { interruptSelf() }

// WindowClosed is the window's close button (Say goes on, hidden): the
// call is hung up, a call being dialled cancelled.
func WindowClosed() {
	if api.ChatConnected() {
		api.LogV("[ui] hang up (the window closed)")
		go actions.Current().HangUp()
		return
	}
	cancelDial()
}

// FrameRGB applies the display gamma and any local colour filter to a frame
// colour. The encoded frame and network stream are unchanged.
func FrameRGB(y, cb, cr byte) (r, g, b byte) {
	ri, gi, bi := videoDisplayRGB(y, cb, cr)
	return byte(ri), byte(gi), byte(bi)
}

// FrameY applies the same display gamma to the window's monochrome video.
func FrameY(y byte) byte { return videoGammaY[y] }

// Each detail step adds one row and the proportional number of columns,
// preserving the pane's aspect. The steps come from Cmd+ / Cmd- alone (an
// automatic step earned by clean incoming video, every 2 s, changed the
// picture's grid under the viewer: gone). The requested size can reach
// twice the pane size, within the codec's frame limit.
var videoDetail atomic.Int32

// SetVideoDetail sets the number of detail steps.
func SetVideoDetail(steps int) {
	videoDetail.Store(int32(min(max(0, steps), currentDetailLimit())))
	RequestRedraw()
}

// StepVideoDetail is called for one Cmd+ or Cmd- press.
func StepVideoDetail(delta int) {
	if delta == 0 {
		return
	}
	limit := currentDetailLimit()
	steps := min(int(videoDetail.Load()), limit)
	switch {
	case delta > 0 && steps < limit:
		steps++
	case delta < 0 && steps > 0:
		steps--
	}
	videoDetail.Store(int32(steps))
	RequestRedraw()
}

// currentDetailLimit uses the current window's pane as the basis for the
// steps. The window has not reported a pane before a call.
func currentDetailLimit() int {
	selfSlotMu.RLock()
	cols, rows := selfViewport.Peer.Cols, selfViewport.Peer.Rows
	selfSlotMu.RUnlock()
	return detailLimit(cols, rows)
}

// steppedDetailCols preserves the pane's aspect as rows change one by one.
// With an odd number of columns, some steps add one column and others two.
func steppedDetailCols(cols, rows, steps int) int {
	if rows <= 0 {
		return cols
	}
	return (cols*(rows+steps) + rows/2) / rows
}

// detailLimit allows the original 2x pane size, clipped by the codec's limit.
// The source is not a hard pixel-for-pixel ceiling: a 4x8 glyph has one shape
// and two colours, so more cells can still approximate the same source better.
func detailLimit(cols, rows int) int {
	if cols <= 0 || rows <= 0 {
		return 0
	}
	maxCols := min(2*cols, codec.MaxFrameCols)
	steps := max(0, min(rows, codec.MaxFrameRows-rows))
	for steps > 0 && steppedDetailCols(cols, rows, steps) > maxCols {
		steps--
	}
	return steps
}

// detailSize is a pane's requested frame size. One step adds one row.
func detailSize(cols, rows int) (int, int) {
	if pixelMode {
		steps := min(detailLimit(cols, rows), int(videoDetail.Load()))
		cols = steppedDetailCols(cols, rows, steps)
		rows += steps
	}
	return min(cols, codec.MaxFrameCols), min(rows, codec.MaxFrameRows)
}

// Frames handed to the window, by the id in the pane mark. Only the latest
// few are kept: the window draws the frame of the last mark it read.
var pixelFrames struct {
	sync.Mutex
	seq    uint64
	frames map[uint64]*codec.TextFrame
}

// PixelFrame returns a frame handed to the window (nil if too old).
func PixelFrame(id uint64) *codec.TextFrame {
	pixelFrames.Lock()
	defer pixelFrames.Unlock()
	return pixelFrames.frames[id]
}

// GridFrame keeps the read-only pictures of one grid alive independently
// of the rolling frame cache. Drop the whole value when replacing the grid.
type GridFrame struct {
	Grid   *cells.Grid
	Frames map[uint64]*codec.TextFrame
}

// RetainGrid runs at handoff, before a slow renderer can fall behind.
func RetainGrid(g *cells.Grid) GridFrame {
	f := GridFrame{Grid: g}
	pixelFrames.Lock()
	defer pixelFrames.Unlock()
	for _, p := range g.Panes {
		if frame := pixelFrames.frames[p.Frame]; frame != nil {
			if f.Frames == nil {
				f.Frames = make(map[uint64]*codec.TextFrame)
			}
			f.Frames[p.Frame] = frame
		}
	}
	return f
}

// writePixelPane marks a video pane on the grid: its rect
// (1-based cells), the id of its frame and whose it is (L ours, R the
// peer's), and, for a menu in it, the row a line goes across the top of.
func writePixelPane(cv *canvas, frame *codec.TextFrame, at hud.Rect, remote bool, round int, edge look.Edge, shine look.Shine, menu bool, divider int, dashes []int) {
	pixelFrames.Lock()
	if pixelFrames.frames == nil {
		pixelFrames.frames = map[uint64]*codec.TextFrame{}
	}
	pixelFrames.seq++
	id := pixelFrames.seq
	pixelFrames.frames[id] = frame
	delete(pixelFrames.frames, id-16)
	pixelFrames.Unlock()
	// Over: a menu in it, not video (the text windows' dots behind its
	// items); lines across along the tops of rows (1-based): a menu's,
	// + < x's and dashed over a block set apart.
	cv.g.MarkPane(cells.Pane{Row: at.Row - 1, Col: at.Col - 1, Cols: at.Cols, Rows: at.Rows, Frame: id, Remote: remote, Round: round, Edge: edge, Shine: shine, Over: menu, Divider: divider, Dashes: dashes})
}

// writePixelBracket marks a row for brackets on the grid: 1-based row and
// column, its width, then where each piece of text starts and ends in it
// (0-based columns of the row). The window draws a block at each end and a
// line between the texts.
func writePixelBracket(cv *canvas, row, left, width int, spans ...[2]int) {
	if !pixelMode {
		hudBracket(cv, row, left, width, spans...)
		return
	}
	cv.g.MarkBracket(cells.Bracket{Row: row - 1, Col: left - 1, Cols: width, Spans: append([][2]int(nil), spans...)})
}

// bracketRow brackets the row at (a caption's, or all of them): its ends at
// the frames' lines; texts are where its pieces of text start and end, in
// the screen's columns.
func bracketRow(cv *canvas, at hud.Rect, texts ...[2]int) {
	at = frameCols(at)
	for i := range texts {
		texts[i][0] -= at.Col
		texts[i][1] -= at.Col
	}
	writePixelBracket(cv, at.Row, at.Col, at.Cols, texts...)
}

// AccentMono reports whether the window tints each pane in its owner's
// accent colour: with -bw (black and white video), rather than grey.
func AccentMono() bool {
	spec := activeColorFilter.Load()
	return pixelMode && spec != nil && spec.key == "bw"
}

// staticPixelFrame is the window's no-signal noise for a pane of cols x
// rows cells: a TV's snow in pixels (api.NoisePixels, 4 x 8 a cell, as the
// window draws cells), not glyphs.
func staticPixelFrame(cols, rows int, now time.Time) *codec.TextFrame {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	n := cols * rows
	cells := make([]byte, 7*n)
	return &codec.TextFrame{Cols: cols, Rows: rows, Width: cols * 4, Height: rows * 8,
		Glyphs: cells[:n:n], FgYCbCr: cells[n : 4*n : 4*n], BgYCbCr: cells[4*n:],
		Pixels: api.NoisePixels(cols*4, rows*8)}
}

// testCardPixelFrame is the TV test card for the window, drawn in pixels
// (SMPTE colour bars, testCardPixels), not in the cells' glyphs: a frame
// of cols x rows cells holding only the picture, at twice the cells'
// pixels across and down (its edges stay sharp drawn larger). Built once
// for the pane's size, again only when the size changes.
func testCardPixelFrame(cols, rows int) *codec.TextFrame {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	testCard.Lock()
	defer testCard.Unlock()
	if f := testCard.frame; f != nil && f.Cols == cols && f.Rows == rows {
		return f
	}
	n := cols * rows
	cells := make([]byte, 7*n)
	testCard.frame = &codec.TextFrame{Cols: cols, Rows: rows, Width: cols * 4, Height: rows * 8,
		Glyphs: cells[:n:n], FgYCbCr: cells[n : 4*n : 4*n], BgYCbCr: cells[4*n:],
		Pixels: testCardPixels(cols*8, rows*16, 1, 1)}
	return testCard.frame
}

// testCard is the window's test card for the size it was built for.
var testCard struct {
	sync.Mutex
	frame *codec.TextFrame
}

// testCardPixels is the TV test card at w x h pixels, the window's and
// (made cells) the terminal's: seven bars of full colour (white, yellow,
// cyan, green, magenta, red, blue), each as wide, over four fifths of the
// height; a strip under them (blue, black, magenta, black, cyan, black,
// white); a strip of grey, a ramp from white to black over its left half
// and ten steps from white to black over its right; at the bottom dark
// grey, black, grey, then black. Its edges fall on multiples of sx across
// and sy down (the terminal's cells, 4 x 8: a cell of two colours became a
// glyph's jagged edge; the window's 1), the ramp a step each sx.
func testCardPixels(w, h, sx, sy int) *codec.Pixels {
	type rgb [3]uint8
	p := &codec.Pixels{W: w, H: h, Y: make([]byte, w*h), Cb: make([]byte, w*h), Cr: make([]byte, w*h)}
	snap := func(v, s int) int { return (v + s/2) / s * s }
	set := func(x0, y0, x1, y1 int, c rgb) {
		x0, x1, y0, y1 = snap(x0, sx), snap(x1, sx), snap(y0, sy), snap(y1, sy)
		x0, y0, x1, y1 = max(0, x0), max(0, y0), min(w, x1), min(h, y1)
		yy, u, v := color.RGBToYCbCr(c[0], c[1], c[2])
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				i := y*w + x
				p.Y[i], p.Cb[i], p.Cr[i] = yy, u, v
			}
		}
	}
	bars := func(y0, y1 int, colours []rgb) {
		for k, c := range colours {
			set(k*w/len(colours), y0, (k+1)*w/len(colours), y1, c) // each as wide
		}
	}
	// The bands' edges, in steps of sy, each band at least a step high.
	n := h / sy
	b1 := max(1, min(n-3, (n*795+500)/1000))
	b2 := max(b1+1, min(n-2, (n*852+500)/1000))
	b3 := max(b2+1, min(n-1, (n*911+500)/1000))
	y1, y2, y3 := b1*sy, b2*sy, b3*sy
	bars(0, y1, []rgb{{255, 255, 255}, {255, 230, 0}, {0, 255, 255}, {40, 255, 0}, {255, 60, 255}, {255, 40, 40}, {0, 0, 230}})
	bars(y1, y2, []rgb{{0, 0, 230}, {0, 0, 0}, {255, 60, 255}, {0, 0, 0}, {90, 255, 255}, {0, 0, 0}, {255, 255, 255}})
	half := snap(w/2, sx)
	for x := 0; x < half; x += sx {
		v := uint8(255 - 255*x/max(1, half-sx)) // the ramp, a step each sx
		set(x, y2, x+sx, y3, rgb{v, v, v})
	}
	for k := range 10 {
		v := uint8(255 - 255*k/9) // the steps
		set(half+k*(w-half)/10, y2, half+(k+1)*(w-half)/10, y3, rgb{v, v, v})
	}
	bars(y3, h, []rgb{{60, 60, 60}, {0, 0, 0}, {85, 85, 85}, {0, 0, 0}, {0, 0, 0}, {0, 0, 0}})
	return p
}
