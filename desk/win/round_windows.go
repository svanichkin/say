//go:build windows

package win

import (
	"github.com/svanichkin/say/desk/paint"
	"github.com/svanichkin/say/menus"
	"image"
	"image/color"
	"math"
	"time"
	"unsafe"
)

// The round buttons of a call, as the Mac's (desk/apple: RoundButton): a
// disc with Windows' icon in it, what it does in Windows' tooltip.

type roundLook int

const (
	roundPlain roundLook = iota
	roundOff             // a switch off: its icon red, struck through
	roundLit             // a switch on that is rarely on (ghost mode): the colours reversed
	roundEnd
	roundAccept
	roundSend // a message's, on the accent's colour
)

// Windows' icons in them.
const (
	signVoice   = "\uE717" // Phone
	signVideo   = "\uE714" // Video
	signInfo    = "\uE946" // Info
	signSend    = "\uE74A" // Up
	signCopy    = "\uE8C8" // Copy
	signDone    = "\uE73E" // CheckMark
	signMore    = "\uE712" // More: a menu of what it does
	signFolder  = "\uE838" // FolderOpen
	signPicture = "\uE8B9" // Picture
	signPerson  = "\uE77B" // Contact
	signAttach  = "\uE723" // Attach
	signGhost   = "\uEA18" // Shield
	signHangUp  = "\uE778" // HangUp
	signClose   = "\uE711" // Cancel
)

// roundSize is such a button's on the menu's pages, rows of them: 96 dpi.
const roundSize = 56

// ghostLook is ghost mode's switch.
func ghostLook(on bool) roundLook {
	if on {
		return roundLit
	}
	return roundPlain
}

// roundButton draws a round button, as large as the control and in its middle.
func roundButton(d *drawItem, sign string, look roundLook) {
	w, h := int(d.Rc.Right-d.Rc.Left), int(d.Rc.Bottom-d.Rc.Top)
	if w <= 0 || h <= 0 {
		return
	}
	fill, rim, ink := theme.cCard, shade(theme.cCard, theme.cText, 0.22), theme.cText
	off := d.State&odsDisabled != 0
	over := d.Ctl == hovered && !off
	if over {
		fill = theme.cPressed
	}
	switch look {
	case roundOff:
		ink = theme.cDanger
	case roundLit:
		fill = theme.cText
		ink = contrasting(fill)
		rim = fill
	case roundEnd, roundAccept:
		if theme.contrast {
			break
		}
		fill = 0x241ad4
		if look == roundAccept {
			fill = 0x3d7d05
		}
		ink, rim = cWhite, fill
	case roundSend:
		if off {
			break
		}
		fill = accent()
		ink, rim = contrasting(fill), fill
	}
	if off { // seen all the same, as the Mac's
		ink = shade(theme.cCard, theme.cText, 0.62)
	}
	if d.State&odsFocus != 0 && d.State&odsNoFocusRect == 0 || over && theme.contrast {
		rim = accent()
	}
	size := float64(min(w, h))
	r := size/2 - 0.5
	if d.State&odsSelected != 0 {
		r *= 0.95
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	behind := groundAt(d.Ctl)
	glass := (look == roundPlain || look == roundOff) && !theme.contrast && viewUnder(d.Ctl) >= 0
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, behind(x, y))
		}
	}
	line := float64(max(1, px(1, wnd.dpi)))
	if rim == accent() {
		line *= 2
	}
	cx, cy := float64(w)/2, float64(h)/2
	paint.Disc(img, cx, cy, r, inked(rim, 0, 0))
	paint.Disc(img, cx, cy, r-line, inked(fill, 0, 0))
	if glass { // over a video: some of it shows through
		for y := range h {
			for x := range w {
				over, under := img.RGBAAt(x, y), behind(x, y)
				mix := func(a, b uint8) uint8 { return uint8((int(a)*4 + int(b)) / 5) }
				img.SetRGBA(x, y, color.RGBA{mix(over.R, under.R), mix(over.G, under.G), mix(over.B, under.B), 255})
			}
		}
	}
	drawImage(d.DC, img, int(d.Rc.Left), int(d.Rc.Top))
	font := fonts.icon
	if min(w, h) >= px(50, wnd.dpi) {
		font = fonts.sign
	}
	label(d.DC, d.Rc, font, ink, sign, dtCenter)
	if look == roundOff { // struck through, a gap beside the stroke
		a := int32(size * 0.19)
		x, y := (d.Rc.Left+d.Rc.Right)/2, (d.Rc.Top+d.Rc.Bottom)/2
		stroke(d.DC, x-a, y-a, x+a, y+a, px(5, wnd.dpi), fill)
		stroke(d.DC, x-a, y-a, x+a, y+a, px(2, wnd.dpi), ink)
	}
}

