//go:build windows

package win

import (
	"fmt"
	"github.com/svanichkin/say/look"
	"image"
	"strings"
	"sync"
	"unsafe"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/saycore/api"
)

// A call in Say's window, in place of the menu (the same screens as a
// Mac's in the system look, of Windows' controls):
//   - dialled: who, where the call is (model.Dial), the button that ends it;
//   - coming in: who calls, Accept, Accept in ghost mode, Decline (the ring
//     is Say's own), Windows' notification beside it when the window is not
//     in front;
//   - talking: the two views laid out as every call's (model.LayoutCall: side
//     by side, the chat across both under them), each with its caption, our
//     switches (microphone, camera, ghost mode) and the peer's (sound, video)
//     as Windows' toggle buttons, the end of the call; the chat: what was
//     said, the line, send, a file.

var talk struct {
	c      *model.Call
	on     bool // a call is on
	dial   bool // a call is being dialled
	ring   *ringing
	panel  hwnd
	views  [2]hwnd // ours, the peer's
	caps   [2]hwnd
	keys   [5]hwnd // mic, camera, ghost | sound, video
	end    hwnd
	chat   hwnd
	line   hwnd
	send   hwnd
	attach hwnd
	face   hwnd   // the dialled or ringing call: their face (the Mac's Portrait)
	faced  string // whose face it shows, in which shape
	faceH  int    // its height
	head   hwnd   // who
	about  hwnd   // and where it is
	choose [3]hwnd
	said   int // the chat's lines shown
}

type ringing struct {
	who, host         string
	peerGhost         bool
	answered          bool
	head              string
	accept, ghost, no string
}

// The call's controls' ids.
const (
	idEnd = 200 + iota
	idSend
	idAttach
	idLine
	idAccept
	idGhost
	idDecline
	idKey // + the switch
)

var switches = [5]string{api.CallMic, api.CallCamera, api.CallGhost, api.CallSound, api.CallVideo}

// Windows' icons for them.
var switchGlyphs = [5]string{"", "", "", "", ""}

// frames are the views' last pictures (BGRA, top down), by view.
var frames struct {
	sync.Mutex
	w, h [2]int
	px   [2][]byte
}

// video is the call's frames, to the window.
type video struct{}

func (video) Frame(w, h int, rgba []byte) { keep(1, w, h, rgba) }
func (video) Self(w, h int, rgba []byte)  { keep(0, w, h, rgba) }
func (video) Gone(peer bool) {
	i := 0
	if peer {
		i = 1
	}
	frames.Lock()
	frames.px[i] = nil
	frames.Unlock()
	do(func() { invalidate(talk.views[i]) })
}

func keep(i, w, h int, rgba []byte) {
	if len(rgba) < w*h*4 {
		return
	}
	frames.Lock()
	if len(frames.px[i]) != w*h*4 {
		frames.px[i] = make([]byte, w*h*4)
	}
	px := frames.px[i]
	for k := 0; k < w*h*4; k += 4 {
		px[k], px[k+1], px[k+2], px[k+3] = rgba[k+2], rgba[k+1], rgba[k], 0xff
	}
	frames.w[i], frames.h[i] = w, h
	frames.Unlock()
	do(func() { invalidate(talk.views[i]) })
}

func invalidate(w hwnd) {
	if w != 0 {
		call(pInvalidateRect, w, 0, 0)
	}
}

// Dialling: a call is being dialled: shown in the window until it is on or
// over.
func Dialling() {
	do(func() {
		talk.dial = true
		callScreen()
		call(pSetTimer, talk.panel, 1, 300, 0) // where it is: asked now and then
	})
	Window(true)
}

// Call: a call began, or is over.
func Call(on bool) {
	do(func() {
		talk.on, talk.dial = on, false
		if !on {
			frames.Lock()
			frames.px = [2][]byte{}
			frames.Unlock()
		}
		callScreen()
	})
}

// Ringing: a call from who at host rings: its answers in the window, in
// front, and Windows' notification beside it.
func Ringing(who, host string, peerGhost, _ bool) {
	r := &ringing{who: who, host: host, peerGhost: peerGhost, head: lang.T(lang.IncomingCall),
		accept: lang.T(lang.AnswerPlain), ghost: lang.T(lang.AnswerGhost), no: lang.T(lang.Decline)}
	if peerGhost {
		r.head, r.ghost = lang.T(lang.IncomingGhost), lang.T(lang.AnswerGhostToo)
	}
	do(func() {
		talk.ring = r
		callScreen()
		notify(r.head, strings.TrimSpace(who+"\n"+host))
	})
	Window(true)
}

