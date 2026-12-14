//go:build darwin || windows || ((linux || freebsd || netbsd) && cgo)

package gui

import (
	"github.com/svanichkin/say/clip"
	"github.com/svanichkin/say/keys"
	"io/fs"
	"log"
	"math"
	"os"
	"regexp"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// The window works as a terminal does: the cell size follows the text
// (rowPoints tall, half as wide), and resizing the window changes how many
// cells there are. Cmd+ and Cmd- change video detail one cell step at a time.
const (
	rowPoints = 16 // the height of a row of text, in points
	minCols   = 40
	minRows   = 16

	// phoneRowPoints is a row's on a phone or a tablet, held closer and
	// tapped with a finger: a little larger.
	phoneRowPoints = 19
)

// closeWait is how long the window waits for Say to stop after its close
// button, before it closes anyway.
const closeWait = 5 * time.Second

type game struct {
	screen    *Screen
	in        Input
	done      atomic.Bool
	closing   bool
	closingAt time.Time
	place     placeKeeper // the window's place, kept for the next start

	// Cell size and font, in device pixels, for the monitor's scale.
	phone  bool // a phone's or a tablet's (phoneCell)
	scale  float64
	cw, ch int
	font   *fonts

	// Layout in device pixels: the window and where the grid starts in it.
	outW, outH int
	ox, oy     int

	// What was drawn last: redraw only when something changed.
	drawnAt        time.Time
	drawnVersion   uint64
	hovered        [2]int // the cell under the pointer (hover)
	drawnW, drawnH int
	drawnOver      int
	drawnShift     int
	dirty          bool
	shown          bool        // a screen was drawn since the start
	hidden         bool        // the window off the screen (Update): Draw draws nothing
	released       bool        // and its images were freed
	freed          atomic.Bool // released, for others than Draw

	r renderer

	held     map[ebiten.Key]*press // the keys down that repeat
	touches  []ebiten.TouchID
	finger   finger        // the finger on the screen (a phone's, a tablet's)
	over     int           // how much taller the screen is than the view, pixels (a phone's chat under the views)
	safe     atomic.Int32  // what the system covers at the top of the view, pixels (a phone's clock and camera)
	covered  int           // the rows that is, told (Input.Covered)
	scroll   int           // the screen moved up this many pixels, 0 to over
	shift    int           // and with the keyboard up (settle): the screen's picture is drawn so much higher
	lift     atomic.Int32  // a phone's keyboard's height over the view, pixels (0: down)
	keyboard func(up bool) // a phone's: its keyboard comes up, or goes (nil: none)
}

// setMetrics sizes the cells and the font for a device scale factor. A cell
// is a multiple of 8x16 device pixels, so box drawing stays sharp and a
// Unifont pixel is a whole number of device pixels: rows come out nearest to
// rowPoints, the smaller size when two are as near (at 150%, say). A phone's
// (width pixels wide): phoneCell.
func (g *game) setMetrics(scale float64, width int) {
	if scale <= 0 {
		scale = 1
	}
	k := 2 * max(1, int(math.Ceil(rowPoints*scale/(2*cellH)-0.5)))
	if g.phone {
		k = phoneCell(scale, width)
	}
	if scale == g.scale && g.cw == cellW*k {
		// The font goes while the window is hidden (Draw) and comes back
		// when it is drawn again.
		if g.font == nil && !g.hidden {
			g.font = newFonts(float64(g.cw))
			g.dirty = true
		}
		return
	}
	g.scale = scale
	g.cw, g.ch = cellW*k, cellH*k
	g.font = newFonts(float64(g.cw))
	g.r.shapes = map[uint32]*ebiten.Image{}
	g.dirty = true
	if g.in.Resized != nil {
		g.in.Resized() // text widths changed
	}
}

// phoneCell is a phone's cell, in steps of cellW x cellH device pixels: the
// rows nearest to phoneRowPoints, as long as minCols columns fit the width
// (an address in its frame). Its pixels are too small for half a one at a
// character's edge to be seen: not only the even steps a computer's takes.
func phoneCell(scale float64, width int) int {
	k := int(math.Round(phoneRowPoints * scale / cellH))
	if width > 0 {
		k = min(k, width/(minCols*cellW))
	}
	return max(1, k)
}

func (g *game) Update() error {
	if g.in.Pump != nil {
		g.in.Pump()
	}
	if g.done.Load() {
		g.place.flush()
		return end()
	}
	if !g.closing && (quitAsked() || ebiten.IsWindowBeingClosed()) {
		g.place.flush()
		if quitting() {
			g.closing = true
			g.closingAt = time.Now()
			log.Printf("[gui] quitting")
			if g.in.Interrupt != nil {
				g.in.Interrupt() // Say hangs up and stops; the window goes with it
			}
		} else {
			// The window's close button closes the window, not Say (a
			// call in it ends): it goes on, waiting for calls (one coming in shows the window
			// again, so does its Dock icon); Cmd+Q, Ctrl+C quit.
			log.Printf("[gui] the window closed: Say goes on")
			if g.in.Closed != nil {
				g.in.Closed() // a call or its dialling ends with it
			}
			HideWindow()
		}
	}
	if g.closing && time.Since(g.closingAt) > closeWait {
		// Say did not stop in time: the window goes anyway, and with it the
		// process (Run returns).
		log.Printf("[gui] Say did not stop within %v of closing the window: quitting", closeWait)
		return end()
	}
	if g.closing {
		return nil
	}
	g.place.update(time.Now())
	g.hidden = appHidden() || ebiten.IsWindowMinimized()
	if windowHidden.Swap(g.hidden) != g.hidden && !g.phone {
		if g.in.Hidden != nil {
			g.in.Hidden(g.hidden)
		}
		if !g.hidden {
			wakeWindow()
		}
	}
	if g.hidden && !g.phone {
		return nil
	}
	g.keys()
	g.mouse()
	g.settle()
	g.dropped()
	return nil
}

// dropped gives the files dragged onto the window to Say as their paths,
// as a terminal pastes a file dropped on it (the chat sends it).
func (g *game) dropped() {
	fsys := ebiten.DroppedFiles()
	if fsys == nil || g.in.Paste == nil {
		return
	}
	ents, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return
	}
	for _, e := range ents {
		if p, ok := e.(ebiten.AbsPather); ok && !e.IsDir() {
			g.in.Paste(p.AbsPath())
		}
	}
}

