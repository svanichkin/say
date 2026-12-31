//go:build windows

package win

import (
	"fmt"
	"github.com/svanichkin/say/desk/paint"
	"image"
	"strings"
	"sync"
	"unsafe"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/saycore/api"
)

// A call in Say's window, in place of the menu (the Mac's screens,
// desk/apple/CallScreen.swift, of Windows' controls):
//   - dialled, or coming in: the person's picture, their name, what goes on,
//     and round buttons: the end; decline, accept in ghost mode, accept (the
//     ring is Say's own), Windows' notification beside it when the window is
//     not in front;
//   - talking: the two views laid out as every call's (model.LayoutCall: side
//     by side, the chat across both under them), each a card with its
//     switches over it at the right (view_windows.go); the chat: what was
//     said as bubbles (chat_windows.go), the line, send, a file.

var talk struct {
	c       *model.Call
	on      bool // a call is on
	dial    bool // a call is being dialled
	ring    *ringing
	panel   hwnd
	views   [2]hwnd // ours, the peer's
	keys    [5]hwnd // mic, camera, ghost | sound, video (on their views)
	info    [2]hwnd // i of each view: its figures shown, or not
	figures [2]bool
	end     hwnd // the call's, on our view
	cancel  hwnd // the dialling's
	chat    hwnd
	line    hwnd
	send    hwnd
	attach  hwnd
	card    rect   // the chat's, under its controls
	face    hwnd   // the dialled or ringing call: their face
	faced   string // whose face it shows, in which shape
	facePic portrayed
	faceH   int     // its height
	words   [4]hwnd // who; which device; what goes on; more of it
	choose  [3]hwnd
	tick    int          // the snow's timer's
	said    []model.Line // the chat's lines shown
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
	idStop // the dialling's end
	idInfo // + the view
	idInfoPeer
	idKey // + the switch
)

var switches = [5]string{api.CallMic, api.CallCamera, api.CallGhost, api.CallSound, api.CallVideo}

// Windows' icons for them.
var switchGlyphs = [5]string{"\uE720", signVideo, signGhost, "\uE767", "\uE890"} // Microphone, …, Volume, View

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
	go model.Answer(yes, ghost)
}

// callScreen shows the call's screen in the window, or the menu again.
func callScreen() {
	if grid.child != 0 {
		return
	}
	if wnd.main == 0 {
		return
	}
	busy := talk.on || talk.dial || talk.ring != nil
	if busy && talk.panel == 0 {
		makeCall()
	}
	show := func(w hwnd, on bool) { call(pShowWindow, w, uintptr(b2i(on, swShow, swHide))) }
	first := joining.on && !busy // Say's first screen: into the network
	for _, w := range []hwnd{wnd.bar, wnd.nav, wnd.pane} {
		show(w, !busy && !first)
	}
	if busy || first { // the column's edge and the floating tabs: the menu's
		show(split.w, false)
		show(wnd.tabs, false)
	} else {
		layout()
	}
	if joining.pane != 0 && (busy || first) {
		show(joining.pane, first)
	}
	menu := func() { // drawn whole before what was over it goes
		wnd.shape = ""
		redraw()
		if joining.pane != 0 && !first {
			show(joining.pane, false)
		}
		drawNow()
	}
	if first {
		setText(wnd.main, "Say")
	}
	if talk.panel == 0 {
		menu()
		return
	}
	show(talk.panel, busy)
	if !busy {
		call(pKillTimer, talk.panel, 1)
		call(pKillTimer, talk.panel, snowTimer)
		shineOn(talk.panel, false)
		menu()
		return
	}
	talking := talk.on && talk.ring == nil
	if talking {
		call(pSetTimer, talk.panel, snowTimer, 1000/snowRate, 0)
	} else {
		call(pKillTimer, talk.panel, snowTimer)
	}
	shineOn(talk.panel, !talking && talk.facePic.face.Shine().Motion > 0) // the face's; a view's moves with its frames or its snow
	for _, w := range []hwnd{talk.views[0], talk.views[1], talk.chat, talk.line, talk.send, talk.attach} {
		show(w, talking)
	}
	show(talk.cancel, !talking && talk.ring == nil)
	show(talk.face, !talking)
	for _, w := range talk.words {
		show(w, !talking)
	}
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
		talk.views[i] = create(wsExControlParent, "SayPane", "", wsChild|wsVisible|wsClipChildren, 0, 0, 0, 0, talk.panel)
		handlers[talk.views[i]] = func(m uint32, wp, lp uintptr) (uintptr, bool) { return viewProc(i, m, wp, lp) }
	}
	round := func(in hwnd, id int) hwnd { return control(in, "BUTTON", "", bsOwnerDraw|wsTabStop, id) }
	for i := range talk.info {
		talk.info[i] = round(talk.views[i], idInfo+i)
	}
	for i := range talk.keys {
		talk.keys[i] = round(talk.views[b2i(i < 3, 0, 1)], idKey+i)
	}
	talk.end = round(talk.views[0], idEnd)
	talk.cancel = round(talk.panel, idStop)
	talk.chat = create(0, "SayPane", "", wsChild|wsVScroll, 0, 0, 0, 0, talk.panel)
	handlers[talk.chat] = chatProc
	talk.attach = round(talk.panel, idAttach)
	talk.line = create(0, "EDIT", "", wsChild|wsTabStop|esAutoHScroll, 0, 0, 0, 0, talk.panel)
	setID(talk.line, idLine)
	talk.send = round(talk.panel, idSend)
	talk.face = control(talk.panel, "STATIC", "", ssOwnerDraw, 0)
	for i := range talk.words {
		talk.words[i] = control(talk.panel, "STATIC", "", ssCenter|ssNoPrefix|ssEndEllipsis, 0)
	}
	for i, id := range []int{idDecline, idGhost, idAccept} {
		talk.choose[i] = round(talk.panel, id)
	}
	callFonts()
}