// RingingOver: answered, declined, or the caller gone.
func RingingOver() {
	do(func() {
		talk.ring = nil
		callScreen()
	})
}

// answer gives the choice to the call ringing, once (a second would answer
// the next call: api.Answer's, given early).
func answer(yes, ghost bool) {
	r := talk.ring
	if r == nil || r.answered {
		return
	}
	r.answered = true
	go api.Answer(yes, ghost)
}

// callScreen shows the call's screen in the window, or the menu again.
func callScreen() {
	if wnd.main == 0 {
		return
	}
	busy := talk.on || talk.dial || talk.ring != nil
	if busy && talk.panel == 0 {
		makeCall()
	}
	if talk.panel == 0 {
		return
	}
	show := func(w hwnd, on bool) { call(pShowWindow, w, uintptr(b2i(on, swShow, swHide))) }
	show(wnd.nav, !busy)
	show(wnd.pane, !busy)
	show(talk.panel, busy)
	if !busy {
		call(pKillTimer, talk.panel, 1)
		call(pKillTimer, talk.panel, snowTimer)
		wnd.shape = ""
		redraw()
		return
	}
	talking := talk.on && talk.ring == nil
	if talking {
		call(pSetTimer, talk.panel, snowTimer, 1000/snowRate, 0)
	} else {
		call(pKillTimer, talk.panel, snowTimer)
	}
	for _, w := range append(append(append([]hwnd{}, talk.views[:]...), talk.caps[:]...), talk.chat, talk.line, talk.send, talk.attach) {
		show(w, talking)
	}
	for _, w := range talk.keys {
		show(w, talking)
	}
	show(talk.end, talk.ring == nil)
	show(talk.face, !talking)
	show(talk.head, !talking)
	show(talk.about, !talking)
	for _, w := range talk.choose {
		show(w, talk.ring != nil)
	}
	fillCall()
	placeCall()
}

func makeCall() {
	if talk.c == nil {
		talk.c = model.NewCall()
		talk.c.Changed = func() { do(fillCall) }
	}
	talk.panel = create(wsExControlParent, "SayPane", "", wsChild|wsClipChildren, 0, 0, 0, 0, wnd.main)
	handlers[talk.panel] = callProc
	for i := range talk.views {
		talk.views[i] = create(0, "SayPane", "", wsChild|wsVisible, 0, 0, 0, 0, talk.panel)
		i := i
		handlers[talk.views[i]] = func(m uint32, wp, lp uintptr) (uintptr, bool) {
			if m == wmPaint {
				paintView(talk.views[i], i)
				return 0, true
			}
			if m == wmEraseBkgnd {
				return 1, true
			}
			return 0, false
		}
		talk.caps[i] = control(talk.panel, "STATIC", "", ssCenter|ssNoPrefix, 0)
	}
	for i := range talk.keys {
		talk.keys[i] = control(talk.panel, "BUTTON", switchGlyphs[i], bsCheckBox|bsPushLike|wsTabStop, idKey+i)
		send(talk.keys[i], wmSetFont, fonts.icon, 1)
	}
	talk.end = control(talk.panel, "BUTTON", "", bsPushButton|wsTabStop, idEnd)
	send(talk.end, wmSetFont, fonts.icon, 1)
	talk.chat = create(wsExClientEdge, "EDIT", "", wsChild|wsVScroll|esMultiline|esReadOnly|esAutoVScroll, 0, 0, 0, 0, talk.panel)
	send(talk.chat, wmSetFont, fonts.text, 1)
	talk.line = create(wsExClientEdge, "EDIT", "", wsChild|wsTabStop|esAutoHScroll, 0, 0, 0, 0, talk.panel)
	setID(talk.line, idLine)
	send(talk.line, wmSetFont, fonts.text, 1)
	talk.send = control(talk.panel, "BUTTON", "", bsPushButton|wsTabStop, idSend)
	send(talk.send, wmSetFont, fonts.icon, 1)
	talk.attach = control(talk.panel, "BUTTON", "", bsPushButton|wsTabStop, idAttach)
	send(talk.attach, wmSetFont, fonts.icon, 1)
	talk.face = control(talk.panel, "STATIC", "", ssBitmap|ssCenterImage, 0)
	talk.head = control(talk.panel, "STATIC", "", ssCenter|ssNoPrefix|ssEndEllipsis, 0)
	send(talk.head, wmSetFont, fonts.head, 1)
	talk.about = control(talk.panel, "STATIC", "", ssCenter|ssNoPrefix, 0)
	for i, id := range []int{idDecline, idGhost, idAccept} {
		talk.choose[i] = control(talk.panel, "BUTTON", "", bsPushButton|wsTabStop, id)
	}
}

