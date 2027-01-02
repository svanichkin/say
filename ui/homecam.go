package ui

import (
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/say/menus"
	"sync"
	"time"

	"github.com/svanichkin/say/hud"
	"github.com/svanichkin/saycore/codec"
)

// The home screen's camera: while a column opened from an item with Camera
// is open (ghost mode's Appearance, and the choices opened from it; Face
// shape), our
// picture stands over the middle column, as wide as its frame, in the
// shape people are shown in (homeCamShape), framed as our video is in a call (our accent, our seed);
// the columns move down so that both stand centred. Without frames yet, as
// a call's pane: the noise, then the test card. Who feeds it starts the
// camera when the picture is drawn and stops it when it no longer is.

var homeCam struct {
	sync.Mutex
	frame        *codec.TextFrame
	at           time.Time
	cols, rows   int
	drawn        time.Time // the picture last drawn
	start        func()
	watch        PreviewWatcher
	cancel, done chan struct{}
}

const (
	homeCamW, homeCamH = 352, 288 // the camera's shape (its frames are cut to it)
	homeCamStale       = time.Second
	homeCamMinRows     = 4
)

// SetHomeCamera is what starts our camera for the home screen's picture
// (done each time the picture is drawn: it starts the camera once).
func SetHomeCamera(start func()) {
	SetHomePreview(nil)
	homeCam.Lock()
	homeCam.start = start
	homeCam.Unlock()
}

// PreviewWatcher delivers frames only to the instance that requested them.
type PreviewWatcher func(cancel <-chan struct{}, deliver func(*codec.TextFrame))

// SetHomePreview installs a blocking watcher for the lifetime of each
// visible preview. The watcher releases its subscription before returning.
func SetHomePreview(watch PreviewWatcher) {
	homeCam.Lock()
	homeCam.start, homeCam.watch = nil, nil
	homeCam.Unlock()
	stopHomePreview()
	homeCam.Lock()
	homeCam.watch = watch
	homeCam.Unlock()
}

func startHomePreviewLocked() {
	watch := homeCam.watch
	if watch == nil || homeCam.done != nil || windowHidden.Load() {
		return
	}
	cancel, done := make(chan struct{}), make(chan struct{})
	homeCam.cancel, homeCam.done = cancel, done
	go func() {
		watch(cancel, func(f *codec.TextFrame) {
			homeCam.Lock()
			defer homeCam.Unlock()
			if homeCam.cancel != cancel {
				return
			}
			homeCam.frame, homeCam.at = f, time.Now()
			RequestRedraw()
		})
		homeCam.Lock()
		homeCam.cancel, homeCam.done = nil, nil
		homeCam.frame = nil
		close(done)
		homeCam.Unlock()
	}()
}

