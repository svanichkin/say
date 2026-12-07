package ui

import (
	"github.com/svanichkin/say/api"
	"github.com/svanichkin/say/lang"
	"strings"
	"sync"
	"time"

	"github.com/svanichkin/say/codec"
)

// The home screen's camera: while a column opened from an item with Camera
// is open (ghost mode's Appearance, and the choices opened from it), our
// picture stands over the middle column, as wide as its frame, in the
// camera's shape, framed as our video is in a call (our accent, our seed);
// the columns move down so that both stand centred. Without frames yet, as
// a call's pane: the noise, then the test card. Who feeds it starts the
// camera when the picture is drawn and stops it when it no longer is.

var homeCam struct {
	sync.Mutex
	frame      *codec.TextFrame
	at         time.Time
	cols, rows int
	drawn      time.Time // the picture last drawn
	start      func()
}

const (
	homeCamW, homeCamH = 352, 288 // the camera's shape (its frames are cut to it)
	homeCamStale       = time.Second
	homeCamMinRows     = 4
)

// SetHomeCamera is what starts our camera for the home screen's picture
// (done each time the picture is drawn: it starts the camera once).
func SetHomeCamera(start func()) {
	homeCam.Lock()
	homeCam.start = start
	homeCam.Unlock()
}

// SetHomeCameraFrame shows f as the home screen's picture (nil: none, the
// noise).
func SetHomeCameraFrame(f *codec.TextFrame) {
	homeCam.Lock()
	homeCam.frame, homeCam.at = f, time.Now()
	homeCam.Unlock()
	RequestRedraw()
}

// HomeCameraSlot is the size of the home screen's picture in cells, ok
// while it is drawn (within a second).
func HomeCameraSlot() (cols, rows int, ok bool) {
	homeCam.Lock()
	defer homeCam.Unlock()
	return homeCam.cols, homeCam.rows, !homeCam.drawn.IsZero() && time.Since(homeCam.drawn) < homeCamStale
}

// homeCamWantedLocked reports whether a column of the path was opened from
// an item with Camera.
func homeCamWantedLocked(level int) bool {
	for l := 0; l < level && l < len(home.stack); l++ {
		c := home.stack[l]
		if c.cur < len(c.items) && c.items[c.cur].Camera {
			return true
		}
	}
	return false
}

// homeCamPlace is the picture over the middle column (width cells of items,
// the chosen one cur): its size, and the screen's middle row moved so that
// the picture and the column, with their frames and a blank row between,
// stand centred between top and bottom; ok false: no room.
func homeCamPlace(items []HomeItem, cur, width, top, bottom int) (cols, rows, mid int, ok bool) {
	if len(items) == 0 {
		return 0, 0, 0, false
	}
	above := homeSlot(items, cur)
	below := homeSlot(items, len(items)-1) - above
	cols = width + 2*homePadCols()                     // the column's frame's inner width
	rows = (cols*homeCamH + homeCamW) / (2 * homeCamW) // a cell twice as tall as wide
	if most := bottom - top - 5 - above - below; rows > most {
		rows = most
		cols = rows * 2 * homeCamW / homeCamH
	}
	if rows < homeCamMinRows {
		return 0, 0, 0, false
	}
	// From the picture's frame's top (the first item's row, less the
	// column's frame, a blank row, the picture's frame and the picture) to
	// the column's frame's bottom.
	mid = (top+bottom)/2 + (above+rows+3-below)/2
	return cols, rows, mid, true
}

// writeHomeCam draws the picture, its bottom row 4 rows over first (the
// column's first item's), centred on the column (centre).
func writeHomeCam(out *strings.Builder, first, centre, cols, rows, screenCols int) {
	top := first - 3 - rows
	left := centre - cols/2 + home.shift
	if left-1 < 1 || left+cols > screenCols {
		return // sliding off the screen
	}
	homeCam.Lock()
	homeCam.cols, homeCam.rows, homeCam.drawn = cols, rows, time.Now()
	frame, at, start := homeCam.frame, homeCam.at, homeCam.start
	homeCam.Unlock()
	if start != nil {
		go start()
	}
	if !pixelMode {
		// The window frames its panes itself; here in lines, as a call's.
		h := newHUDCanvas()
		selfSeed, _, _ := api.FrameSeeds()
		self, _ := api.SelfColour(), api.PeerColour()
		hudBox(h, top-1, left-1, cols+2, rows+2, self, selfSeed, false, false)
		h.draw(outAt(out))
	}
	if frame != nil && !pixelMode && (frame.Cols != cols || frame.Rows != rows) {
		frame = nil // made for a size gone
	}
	writeChatPane(out, frame, at, localFrameType, lang.T(lang.NoSignal)+" CAM", time.Now(), top, left, slotSize{cols: cols, rows: rows})
}
