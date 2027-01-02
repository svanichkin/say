//go:build windows

package win

import (
	"unsafe"

	"github.com/svanichkin/say/desk/model"
)

// The chat's card, as the Mac's (ChatCard): what was said as bubbles, ours at
// the right on the accent's colour, the peer's at the left on grey; under
// them a file, the line to type in, send.

var chat struct {
	top, tall int // scrolled down by; as high as it is
	sheet     canvas
	acts      []chatAct // a file's line's acts as last laid out (y from the top of all)
}

// chatAct is an act of a file's line: where it is, its line's side, its key.
type chatAct struct {
	r     rect
	local bool
	key   string
}

// chatSaid shows the lines said, the last at the bottom as one comes.
func chatSaid(ls []model.Line) {
	if model.SameLines(ls, talk.said) {
		return
	}
	talk.said = ls
	chatTo(1 << 30)
}

// chatTo scrolls the chat to top (as far as it goes).
func chatTo(top int) {
	w, h := clientSize(talk.chat)
	if w <= 0 || h <= 0 {
		return
	}
	chat.tall = drawBubbles(nil, w, 0)
	chat.top = scrollBar(talk.chat, top, h, chat.tall)
	if now, _ := clientSize(talk.chat); now != w { // the bar came or went: the lines are broken anew
		chat.tall = drawBubbles(nil, now, 0)
		chat.top = scrollBar(talk.chat, top, h, chat.tall)
	}
	invalidate(talk.chat)
}

// drawBubbles draws the lines on s (nil: none drawn), w wide, scrolled down
// by top; how high they are together.
func drawBubbles(s *canvas, w, top int) int {
	in, over, gap, free := px(12, wnd.dpi), px(8, wnd.dpi), px(6, wnd.dpi), px(48, wnd.dpi)
	dc := call(pCreateCompatibleDC, 0)
	old := call(pSelectObject, dc, fonts.nav)
	y := 0
	chat.acts = chat.acts[:0]
	for _, l := range talk.said {
		t := utf16(l.Text)
		r := rect{Right: int32(max(1, w-free-2*in))}
		call(pDrawText, dc, uintptr(unsafe.Pointer(t)), ^uintptr(0), ptr(&r), dtCalcRect|dtWordBreak|dtNoPrefix|dtEditControl)
		bw, bh := min(int(r.Right)+2*in, w-free), int(r.Bottom)+2*over
		if s != nil && y+bh > top && y < top+s.h {
			x, fill, ink := 0, theme.cSelected, theme.cText
			if l.Local {
				x, fill = w-bw, accent()
				ink = contrasting(fill)
			}
			s.pill(x, y-top, bw, bh, px(18, wnd.dpi), fill, 1)
			box := rect{int32(x + in), int32(y - top + over), int32(x + bw - in), int32(y - top + bh)}
			call(pSelectObject, s.dc, fonts.nav)
			call(pSetBkMode, s.dc, transparent)
			call(pSetTextColor, s.dc, uintptr(ink))
			call(pDrawText, s.dc, uintptr(unsafe.Pointer(t)), ^uintptr(0), ptr(&box), dtWordBreak|dtNoPrefix|dtEditControl)
		}
		y += bh + gap
		if len(l.Acts) > 0 { // a file's: a pill each under it, on its side (take it the accent's, the rest red)
			ah := px(30, wnd.dpi)
			widths, all := make([]int, len(l.Acts)), 0
			for k, a := range l.Acts {
				at := utf16(a.Text)
				r := rect{Right: 1 << 20}
				call(pDrawText, dc, uintptr(unsafe.Pointer(at)), ^uintptr(0), ptr(&r), dtCalcRect|dtSingleLine|dtNoPrefix)
				widths[k] = int(r.Right) + 2*in
				all += widths[k] + gap
			}
			x := 0
			if l.Local {
				x = w - (all - gap)
			}
			for k, a := range l.Acts {
				box := rect{int32(x), int32(y), int32(x + widths[k]), int32(y + ah)}
				chat.acts = append(chat.acts, chatAct{r: box, local: l.Local, key: a.Key})
				if s != nil && y+ah > top && y < top+s.h {
					fill, ink := theme.cSelected, theme.cDanger
					if a.Key == model.FileAccept || a.Key == model.FileResume {
						fill = accent()
						ink = contrasting(fill)
					}
					s.pill(x, y-top, widths[k], ah, ah/2, fill, 1)
					tb := rect{int32(x), int32(y - top), int32(x + widths[k]), int32(y - top + ah)}
					call(pSelectObject, s.dc, fonts.nav)
					call(pSetBkMode, s.dc, transparent)
					call(pSetTextColor, s.dc, uintptr(ink))
					at := utf16(a.Text)
					call(pDrawText, s.dc, uintptr(unsafe.Pointer(at)), ^uintptr(0), ptr(&tb), dtCenter|dtVCenter|dtSingleLine|dtNoPrefix)
				}
				x += widths[k] + gap
			}
			y += ah + gap
		}
	}
	call(pSelectObject, dc, old)
	call(pDeleteDC, dc)
	return max(0, y-gap)
}

func drawChat(dc uintptr) {
	w, h := clientSize(talk.chat)
	if w <= 0 || h <= 0 || !chat.sheet.sized(w, h) {
		return
	}
	call(pFillRect, chat.sheet.dc, ptr(&rect{0, 0, int32(w), int32(h)}), brushOf(theme.cCard))
	drawBubbles(&chat.sheet, w, chat.top)
	chat.sheet.show(dc, 0, 0)
}

func chatProc(m uint32, wp, lp uintptr) (uintptr, bool) {
	var h int
	switch m {
	case wmPaint:
		var ps paintStruct
		dc := call(pBeginPaint, talk.chat, ptr(&ps))
		drawChat(dc)
		call(pEndPaint, talk.chat, ptr(&ps))
		return 0, true
	case wmPrintClient:
		drawChat(wp)
		return 0, true
	case wmEraseBkgnd:
		return 1, true
	case wmSize:
		if at := chat.top; chat.tall > 0 {
			_, h = clientSize(talk.chat)
			chatTo(b2i(at+h >= chat.tall, 1<<30, at))
		}
		return 0, true
	case wmVScroll:
		_, h = clientSize(talk.chat)
		chatTo(barTo(wp, chat.top, h, chat.tall))
		return 0, true
	case wmMouseWheel:
		chatTo(wheelTo(wp, chat.top))
		return 0, true
	case wmLButtonUp: // a file's act: taken, declined, stopped
		x, y := int32(int16(loword(lp))), int32(int16(hiword(lp)))+int32(chat.top)
		for _, a := range chat.acts {
			if x >= a.r.Left && x < a.r.Right && y >= a.r.Top && y < a.r.Bottom {
				local, key := a.local, a.key
				go talk.c.FileAct(local, key)
				return 0, true
			}
		}
	}
	return 0, false
}

// chatCard draws the card under the chat's controls, the capsule of its line.
func chatCard(dc uintptr) {
	rounded(dc, talk.card, px(cardRound, wnd.dpi), theme.cCard, theme.cLine)
	r := placed[talk.line]
	x, y := int32(px(16, wnd.dpi)), int32(px(8, wnd.dpi))
	box := rect{r.Left - x, r.Top - y, r.Left + r.Right + x, r.Top + r.Bottom + y}
	line := theme.cLine
	if call(pGetFocus) == talk.line {
		line = accent()
	}
	rounded(dc, box, int(box.Bottom-box.Top)/2, theme.cInput, line)
}