func stopHomePreview() {
	homeCam.Lock()
	done := homeCam.done
	if homeCam.cancel != nil {
		close(homeCam.cancel)
		homeCam.cancel = nil
	}
	homeCam.frame = nil
	homeCam.drawn = time.Time{}
	homeCam.Unlock()
	if done != nil {
		<-done
	}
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

// homeCamShape is the picture's width to its height and how round its
// corners are: the shape people are shown in; whole (a picture is taken from
// it), the camera's.
func homeCamShape(whole bool) (ratio float64, round int) {
	if whole {
		return float64(homeCamW) / homeCamH, 0
	}
	return look.FaceShape(float64(homeCamW)/homeCamH, 0)
}

// homeCamPlace is the picture over the middle column (width cells of items,
// the chosen one cur), ratio as wide as tall: its size in a place that is the
// same whatever the ratio (the column stays where it is as the shape is
// chosen), the rows left under it there, and the screen's middle row moved so that
// the place and the column, with their frames and a blank row between,
// stand centred between top and bottom; ok false: no room.
func (layout homeLayout) homeCamPlace(items []menus.Item, cur, width, top, bottom int, ratio float64) (cols, rows, under, mid int, ok bool) {
	if len(items) == 0 {
		return 0, 0, 0, 0, false
	}
	above := layout.homeSlot(items, cur)
	below := layout.homeSlot(items, len(items)-1) - above
	// Its place: a square as wide as the column's frame inside (a cell twice as
	// tall as wide), or as there is room for.
	place := min((width+2*homePadCols())/2, bottom-top-5-above-below)
	w, h := look.FaceIn(float64(place), ratio)
	cols, rows = int(2*w+0.5), int(h+0.5)
	if place < homeCamMinRows {
		return 0, 0, 0, 0, false
	}
	// From the picture's frame's top (the first item's row, less the
	// column's frame, a blank row, the picture's frame and the picture) to
	// the column's frame's bottom.
	mid = (top+bottom)/2 + (above+place+3-below)/2
	return cols, rows, (place - rows) / 2, mid, true
}

// Reserve the same space for the camera and the square pairing QR.
func (layout homeLayout) pairingPlace(items []menus.Item, width, top, bottom int) (cols, rows, qrWidth, first int, ok bool) {
	height := layout.homeSlot(items, len(items)-1) + 1
	available := bottom - top + 1 - height - 4 // outer edges and the gap between panes
	cols = min(width+2*homePadCols(), (2*available*homeCamW)/homeCamH)
	rows = (cols*homeCamH + homeCamW) / (2 * homeCamW)
	if rows < homeCamMinRows {
		// A short terminal may still fit the QR size hint. Keep the
		// controls in place, but don't start a zero-size camera preview.
		if pixelMode || layout.termQR.rows == 0 || layout.termQR.rows > available {
			return 0, 0, 0, 0, false
		}
		cols, rows = 0, 0
	}
	qrWidth = width
	if !pixelMode && layout.termQR.cols > 0 {
		qrWidth = layout.termQR.cols
	} else {
		for qrWidth > 1 && layout.span(invitePicture(""), qrWidth) > available {
			qrWidth -= 2
		}
	}
	reserved := max(rows, layout.span(invitePicture(""), qrWidth)+layout.termQR.lift)
	first = top + 1 + (available-reserved)/2 + reserved + inviteGap
	return cols, rows, qrWidth, first, true
}

// writeHomeCam draws the picture, its bottom row 4 rows over first (the
// column's first item's), centred on the column (centre).
func writeHomeCam(cv *canvas, first, centre, cols, rows, screenCols, round int, whole bool, now time.Time) {
	top := first - 3 - rows
	left := centre - cols/2 + cv.shift
	if left-1 < 1 || left+cols > screenCols {
		return // sliding off the screen
	}
	place := hud.Rect{Row: top, Col: left, Cols: cols, Rows: rows}
	homeCam.Lock()
	homeCam.cols, homeCam.rows, homeCam.drawn = cols, rows, now
	startHomePreviewLocked()
	frame, at, start := homeCam.frame, homeCam.at, homeCam.start
	homeCam.Unlock()
	if start != nil {
		go start()
	}
	switch {
	case pixelMode: // the window frames its panes itself
	case gfxHUD: // as an image, as a call's; drawn anew as its shape is chosen
		edge, shine := look.PictureEdge(), look.PictureShine()
		if whole {
			edge, shine = look.Edge{}, look.Shine{}
		}
		gfxCam.Panes = []hud.Pane{gfxPane(place, false, round, edge, shine)}
		hudVideoMask = gfxVideoMask(gfxCam, gfxGrid(cv.g.Cols, cv.g.Rows))
		defer func() { hudVideoMask = nil }()
	default: // in lines, as a call's
		h := newHUDCanvas()
		edge, shine := look.PictureEdge(), look.PictureShine()
		if whole {
			edge, shine = look.Edge{}, look.Shine{}
		}
		hudPane(h, place, false, round, edge, shine)
		h.draw(cv)
		hudVideoMask = h
		defer func() { hudVideoMask = nil }()
	}
	if frame != nil && !pixelMode && (frame.Cols != cols || frame.Rows != rows) {
		frame = nil // made for a size gone
	}
	writeVideo(cv, frame, at, localFrameType, lang.T(lang.NoSignal)+" CAM", now, place, round, whole)
}