// callFonts gives the call's controls the window's fonts (another screen's: again).
func callFonts() {
	for i, f := range []uintptr{fonts.head, fonts.nav, fonts.part, fonts.text} {
		send(talk.words[i], wmSetFont, f, 1)
	}
	send(talk.line, wmSetFont, fonts.nav, 1)
}

// say puts the words of a call not yet talked under the picture.
func say(words ...string) {
	for i, w := range talk.words {
		if text(w) != words[i] {
			setText(w, words[i])
			invalidate(w)
		}
	}
	placeCall()
}

// fillCall puts the call as it is now into the controls.
func fillCall() {
	if talk.panel == 0 {
		return
	}
	switch {
	case talk.ring != nil:
		r := talk.ring
		peer := talk.c.Peer()
		if peer.Host != r.host {
			peer = api.Peer{Host: r.host, Avatar: api.PortraitOf(r.host)}
		}
		peer.Name = firstNonEmpty(peer.Name, r.who)
		setFace(peer.Avatar)
		say(firstNonEmpty(peer.Name, r.host), peer.Label, r.head, "")
		tip(talk.choose[0], r.no)
		tip(talk.choose[1], r.ghost)
		tip(talk.choose[2], r.accept)
		setText(wnd.main, model.PeerName(peer))
	case talk.dial:
		d, ok := talk.c.Dialing()
		if !ok {
			return
		}
		who := talk.c.Peer()
		setFace(who.Avatar)
		say(firstNonEmpty(who.Name, d.Target), who.Label, d.Head, d.Detail)
		setText(wnd.main, firstNonEmpty(who.Name, d.Target, "Say"))
	case talk.on:
		who := talk.c.Peer()
		setText(wnd.main, model.PeerName(who))
		for _, b := range append(append([]hwnd{talk.end}, talk.keys[:]...), talk.info[:]...) {
			invalidate(b)
		}
		chatSaid(talk.c.Messages())
		in, can := talk.c.Input()
		if call(pGetFocus) != talk.line && text(talk.line) != in {
			setText(talk.line, in)
		}
		send(talk.line, emSetCue, 1, uintptr(unsafe.Pointer(utf16(talk.c.Placeholder()))))
		enable(talk.send, can && strings.TrimSpace(text(talk.line)) != "")
		enable(talk.attach, can)
	}
}

// placeCall lays the call's screen out in the window.
func placeCall() {
	w, h := clientSize(wnd.main)
	if w <= 0 || h <= 0 {
		return
	}
	move(talk.panel, 0, 0, w, h)
	if !talk.on || talk.ring != nil {
		placeCalling(w, h)
		return
	}
	pad, gap := px(12, wnd.dpi), px(12, wnd.dpi)
	l := model.LayoutCall(w-2*pad, h-2*pad, min(w, h)/3, gap, true, talk.c.PeerFace())
	for i, v := range talk.views {
		r := l.Panes[i]
		move(v, pad+r.X, pad+r.Y, r.W, r.H)
		placeSwitches(i, r.W, r.H)
	}
	c := l.Panes[2]
	card := rect{int32(pad + c.X), int32(pad + c.Y), int32(pad + c.X + c.W), int32(pad + c.Y + c.H)}
	if card != talk.card {
		talk.card = card
		call(pInvalidateRect, talk.panel, 0, 1)
	}
	in, side := px(10, wnd.dpi), px(36, wnd.dpi)
	x, right, y := int(card.Left)+in, int(card.Right)-in, int(card.Bottom)-in-side
	move(talk.chat, x, int(card.Top)+in, right-x, max(1, y-in-int(card.Top)-in))
	move(talk.attach, x, y, side, side)
	move(talk.send, right-side, y, side, side)
	lh := px(20, wnd.dpi)
	lx := x + side + px(22, wnd.dpi) // the capsule's round end before it
	move(talk.line, lx, y+(side-lh)/2, max(1, right-side-px(22, wnd.dpi)-lx), lh)
}

