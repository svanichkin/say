package win

import (
	"image"
	"slices"
	"sync/atomic"
	"time"
	u16 "unicode/utf16"
	"unsafe"

	"github.com/svanichkin/say/clip"
	"github.com/svanichkin/say/desk/model"
	native "github.com/svanichkin/say/internal/surface"
	"github.com/svanichkin/say/keys"
)

var Surface = native.Driver{Draw: drawGrid, Mount: mountGrid, Hide: func(int) { Window(false) }, Release: releaseGrid, Paint: paintGrid, Show: raiseGrid, Tick: tickGrid}
var gridSeq atomic.Int64
var grid struct {
	native.Host
	gpu           gridGL
	child         hwnd
	bits          []byte
	width, height int
	high          rune
	// tick gives the glints' pictures on the window's thread; beating: its
	// timer (glintTimer) is on.
	tick    func(time.Time) (*image.RGBA, []image.Rectangle, bool, time.Duration)
	beating bool
}

const glintTimer = 1 // the Classic pane's timer for the glints
var (
	dragAccept = shell32.NewProc("DragAcceptFiles")
	dragQuery  = shell32.NewProc("DragQueryFileW")
	dragEnd    = shell32.NewProc("DragFinish")
	getKey     = user32.NewProc("GetKeyState")
)

func mountGrid(send func(native.Event)) int {
	id := int(gridSeq.Add(1))
	do(func() {
		if wnd.main == 0 {
			return
		}
		if !wnd.shown {
			takePlace()
		}
		grid.Host = native.Host{ID: id, Send: send}
		grid.child = create(0, "SayPane", "", wsChild|wsVisible, 0, 0, 0, 0, wnd.main)
		handlers[grid.child] = gridProc
		grid.gpu.open()
		grid.GPU = grid.gpu.gl != nil
		dialog = 0
		shown(false)
		for _, child := range []hwnd{wnd.bar, wnd.nav, wnd.foot, wnd.pane, split.w, wnd.tabs, joining.pane, talk.panel} {
			if child != 0 {
				call(pShowWindow, child, swHide)
			}
		}
		call(dragAccept, grid.child, 1)
		sizeGrid()
		frontGrid()
	})
	return id
}
func sizeGrid() {
	w, h := clientSize(wnd.main)
	if w > 0 && h > 0 {
		move(grid.child, 0, 0, w, h)
		grid.Layout(w, h, int(wnd.dpi))
	}
}
func frontGrid() {
	if call(pIsIconic, wnd.main) != 0 {
		call(pShowWindow, wnd.main, swRestore)
	}
	call(pShowWindow, wnd.main, swShow)
	call(pSetForegroundWindow, wnd.main)
	call(pSetFocus, grid.child)
}
func raiseGrid(id int) {
	do(func() {
		if grid.Active(id) {
			frontGrid()
		}
	})
}
func releaseGrid(id int) {
	do(func() {
		if !grid.Active(id) {
			return
		}
		tellPlace()
		grid.gpu.close()
		child := grid.child
		grid.Host = native.Host{}
		grid.child, grid.bits, grid.high = 0, nil, 0
		grid.tick, grid.beating = nil, false
		delete(handlers, child)
		forget(child)
		call(pDestroyWindow, child)
		dialog = wnd.main
		layout()
		callScreen()
	})
}
func paintGrid(id int, img *image.RGBA, dirty []image.Rectangle) {
	data, rects := native.Pack(img, dirty)
	w, h := img.Rect.Dx(), img.Rect.Dy()
	do(func() {
		if !grid.Active(id) {
			return
		}
		lay(data, rects, w, h)
		invalidate(grid.child)
		if !grid.beating && grid.tick != nil {
			beatGrid(time.Millisecond)
		}
		grid.Emit(native.Event{Kind: "painted"})
	})
}

// lay puts a picture packed (native.Pack) in the pane's: its parts over
// the one there, or all of it.
func lay(data []byte, rects []int, w, h int) {
	if len(rects) > 0 && grid.width == w && grid.height == h && grid.bits != nil {
		native.Apply(grid.bits, w, data, rects)
	} else if len(rects) == 0 && len(data) > 0 {
		grid.bits, grid.width, grid.height = data, w, h
	}
}

// tickGrid gives the pane's timer the glints' pictures (next): a picture
// painted starts it, next's 0 stops it.
func tickGrid(id int, next func(time.Time) (*image.RGBA, []image.Rectangle, bool, time.Duration)) {
	do(func() {
		if grid.Active(id) {
			grid.tick = next
		}
	})
}

// beatGrid sets the pane's timer for after (Windows' 10 ms at least).
func beatGrid(after time.Duration) {
	grid.beating = true
	call(pSetTimer, grid.child, glintTimer, uintptr(max(after, 10*time.Millisecond)/time.Millisecond), 0)
}