func (g *game) keys() {
	ctrl := ebiten.IsKeyPressed(ebiten.KeyControl)
	meta := ebiten.IsKeyPressed(ebiten.KeyMeta)
	cmd := meta || (runtime.GOOS != "darwin" && ctrl)
	if (ctrl && inpututil.IsKeyJustPressed(ebiten.KeyC)) || (meta && inpututil.IsKeyJustPressed(ebiten.KeyQ)) {
		if g.in.Interrupt != nil {
			g.in.Interrupt() // Ctrl+C, Cmd+Q: Say quits
		}
		return
	}
	if cmd && inpututil.IsKeyJustPressed(ebiten.KeyV) {
		if s := clip.Read(); s != "" && g.in.Paste != nil {
			g.in.Paste(s)
		}
		return
	}
	if cmd && (inpututil.IsKeyJustPressed(ebiten.KeyEqual) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadAdd)) {
		if g.in.Detail != nil {
			g.in.Detail(1)
		}
		return
	}
	if cmd && (inpututil.IsKeyJustPressed(ebiten.KeyMinus) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadSubtract)) {
		if g.in.Detail != nil {
			g.in.Detail(-1)
		}
		return
	}
	if g.in.Key == nil {
		return
	}
	if !ctrl && !meta {
		for _, r := range typed(string(ebiten.AppendInputChars(nil))) {
			g.in.Key(r)
		}
	}
	if g.repeated(ebiten.KeyEnter) || g.repeated(ebiten.KeyNumpadEnter) {
		g.in.Key('\r')
	}
	if g.repeated(ebiten.KeyBackspace) {
		g.in.Key(0x7f)
	}
	for _, k := range arrowKeys {
		if g.repeated(k.key) {
			g.in.Key(k.r)
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		g.in.Key(keys.Esc)
	}
}

// keyNames are iOS's names of the keys that are no characters: Ebitengine
// gives them there as typed, beside the key itself.
var keyNames = regexp.MustCompile(`UIKeyInput(UpArrow|DownArrow|LeftArrow|RightArrow|Escape|PageUp|PageDown|Home|End|Delete|F[0-9]+)`)

// typed is the text of what was typed.
func typed(chars string) string {
	if !strings.Contains(chars, "UIKeyInput") {
		return chars
	}
	return keyNames.ReplaceAllString(chars, "")
}

// arrowKeys are the arrows as the interface's keys.
var arrowKeys = []struct {
	key ebiten.Key
	r   rune
}{{ebiten.KeyArrowUp, keys.Up}, {ebiten.KeyArrowDown, keys.Down}, {ebiten.KeyArrowLeft, keys.Left}, {ebiten.KeyArrowRight, keys.Right}}

// repeated reports a key press and its auto-repeat while held.
func (g *game) repeated(k ebiten.Key) bool {
	if !ebiten.IsKeyPressed(k) {
		delete(g.held, k)
		return false
	}
	if g.held == nil {
		g.held = map[ebiten.Key]*press{}
	}
	if g.held[k] == nil {
		g.held[k] = &press{}
	}
	return g.held[k].now(time.Now())
}

