//go:build windows

package win

import (
	"github.com/svanichkin/say/desk/paint"
	"image"
	"math"
	"time"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/look"
)

// Say's first screen, as the Mac's (desk/apple/Join.swift): its node coming
// into the network (model.Join): the heading, a line for each step, a green
// check when done, a ring turning while waited for. It goes when the network
// is found, after a while without it, or at a click.
var joining struct {
	pane  hwnd
	on    bool
	seen  bool // shown once: asked no more after it is over
	begun time.Time
	now   model.Join
	rings []rect // where they turn
}

const joinTimer = 3 // the window's timer that asks for it

// startJoining has the screen asked for from the window's first showing on
// (the node may begin after it) until it has come and gone, or never came.
func startJoining() {
	if joining.pane != 0 {
		return
	}
	joining.begun = time.Now()
	joining.pane = create(0, "SayPane", "", wsChild, 0, 0, 0, 0, wnd.main)
	handlers[joining.pane] = joinProc
	call(pSetTimer, wnd.main, joinTimer, 1000/15, 0)
	askJoining()
}

func askJoining() {
	j, on := model.JoinShown()
	if _, there := model.JoinNow(); there {
		joining.seen = true // under the first start's steps, or shown
	} else if joining.seen || time.Since(joining.begun) > 30*time.Second {
		call(pKillTimer, wnd.main, joinTimer)
	}
	if on != joining.on {
		joining.on, joining.now = on, j
		placeJoining()
		callScreen()
		call(pInvalidateRect, joining.pane, 0, 1)
		return
	}
	if !on {
		return
	}
	if j.Head != joining.now.Head || len(j.Lines) != len(joining.now.Lines) {
		joining.now = j
		call(pInvalidateRect, joining.pane, 0, 1)
		return
	}
	for i, l := range j.Lines {
		if l != joining.now.Lines[i] {
			joining.now = j
			call(pInvalidateRect, joining.pane, 0, 1)
			return
		}
	}
	for _, r := range joining.rings {
		call(pInvalidateRect, joining.pane, ptr(&r), 0)
	}
}

func placeJoining() {
	if joining.pane != 0 {
		w, h := clientSize(wnd.main)
		move(joining.pane, 0, 0, w, h)
	}
}

func joinProc(m uint32, wp, _ uintptr) (uintptr, bool) {
	switch m {
	case wmEraseBkgnd:
		w, h := clientSize(joining.pane)
		surface(wp, joining.pane, rect{0, 0, int32(w), int32(h)})
		return 1, true
	case wmPaint:
		var ps paintStruct
		dc := call(pBeginPaint, joining.pane, ptr(&ps))
		drawJoining(dc)
		call(pEndPaint, joining.pane, ptr(&ps))
		return 0, true
	case wmPrintClient:
		drawJoining(wp)
		return 0, true
	case wmSize:
		call(pInvalidateRect, joining.pane, 0, 1)
		return 0, true
	case wmLButtonUp: // the menu at once
		model.JoinOver()
		askJoining()
		return 0, true
	}
	return 0, false
}

func drawJoining(dc uintptr) {
	w, h := clientSize(joining.pane)
	high, line, mark, gap := px(40, wnd.dpi), px(32, wnd.dpi), px(20, wnd.dpi), px(10, wnd.dpi)
	ls := joining.now.Lines
	y := (h - high - px(20, wnd.dpi) - line*len(ls)) / 2
	label(dc, rect{0, int32(y), int32(w), int32(y + high)}, fonts.head, theme.cText, joining.now.Head, dtCenter)
	y += high + px(20, wnd.dpi)
	across := 0
	for _, l := range ls {
		across = max(across, wide(l.Text, fonts.nav))
	}
	x := (w - across - mark - gap) / 2
	joining.rings = joining.rings[:0]
	for _, l := range ls {
		at := rect{int32(x), int32(y + (line-mark)/2), int32(x + mark), int32(y + (line+mark)/2)}
		ink := theme.cText
		if l.Done {
			done := colorOf(look.Green)
			if theme.contrast {
				done = theme.cText
			}
			label(dc, at, fonts.icon, done, "\uE73E", dtCenter) // CheckMark
		} else {
			ink = theme.cGrey
			drawRing(dc, at)
			joining.rings = append(joining.rings, at)
		}
		label(dc, rect{at.Right + int32(gap), int32(y), int32(w), int32(y + line)}, fonts.nav, ink, l.Text, dtLeft)
		y += line
	}
}

// drawRing draws the ring of something waited for, as it turns now.
func drawRing(dc uintptr, at rect) {
	side := int(at.Right - at.Left)
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	behind := groundAt(joining.pane)
	for y := range side {
		for x := range side {
			img.SetRGBA(x, y, behind(int(at.Left)+x, int(at.Top)+y))
		}
	}
	const dots = 8
	mid, r := float64(side)/2, float64(side)*0.09
	turn := time.Now().UnixMilli() / 110 % dots
	for k := range dots {
		sin, cos := math.Sincos(2 * math.Pi * float64(k) / dots)
		age := (int64(k) - turn + dots) % dots // the last is the one just lit
		paint.Disc(img, mid+sin*(mid-r-0.5), mid-cos*(mid-r-0.5), r, inked(theme.cPage, accent(), 0.2+0.8*float64(age)/(dots-1)))
	}
	drawImage(dc, img, int(at.Left), int(at.Top))
}