// glint lays the glints' parts over the pane's picture, on its timer.
func glint() {
	img, dirty, show, after := grid.tick(time.Now())
	if show && img != nil {
		data, rects := native.Pack(img, dirty)
		lay(data, rects, img.Rect.Dx(), img.Rect.Dy())
		invalidate(grid.child)
	}
	if after <= 0 {
		call(pKillTimer, grid.child, glintTimer)
		grid.beating = false
		return
	}
	beatGrid(after)
}
func gridProc(m uint32, wp, lp uintptr) (uintptr, bool) {
	switch m {
	case wmEraseBkgnd:
		return 1, true
	case wmTimer:
		if wp == glintTimer && grid.tick != nil {
			glint()
		}
	case wmPaint:
		var ps paintStruct
		dc := call(pBeginPaint, grid.child, ptr(&ps))
		if !grid.gpu.draw(dc) && len(grid.bits) > 0 {
			r := grid.Bounds()
			bi := bitmapInfoHeader{Width: int32(grid.width), Height: -int32(grid.height), Planes: 1, BitCount: 32}
			bi.Size = uint32(unsafe.Sizeof(bi))
			call(pStretchDIBits, dc, uintptr(r.Min.X), uintptr(r.Min.Y), uintptr(r.Dx()), uintptr(r.Dy()), 0, 0, uintptr(grid.width), uintptr(grid.height), ptr(&grid.bits[0]), ptr(&bi), 0, srcCopy)
		}
		call(pEndPaint, grid.child, ptr(&ps))
	case 0x200, 0x201:
		kind := "hover"
		if m == 0x201 {
			kind = "click"
			call(pSetFocus, grid.child)
		}
		grid.Mouse(kind, int(int16(loword(lp))), int(int16(hiword(lp))))
	case wmKeyDown:
		if wp >= 37 && wp <= 40 {
			grid.Emit(native.Event{Kind: "key", X: int([4]rune{keys.Left, keys.Up, keys.Right, keys.Down}[wp-37])})
		} else if call(getKey, 17)&0x8000 != 0 {
			switch wp {
			case 0xbb, 0x6b:
				grid.Emit(native.Event{Kind: "detail", X: 1})
			case 0xbd, 0x6d:
				grid.Emit(native.Event{Kind: "detail", X: -1})
			}
		}
	case wmChar, 0x302:
		ch := rune(wp)
		if m == 0x302 || ch == 22 {
			grid.Emit(native.Event{Kind: "paste", Text: clip.Read()})
			break
		}
		if ch == 3 {
			grid.Emit(native.Event{Kind: "quit"})
			break
		}
		if ch >= 0xd800 && ch <= 0xdbff {
			grid.high = ch
			break
		}
		if ch >= 0xdc00 && ch <= 0xdfff {
			ch = u16.DecodeRune(grid.high, ch)
		}
		grid.high = 0
		if ch == 8 {
			ch = 127
		}
		if ch >= 32 || ch == 13 || ch == keys.Esc || ch == keys.Tab {
			grid.Emit(native.Event{Kind: "key", X: int(ch)})
		}
	case 0x233: // WM_DROPFILES
		defer call(dragEnd, wp)
		n := call(dragQuery, wp, 0xffffffff, 0, 0)
		for i := uintptr(0); i < n; i++ {
			buf := make([]uint16, call(dragQuery, wp, i, 0, 0)+1)
			if l := call(dragQuery, wp, i, ptr(&buf[0]), uintptr(len(buf))); l > 0 {
				grid.Emit(native.Event{Kind: "paste", Text: string(u16.Decode(buf[:l]))})
			}
		}
	default:
		return 0, false
	}
	return 0, true
}

// Snapshot the field on its message thread before focus goes to Classic.
func Navigation() model.Navigation {
	result := make(chan model.Navigation, 1)
	do(func() {
		state := nav.way.Navigation()
		focus := call(pGetFocus)
		for _, r := range wnd.rows {
			if r.kind != model.RowField || focus != r.edit || r.it.Field == nil {
				continue
			}
			v := text(focus)
			var offset uint32
			send(focus, 0xb0, ptr(&offset), 0) // EM_GETSEL counts UTF-16 units
			units := u16.Encode([]rune(v))
			state = model.Navigation{Path: slices.Clone(r.line.Keys), Selected: r.it.Key, Editing: true, Text: v, Dirty: v != r.it.Field.Value, Cursor: len(u16.Decode(units[:min(len(units), int(offset))]))}
			break
		}
		result <- state
	})
	return <-result
}
func restoreEdit(nav model.Navigation) {
	redraw()
	for _, r := range wnd.rows {
		if r.kind == model.RowField && slices.Equal(r.line.Keys, nav.Path) && r.it.Key == nav.Selected {
			call(pSetFocus, r.edit)
			setText(r.edit, nav.Text)
			rs := []rune(nav.Text)
			at := uintptr(len(u16.Encode(rs[:max(0, min(len(rs), nav.Cursor))])))
			send(r.edit, emSetSel, at, at)
			return
		}
	}
}