// fillCall puts the call as it is now into the controls.
func fillCall() {
	if talk.panel == 0 {
		return
	}
	switch {
	case talk.ring != nil:
		r := talk.ring
		setFace(api.PortraitOf(r.host))
		setText(talk.head, firstNonEmpty(r.who, r.host))
		setText(talk.about, r.head+"\n"+r.host)
		setText(talk.choose[0], r.no)
		setText(talk.choose[1], r.ghost)
		setText(talk.choose[2], r.accept)
		setText(wnd.main, firstNonEmpty(r.who, r.host))
	case talk.dial:
		d, ok := talk.c.Dialing()
		if !ok {
			return
		}
		who := talk.c.Peer()
		setFace(who.Avatar)
		setText(talk.head, firstNonEmpty(who.Name, d.Target))
		setText(talk.about, strings.TrimSpace(d.Head+"\n"+d.Detail))
		setText(wnd.main, firstNonEmpty(who.Name, d.Target, "Say"))
	case talk.on:
		who := talk.c.Peer()
		setText(wnd.main, firstNonEmpty(who.Name, who.Host, "Say"))
		for i := range talk.caps {
			c := talk.c.Caption(i == 1)
			setText(talk.caps[i], c.Line)
		}
		for i, k := range switches {
			send(talk.keys[i], bmSetCheck, b2u(talk.c.On(k)), 0)
		}
		lines := talk.c.Messages()
		if len(lines) != talk.said {
			var b strings.Builder
			for _, l := range lines {
				if l.Local {
					b.WriteString("› ")
				} else {
					b.WriteString("‹ ")
				}
				b.WriteString(strings.ReplaceAll(l.Text, "\n", "\r\n  "))
				b.WriteString("\r\n")
			}
			setText(talk.chat, b.String())
			send(talk.chat, emLineScroll, 0, uintptr(len(lines)*4)) // the last at the bottom
			talk.said = len(lines)
		}
		in, can := talk.c.Input()
		if call(pGetFocus) != talk.line && text(talk.line) != in {
			setText(talk.line, in)
		}
		send(talk.line, emSetCue, 1, uintptr(unsafe.Pointer(utf16(talk.c.Placeholder()))))
		enable(talk.send, can)
		enable(talk.attach, can)
	}
}

// placeCall lays the call's screen out in the window.
func placeCall() {
	w, h := clientSize(wnd.main)
	move(talk.panel, 0, 0, w, h)
	pad, gap := px(16, wnd.dpi), px(12, wnd.dpi)
	big := px(56, wnd.dpi)
	if !talk.on || talk.ring != nil {
		fy := max(pad, h/3-talk.faceH-px(16, wnd.dpi))
		move(talk.face, pad, fy, w-2*pad, talk.faceH)
		move(talk.head, pad, h/3, w-2*pad, px(44, wnd.dpi))
		move(talk.about, pad, h/3+px(52, wnd.dpi), w-2*pad, px(48, wnd.dpi))
		y := h - pad - big - px(24, wnd.dpi)
		if talk.ring != nil {
			bw := px(180, wnd.dpi)
			x := (w - 3*bw - 2*gap) / 2
			for _, b := range talk.choose {
				move(b, x, y, bw, big)
				x += bw + gap
			}
		} else {
			move(talk.end, (w-big)/2, y, big, big)
		}
		return
	}
	keysH := px(40, wnd.dpi)
	capH := px(20, wnd.dpi)
	l := model.LayoutCall(w-2*pad, h-2*pad-keysH-capH-gap, px(160, wnd.dpi), gap, true)
	for i := 0; i < 2; i++ {
		r := l.Panes[i]
		move(talk.views[i], pad+r.X, pad+r.Y, r.W, r.H)
		move(talk.caps[i], pad+r.X, pad+r.Y+r.H+px(2, wnd.dpi), r.W, capH)
	}
	// Our switches under our view, the peer's under theirs, the end in the middle.
	kw := px(48, wnd.dpi)
	ky := pad + l.Panes[0].Y + l.Panes[0].H + capH + px(6, wnd.dpi)
	for i := 0; i < 3; i++ {
		move(talk.keys[i], pad+l.Panes[0].X+i*(kw+gap/2), ky, kw, keysH)
	}
	for i := 3; i < 5; i++ {
		move(talk.keys[i], pad+l.Panes[1].X+l.Panes[1].W-(5-i)*(kw+gap/2), ky, kw, keysH)
	}
	move(talk.end, (w-kw)/2, ky, kw, keysH)
	c := l.Panes[2]
	cy := ky + keysH + gap
	lineH := px(32, wnd.dpi)
	ch := max(px(60, wnd.dpi), pad+c.Y+c.H+keysH+capH-cy-lineH-gap)
	move(talk.chat, pad+c.X, cy, c.W, ch)
	bw := px(40, wnd.dpi)
	move(talk.attach, pad+c.X, cy+ch+gap/2, bw, lineH)
	move(talk.line, pad+c.X+bw+gap/2, cy+ch+gap/2, c.W-2*bw-gap, lineH)
	move(talk.send, pad+c.X+c.W-bw, cy+ch+gap/2, bw, lineH)
}