// shade is colour a with part of b in it; high contrast keeps Windows' own.
func shade(a, b uint32, part float64) uint32 {
	if theme.contrast {
		if part < 0.5 {
			return theme.cLine
		}
		return theme.cOff
	}
	c := inked(a, b, part)
	return uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16
}

func stroke(dc uintptr, x0, y0, x1, y1 int32, width int, c uint32) {
	pen := call(pCreatePen, psSolid, uintptr(width), uintptr(c))
	old := call(pSelectObject, dc, pen)
	call(pMoveToEx, dc, uintptr(x0), uintptr(y0), 0)
	call(pLineTo, dc, uintptr(x1), uintptr(y1))
	call(pSelectObject, dc, old)
	call(pDeleteObject, pen)
}

// placeRound lays a row of round buttons out from y, each in the middle of
// its equal share of the width, as the Mac's; where it ends.
func placeRound(x, y, inner int, buttons []hwnd) int {
	if len(buttons) == 0 {
		return y
	}
	size := px(roundSize, wnd.dpi)
	share := inner / len(buttons)
	for i, b := range buttons {
		move(b, x+i*share+(share-size)/2, y, size, size)
	}
	return y + size
}

// drawRound draws row r's round button.
func drawRound(d *drawItem, r *row) {
	switch {
	case r.it.Icon == "video":
		roundButton(d, signVideo, roundPlain)
	case r.it.Icon == "phone":
		roundButton(d, signVoice, roundPlain)
	default:
		roundButton(d, signGhost, ghostLook(r.it.State == "on"))
	}
}

// Windows' tooltips, by the control each is of.
var tips = map[hwnd]string{}
var tipWindow hwnd

type toolInfo struct {
	size, flags uint32
	parent      hwnd
	id          uintptr
	rc          rect
	inst        uintptr
	text        *uint16
	param       uintptr
	reserved    uintptr
}

// tip names control w: s in Windows' tooltip over it, and to a screen reader.
func tip(w hwnd, s string) {
	const (
		ttsAlwaysTip, ttsNoPrefix = 1, 2
		ttfIDIsHwnd, ttfSubclass  = 1, 0x10
		ttmAddTool, ttmUpdateText = wmUser + 50, wmUser + 57
		wsPopup                   = 0x80000000
		wsExTopmost               = 8
	)
	was, had := tips[w]
	if was == s && had {
		return
	}
	if tipWindow == 0 {
		tipWindow = create(wsExTopmost, "tooltips_class32", "", wsPopup|ttsAlwaysTip|ttsNoPrefix, 0, 0, 0, 0, wnd.main)
	}
	setText(w, s)
	t := toolInfo{flags: ttfIDIsHwnd | ttfSubclass, parent: wnd.main, id: w, text: utf16(s)}
	t.size = uint32(unsafe.Sizeof(t))
	m := uintptr(ttmAddTool)
	if had {
		m = ttmUpdateText
	}
	send(tipWindow, uint32(m), 0, ptr(&t))
	tips[w] = s
}

// untip: control w is destroyed.
func untip(w hwnd) {
	if _, had := tips[w]; !had {
		return
	}
	t := toolInfo{parent: wnd.main, id: w}
	t.size = uint32(unsafe.Sizeof(t))
	send(tipWindow, wmUser+51, 0, ptr(&t)) // TTM_DELTOOL
	delete(tips, w)
}

// furtherSign is the sign of the button at a row's end opening its column:
// i where the column tells about what the row does (a call in the history:
// its contact), else ….
func furtherSign(it menus.Item) string {
	if it.About {
		return signInfo
	}
	return signMore
}

// turnTimer is the pane's timer while a button on it turns.
const turnTimer = 8

// turning draws the waiting ring in the middle of a button on a card.
func turning(d *drawItem) {
	size := px(18, wnd.dpi)
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	page := inked(theme.cCard, 0, 0)
	for i := 0; i < len(img.Pix); i += 4 {
		copy(img.Pix[i:], []byte{page.R, page.G, page.B, 255})
	}
	ring(img, float64(size), theme.cCard, theme.cText)
	drawImage(d.DC, img, (int(d.Rc.Left+d.Rc.Right)-size)/2, (int(d.Rc.Top+d.Rc.Bottom)-size)/2)
}

// ring draws Windows' waiting sign in img's middle, size across: dots, one
// after another the brightest (ink), the others nearer to page.
func ring(img *image.RGBA, size float64, page, ink uint32) {
	const dots = 8
	now := int(time.Now().UnixMilli() / (1000 / 12) % dots)
	x, y, dot := float64(img.Rect.Dx())/2, float64(img.Rect.Dy())/2, size/12
	for k := range dots {
		sin, cos := math.Sincos(2 * math.Pi * float64(k) / dots)
		part := 1 - 0.8*float64((now-k+dots)%dots)/(dots-1) // the last the faintest
		paint.Disc(img, x+cos*(size/2-1.5*dot), y+sin*(size/2-1.5*dot), dot, inked(page, ink, part))
	}
}