// A key held is pressed at once, again after repeatAfter and from then on
// every repeatEvery: by the clock, for the window's ticks come as it is
// drawn, not at a steady rate.
const (
	repeatAfter = 500 * time.Millisecond
	repeatEvery = 50 * time.Millisecond
)

// press is a key (or a finger's swipe) held: when it is pressed next.
type press struct{ next time.Time }

func (p *press) now(t time.Time) bool {
	switch {
	case p.next.IsZero():
		p.next = t.Add(repeatAfter)
	case t.Before(p.next):
		return false
	default:
		p.next = p.next.Add(repeatEvery)
		if p.next.Before(t) { // the window did not tick for a while
			p.next = t.Add(repeatEvery)
		}
	}
	return true
}

// mouse clicks where the mouse is pressed; a finger (a phone's, a
// tablet's) clicks where it is lifted, unless it moved: then it dragged
// the screen (taller than the view: a phone's chat under the views). In a
// menu a finger is its keys, wherever on the screen: a swipe the arrow that
// way, held the arrow held, a tap Enter on the chosen item.
func (g *game) mouse() {
	g.hover()
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		g.click(ebiten.CursorPosition())
	}
	g.touches = inpututil.AppendJustPressedTouchIDs(g.touches[:0])
	if len(g.touches) > 0 && !g.finger.on {
		x, y := ebiten.TouchPosition(g.touches[0])
		g.finger = finger{on: true, id: g.touches[0], x: x, y: y, from: g.scroll, menu: g.in.Menu != nil && g.in.Menu()}
	}
	if !g.finger.on {
		return
	}
	if inpututil.IsTouchJustReleased(g.finger.id) {
		g.finger.on = false
		if g.finger.menu {
			if !g.finger.moved && g.in.Tap != nil && g.in.Tap(g.lift.Load() > 0) && g.keyboard != nil {
				g.keyboard(true)
			}
			return
		}
		if !g.finger.moved {
			g.click(g.finger.x, g.finger.y)
			return
		}
		// At rest at the top or at the end, whichever is nearer.
		if g.scroll*2 < g.over {
			g.scroll = 0
		} else {
			g.scroll = g.over
		}
		return
	}
	x, y := ebiten.TouchPosition(g.finger.id)
	if g.finger.menu {
		g.swipe(x, y)
		return
	}
	if d := g.finger.y - y; g.finger.moved || d > g.ch/2 || -d > g.ch/2 {
		if !g.finger.moved && g.hideKeyboard() {
			g.finger.from = g.over // where the keyboard had it: the screen's end
		}
		g.finger.moved = true
		g.scroll = min(max(0, g.finger.from+d), g.over)
	}
}

// swipe is the finger at x, y in a menu: moved far enough, the arrow that
// way is pressed, once a swipe; the finger kept down then, again and again,
// as a key held.
func (g *game) swipe(x, y int) {
	f := &g.finger
	if !f.moved {
		f.arrow = swipeKey(x-f.x, y-f.y, g.ch)
		if f.moved = f.arrow != 0; f.moved {
			g.hideKeyboard() // off the field
		}
	}
	if !f.moved {
		return
	}
	if f.held.now(time.Now()) && g.in.Key != nil {
		g.in.Key(f.arrow)
	}
}

// hideKeyboard puts a phone's keyboard away: the screen dragged, a menu
// swiped, a tap past the line typed in; false: it is not up.
func (g *game) hideKeyboard() bool {
	if g.keyboard == nil || g.lift.Load() == 0 {
		return false
	}
	g.keyboard(false)
	return true
}

// swipeKey is the arrow of a finger moved dx, dy pixels (0: less than
// least, no swipe).
func swipeKey(dx, dy, least int) rune {
	ax, ay := max(dx, -dx), max(dy, -dy)
	switch {
	case max(ax, ay) < least:
		return 0
	case ay >= ax && dy < 0:
		return keys.Up
	case ay >= ax:
		return keys.Down
	case dx < 0:
		return keys.Left
	}
	return keys.Right
}

// finger is a finger on the screen: where it touched, the screen's scroll
// then, whether it has moved since (a drag or a swipe, not a tap); in a
// menu, the arrow it swiped, held since.
type finger struct {
	on, moved bool
	id        ebiten.TouchID
	x, y      int
	from      int
	menu      bool
	arrow     rune
	held      press
}

// settle finds how far up the screen's picture is drawn: scrolled, or with
// the keyboard up its end just over it. The picture itself stays as it is.
func (g *game) settle() {
	g.shift = g.scroll
	if lift := int(g.lift.Load()); lift > 0 {
		g.shift = g.over + lift
	}
}