func callProc(m uint32, wp, lp uintptr) (uintptr, bool) {
	switch m {
	case wmSize:
		placeCall()
		return 0, true
	case wmTimer: // the call being dialled: where it is; over: the menu
		if wp == snowTimer { // a view with no video: its snow moves
			frames.Lock()
			for i, p := range frames.px {
				if p == nil {
					invalidate(talk.views[i])
				}
			}
			frames.Unlock()
			return 0, true
		}
		if talk.dial {
			if _, ok := talk.c.Dialing(); !ok && !talk.on {
				talk.dial = false
				callScreen()
				return 0, true
			}
			fillCall()
		}
		return 0, true
	case wmCommand:
		id, code := int(loword(wp)), int(hiword(wp))
		switch {
		case id == idEnd:
			go talk.c.HangUp()
		case id == idAccept:
			answer(true, false)
		case id == idGhost:
			answer(true, true)
		case id == idDecline:
			answer(false, false)
		case id == idSend, id == idOK && call(pGetFocus) == talk.line:
			talk.c.SetInput(text(talk.line))
			talk.c.Send()
			setText(talk.line, "")
		case id == idAttach:
			ChooseFile("", func(path string) { talk.c.SendFile(path) })
		case id == idLine && code == enChange:
			talk.c.SetInput(text(talk.line))
		case id >= idKey && id < idKey+len(switches):
			talk.c.Turn(switches[id-idKey])
			fillCall()
		}
		return 0, true
	case wmCtlColorStat, wmCtlColorBtn: // on the page's grey, as the menu's
		call(pSetBkMode, wp, transparent)
		return brushOf(cPage), true
	}
	return 0, false
}

// setFace shows a's face over who the call is with (made again only for
// another face, or another shape).
func setFace(a *api.Avatar) {
	key := fmt.Sprint(a, faceNow())
	if a != nil {
		key = fmt.Sprint(*a, faceNow())
	}
	if key == talk.faced {
		return
	}
	talk.faced = key
	img := portrait(a, px(120, wnd.dpi))
	talk.faceH = img.Bounds().Dy()
	if old := send(talk.face, stmSetImage, imageBitmap, dibOf(img)); old != 0 {
		call(pDeleteObject, old)
	}
	placeCall()
}