// placeCalling: the picture, the words and the buttons in the window's
// middle, the picture smaller where there is no room (the Mac's CallingView).
func placeCalling(w, h int) {
	pad, big := px(24, wnd.dpi), px(64, wnd.dpi)
	gap, over := px(18, wnd.dpi), min(px(44, wnd.dpi), h*55/1000)
	if h < px(500, wnd.dpi) {
		gap, over = px(10, wnd.dpi), px(12, wnd.dpi)
	}
	highs := [4]int{px(40, wnd.dpi), px(24, wnd.dpi), px(22, wnd.dpi), px(20, wnd.dpi)}
	tall := 0
	for i, word := range talk.words {
		if i > 0 && text(word) == "" {
			highs[i] = 0
		}
		tall += highs[i]
	}
	rest := px(8, wnd.dpi) + tall + gap + over + big
	face := max(1, min(talk.faceH, h-rest-2*px(12, wnd.dpi)))
	y := max(px(12, wnd.dpi), (h-face-rest)/2)
	move(talk.face, pad, y, w-2*pad, face)
	y += face + px(8, wnd.dpi)
	for i, word := range talk.words {
		if i == 2 {
			y += gap
		}
		move(word, pad, y, w-2*pad, highs[i])
		y += highs[i]
	}
	y += over
	buttons := talk.choose[:]
	if talk.ring == nil {
		buttons = []hwnd{talk.cancel}
	}
	apart := px(40, wnd.dpi)
	x := (w - len(buttons)*big - (len(buttons)-1)*apart) / 2
	for _, b := range buttons {
		move(b, x, y, big, big)
		x += big + apart
	}
}

func callProc(m uint32, wp, lp uintptr) (uintptr, bool) {
	switch m {
	case wmEraseBkgnd:
		var rc rect
		call(pGetClientRect, talk.panel, ptr(&rc))
		surface(wp, talk.panel, rc)
		if talk.on && talk.ring == nil {
			chatCard(wp)
			showGlow(wp, 0)
			showGlow(wp, 1)
		}
		return 1, true
	case wmDrawItem:
		d := at[drawItem](lp)
		switch d.Ctl {
		case talk.face:
			talk.facePic.draw(d)
		case talk.end:
			roundButton(d, signClose, roundEnd)
		case talk.cancel:
			roundButton(d, signHangUp, roundEnd)
		case talk.send:
			roundButton(d, signSend, roundSend)
		case talk.attach:
			actionOn(d, signAttach, normal, theme.cCard)
		case talk.info[0], talk.info[1]:
			roundButton(d, signInfo, ghostLook(talk.figures[d.ID-idInfo]))
		case talk.choose[0]:
			roundButton(d, signHangUp, roundEnd)
		case talk.choose[1]:
			roundButton(d, signGhost, roundPlain)
		case talk.choose[2]:
			roundButton(d, signVideo, roundAccept)
		default:
			i := int(d.ID) - idKey
			if i < 0 || i >= len(switches) {
				return 0, false
			}
			look := roundPlain
			on := talk.c.On(switches[i])
			if switches[i] == api.CallGhost {
				look = ghostLook(on)
			} else if !on {
				look = roundOff
			}
			roundButton(d, switchGlyphs[i], look)
		}
		return 1, true
	case wmSize:
		placeCall()
		return 0, true
	case wmTimer:
		if wp == shineTimer {
			invalidate(talk.face)
			return 0, true
		}
		// the call being dialled: where it is; over: the menu
		if wp == snowTimer { // a view with no video: its snow moves
			talk.tick++
			frames.Lock()
			for i, p := range frames.px {
				every := 1
				if f := shownAs(i); f.Edge().On() { // no snow: the face, moving as its shape does, or still
					if every = 3; f.Shine().Motion == 0 {
						continue
					}
				}
				if p == nil && talk.tick%every == 0 {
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
		case id == idInfo, id == idInfoPeer:
			talk.figures[id-idInfo] = !talk.figures[id-idInfo]
			invalidate(talk.views[id-idInfo])
		case id == idEnd, id == idStop:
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
		case id == idLine && (code == 0x100 || code == 0x200):
			call(pInvalidateRect, talk.panel, 0, 1)
		case id == idLine && code == enChange:
			talk.c.SetInput(text(talk.line))
			_, can := talk.c.Input()
			enable(talk.send, can && strings.TrimSpace(text(talk.line)) != "")
		case id >= idKey && id < idKey+len(switches):
			talk.c.Turn(switches[id-idKey])
			fillCall()
		}
		return 0, true
	case wmCtlColorEdit:
		return editColours(wp), true
	case wmCtlColorStat, wmCtlColorBtn:
		ink := theme.cText
		if lp == talk.words[1] || lp == talk.words[3] {
			ink = theme.cGrey
		}
		call(pSetTextColor, wp, uintptr(ink))
		call(pSetBkMode, wp, transparent)
		return groundBrush(wp, lp), true
	}
	return 0, false
}

// setFace shows a's face over who the call is with (made again only for
// another face, or another shape).
func setFace(a *api.Avatar) {
	key := fmt.Sprint(a, paint.ShapeNow(a), wnd.dpi)
	if key == talk.faced {
		return
	}
	talk.faced = key
	talk.facePic = cardFace(a)
	shineOn(talk.panel, talk.facePic.face.Shine().Motion > 0)
	_, talk.faceH = talk.facePic.size()
	invalidate(talk.face)
	placeCall()
}

const snowTimer = 2 // the panel's timer for the views' snow (1: the dialling's)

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