// click is a click at pixel x, y: on its cell; on a line typed in, a
// phone's keyboard comes up, elsewhere it goes.
func (g *game) click(x, y int) {
	y += g.shift
	if g.in.Click == nil || x < g.ox || y < g.oy {
		g.hideKeyboard()
		return
	}
	col, row := (x-g.ox)/g.cw, (y-g.oy)/g.ch
	cols, rows := g.screen.Size()
	if col >= cols || row >= rows {
		g.hideKeyboard()
		return
	}
	g.in.Click(col+1, row+1)
	if g.keyboard != nil && g.in.Typed != nil && g.in.Typed(col+1, row+1) {
		g.keyboard(true)
	} else {
		g.hideKeyboard()
	}
}

// hover tells where the pointer is when it moves to another cell (0, 0:
// out of the window).
func (g *game) hover() {
	if g.in.Hover == nil {
		return
	}
	x, y := ebiten.CursorPosition()
	y += g.shift
	cols, rows := g.screen.Size()
	at := [2]int{}
	if x >= g.ox && y >= g.oy {
		if col, row := (x-g.ox)/g.cw, (y-g.oy)/g.ch; col < cols && row < rows {
			at = [2]int{col + 1, row + 1}
		}
	}
	if at != g.hovered {
		g.hovered = at
		g.in.Hover(at[0], at[1])
	}
}

// end ends the window, and Say with it. With the window off the screen (the
// system look's, the tray's) the process ends here: handed to Ebitengine's
// end, the window was taken down by showing it first (a white window for a
// moment after Quit).
func end() error {
	if !ebiten.IsWindowVisible() {
		os.Exit(0)
	}
	return ebiten.Termination
}

// quitting reports whether closing the window is quitting Say: Quit in the
// Dock or the app menu, Cmd+Q (Alt+F4 on Windows closes the window, as its
// button does).
func quitting() bool {
	return quitAsked() || ebiten.IsKeyPressed(ebiten.KeyMeta) && ebiten.IsKeyPressed(ebiten.KeyQ)
}

// Quitting reports whether Say was asked to quit (the Dock's Quit, the app
// menu's, Cmd+Q).
func Quitting() bool { return quitAsked() }

// HideWindow takes the window off the screen, Say going on, waiting for
// calls (macOS: the app hidden, its Dock icon brings it back; Windows: to
// the taskbar).
func HideWindow() { hideApp() }

var windowWake = make(chan struct{}, 1)

func wakeWindow() {
	select {
	case windowWake <- struct{}{}:
	default:
	}
}

// ShowWindow brings the window back, in front (a call coming in).
func ShowWindow() {
	wakeWindow()
	showApp()
	wakeWindow()
}

// Layout makes the screen the window's size in device pixels and fits the
// cell grid into it.
func (g *game) Layout(w, h int) (int, int) {
	s := ebiten.Monitor().DeviceScaleFactor()
	dw, dh := int(float64(w)*s), int(float64(h)*s)
	g.setMetrics(s, dw)
	// The screen taller than the view (a phone's call, its chat under the
	// views): asked each time, it changes as a call starts and ends.
	tall := false
	if g.in.Covered != nil && g.ch > 0 {
		n := 0
		if safe := int(g.safe.Load()); safe > 0 { // a frame's line and plates too, 1.5 cells out
			n = (safe - g.oy + 3*g.cw/2 + g.ch - 1) / g.ch
		}
		if n != g.covered {
			g.covered, g.dirty = n, true
			g.in.Covered(n)
		}
	}
	if g.in.Rows != nil && g.cw > 0 {
		cols, shown := max(minCols, dw/g.cw), max(minRows, dh/g.ch+1)
		_, now := g.screen.Size()
		tall = g.in.Rows(cols, shown) != now
	}
	if dw != g.outW || dh != g.outH || g.dirty || tall {
		g.outW, g.outH = dw, dh
		cols := max(minCols, dw/g.cw)
		// One row more than fits, half of it past the top and half past the
		// bottom: the margins there are rows of blank, and whole rows left
		// more room above and below than the side bars do at the sides.
		rows := max(minRows, dh/g.ch+1)
		g.ox = max(0, (dw-cols*g.cw)/2)
		g.oy, g.over = (dh-rows*g.ch)/2, 0
		if g.in.Rows != nil { // the screen taller than the view: its rows past it scrolled to
			all := max(rows, g.in.Rows(cols, rows))
			rows, g.over = all, (all-rows)*g.ch
		}
		if g.screen.Resize(cols, rows) && g.in.Resized != nil {
			g.in.Resized()
		}
		g.scroll = min(g.scroll, g.over)
		g.settle()
		g.dirty = true
	}
	return dw, dh
}