// paintView draws view i's last picture, as large as fits and in the
// middle, black around it, in the shape people are shown in (its corners:
// Face shape's roundness); none: the peer's face in the middle (ours: the
// figure); the peer's: their face and name at its top left, as the Mac's.
func paintView(w hwnd, i int) {
	var ps paintStruct
	dc := call(pBeginPaint, w, ptr(&ps))
	defer call(pEndPaint, w, ptr(&ps))
	vw, vh := clientSize(w)
	call(pFillRect, dc, ptr(&rect{0, 0, int32(vw), int32(vh)}), brushOf(cPage))
	_, round := look.FaceShape(1, 0)
	d := min(vw, vh) * round / 100 // the corners' diameter
	rgn := call(pCreateRoundRectRgn, 0, 0, uintptr(vw+1), uintptr(vh+1), uintptr(d), uintptr(d))
	call(pSelectClipRgn, dc, rgn)
	defer func() {
		call(pSelectClipRgn, dc, 0)
		call(pDeleteObject, rgn)
	}()
	call(pFillRect, dc, ptr(&rect{0, 0, int32(vw), int32(vh)}), blackBrush())
	frames.Lock()
	fw, fh, px := frames.w[i], frames.h[i], frames.px[i]
	if px != nil && fw > 0 && fh > 0 {
		dw, dh := vw, vw*fh/fw
		if dh > vh {
			dw, dh = vh*fw/fh, vh
		}
		bi := bitmapInfoHeader{Width: int32(fw), Height: -int32(fh), Planes: 1, BitCount: 32}
		bi.Size = uint32(unsafe.Sizeof(bi))
		call(pSetStretchBltMode, dc, halftone)
		call(pStretchDIBits, dc, uintptr((vw-dw)/2), uintptr((vh-dh)/2), uintptr(dw), uintptr(dh),
			0, 0, uintptr(fw), uintptr(fh), ptr(&px[0]), ptr(&bi), 0, srcCopy)
	}
	frames.Unlock()
	if talk.c == nil {
		return
	}
	var who api.Peer
	if i == 1 {
		who = talk.c.Peer()
	}
	if px == nil { // the snow, moving (the panel's timer), their face over it
		base := image.NewRGBA(image.Rect(0, 0, vw, vh))
		if n := api.Noise(api.VideoWidth, api.VideoHeight); len(n) >= api.VideoWidth*api.VideoHeight*4 {
			fill(base, n, api.VideoWidth, api.VideoHeight)
		}
		face := portrait(who.Avatar, min(vw, vh)/2)
		over(base, face, (vw-face.Bounds().Dx())/2, (vh-face.Bounds().Dy())/2)
		drawImage(dc, base, 0, 0)
	}
	if i == 1 {
		nameTag(dc, who)
	}
}

// nameTag is the peer's face and name in a dark pill at the view's top left.
func nameTag(dc uintptr, who api.Peer) {
	name := firstNonEmpty(who.Name, who.Host)
	m, size := px(10, wnd.dpi), px(28, wnd.dpi)
	call(pSelectObject, dc, fonts.text)
	t := rect{0, 0, int32(px(260, wnd.dpi)), int32(size)}
	call(pDrawText, dc, uintptr(unsafe.Pointer(utf16(name))), ^uintptr(0), ptr(&t), dtCalcRect|dtSingleLine|dtNoPrefix)
	tw := min(int(t.Right), px(260, wnd.dpi))
	pw, ph := px(4, wnd.dpi)+size+px(8, wnd.dpi)+tw+px(12, wnd.dpi), size+px(8, wnd.dpi)
	call(pSelectObject, dc, penOf(cPill))
	call(pSelectObject, dc, brushOf(cPill))
	call(pRoundRect, dc, uintptr(m), uintptr(m), uintptr(m+pw), uintptr(m+ph), uintptr(ph), uintptr(ph))
	img := flat(portrait(who.Avatar, size), cPill)
	drawImage(dc, img, m+px(4, wnd.dpi)+(size-img.Bounds().Dx())/2, m+px(4, wnd.dpi)+(size-img.Bounds().Dy())/2)
	call(pSetBkMode, dc, transparent)
	call(pSetTextColor, dc, cWhite)
	x := m + px(4, wnd.dpi) + size + px(8, wnd.dpi)
	tr := rect{int32(x), int32(m), int32(x + tw), int32(m + ph)}
	call(pDrawText, dc, uintptr(unsafe.Pointer(utf16(name))), ^uintptr(0), ptr(&tr), dtLeft|dtVCenter|dtSingleLine|dtEndEllipsis|dtNoPrefix)
}

const snowTimer = 2 // the panel's timer for the views' snow (1: the dialling's)

const cPill = 0x303030 // the name's pill over a video

// drawImage draws img (opaque) with its top left at x, y.
func drawImage(dc uintptr, img *image.RGBA, x, y int) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return
	}
	px := make([]byte, w*h*4)
	for k := 0; k < w*h; k++ {
		px[k*4], px[k*4+1], px[k*4+2] = img.Pix[k*4+2], img.Pix[k*4+1], img.Pix[k*4]
	}
	bi := bitmapInfoHeader{Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	call(pStretchDIBits, dc, uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		0, 0, uintptr(w), uintptr(h), ptr(&px[0]), ptr(&bi), 0, srcCopy)
}

var black uintptr

func blackBrush() uintptr {
	if black == 0 {
		black = call(pCreateSolidBrush, 0)
	}
	return black
}
