//go:build ((linux && !android) || freebsd || netbsd) && cgo

package gtk

/*
#include "say_gtk.h"
*/
import "C"

import (
	"image"
	"slices"
	"strings"
	"sync"
	"unsafe"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/desk/paint"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/api"
)

// A call talked (the Mac's screen, desk/apple/CallScreen.swift): the two
// views laid out as every call's (model.LayoutCall: side by side, the chat
// across both under them), each a picture in the shape people are shown in,
// its switches as round buttons over it at the right, its figures at their
// left while its i is on; the chat's card: what was said as bubbles, a file,
// the line to type in, send.

var talk struct {
	c       *model.Call
	on      bool // a call is on
	dial    bool // a call is being dialled
	ring    *ringing
	fixed   *C.GtkFixed
	w, h    int
	views   [2]widget
	at      [2]model.Rect // where they are
	buttons [2][]widget   // from the top
	keys    [5]widget     // mic, camera, ghost | sound, video
	figures [2]bool
	told    [2][3]widget // the figures: the route; video's; sound's
	card    widget
	said    []model.Line
	bubbles widget
	scroll  widget
	line    widget
	send    widget
	attach  widget
	ticking bool
	tick    int
}

var switches = [5]string{api.CallMic, api.CallCamera, api.CallGhost, api.CallSound, api.CallVideo}

// Their icons, on and off.
var switchIcons = [5][2]string{
	{"audio-input-microphone-symbolic", "microphone-disabled-symbolic"},
	{"camera-video-symbolic", "camera-disabled-symbolic"},
	{"security-high-symbolic", "security-high-symbolic"},
	{"audio-volume-high-symbolic", "audio-volume-muted-symbolic"},
	{"view-reveal-symbolic", "view-conceal-symbolic"},
}

// frames are the views' last pictures (RGBA), by view; fresh: not drawn yet.
var frames struct {
	sync.Mutex
	w, h  [2]int
	px    [2][]byte
	fresh [2]bool
}

// video is the call's frames, to the window.
type video struct{}

func (video) Frame(w, h int, rgba []byte) { keepFrame(1, w, h, rgba) }
func (video) Self(w, h int, rgba []byte)  { keepFrame(0, w, h, rgba) }
func (video) Gone(peer bool) {
	frames.Lock()
	frames.px[b2i(peer, 1, 0)] = nil
	frames.Unlock()
}

func keepFrame(i, w, h int, rgba []byte) {
	if len(rgba) < w*h*4 {
		return
	}
	frames.Lock()
	frames.px[i] = append(frames.px[i][:0], rgba[:w*h*4]...)
	frames.w[i], frames.h[i] = w, h
	asked := frames.fresh[i]
	frames.fresh[i] = true
	frames.Unlock()
	if !asked {
		do(func() { drawView(i) })
	}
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
		screen()
		if on {
			startTalk()
		}
	})
}

// callName is who the call is with.
func callName() string {
	if talk.c == nil || !talk.on {
		return "Say"
	}
	return model.PeerName(talk.c.Peer())
}

func makeTalk() widget {
	talk.c = model.NewCall()
	talk.c.Changed = func() { do(fillTalk) }
	fixed := C.gtk_fixed_new()
	talk.fixed = (*C.GtkFixed)(ptr(fixed))
	put := func(w widget) widget { C.gtk_fixed_put(talk.fixed, w, 0, 0); return w }
	over := func(name string, f func()) widget { return class(iconButton(name, "", f), "say-over") }
	for i := range talk.views {
		talk.views[i] = put(portrait())
		C.gtk_widget_set_overflow(talk.views[i], C.GTK_OVERFLOW_HIDDEN)
	}
	for i, s := range switches {
		talk.keys[i] = over(switchIcons[i][0], func() { talk.c.Turn(s); fillTalk() })
	}
	end := class(over("call-stop-symbolic", func() { go talk.c.HangUp() }), "say-end")
	var info [2]widget
	for i := range info {
		info[i] = over("help-about-symbolic", func() {
			talk.figures[i] = !talk.figures[i]
			classIf(info[i], talk.figures[i], "say-lit")
			tellFigures()
		})
	}
	talk.buttons = [2][]widget{{info[0], talk.keys[1], talk.keys[0], talk.keys[2], end}, {info[1], talk.keys[4], talk.keys[3]}}
	for i := range talk.views {
		for _, b := range talk.buttons[i] {
			put(b)
		}
		for k := range talk.told[i] {
			talk.told[i][k] = put(boxOf(across, 6))
			C.gtk_widget_set_halign(talk.told[i][k], C.GTK_ALIGN_END)
			C.gtk_widget_set_can_target(talk.told[i][k], 0)
		}
	}
	talk.card = put(makeChat())

	area := C.gtk_drawing_area_new() // tells the size there is
	C.say_connect(C.gpointer(ptr(area)), str("resize"), handler(func(w, h *C.GValue) bool {
		talk.w, talk.h = int(C.g_value_get_int(w)), int(C.g_value_get_int(h))
		do(placeTalk) // not while GTK lays the window out
		return false
	}))
	all := C.gtk_overlay_new()
	C.gtk_overlay_set_child((*C.GtkOverlay)(ptr(all)), expand(area, true, true))
	C.gtk_overlay_add_overlay((*C.GtkOverlay)(ptr(all)), fixed)
	C.gtk_widget_set_overflow(all, C.GTK_OVERFLOW_HIDDEN)
	return class(all, "say-page")
}

func makeChat() widget {
	talk.bubbles = boxOf(down, 6)
	C.gtk_widget_set_margin_end(talk.bubbles, 14) // the scroll bar's
	talk.scroll = expand(scrolled(talk.bubbles), true, true)
	bar := unsafe.Pointer(C.gtk_scrolled_window_get_vadjustment((*C.GtkScrolledWindow)(ptr(talk.scroll))))
	connect(bar, "changed", func() { // the last line in sight as one comes
		do(func() { // after GTK has laid it out
			a := (*C.GtkAdjustment)(bar)
			C.gtk_adjustment_set_value(a, C.gtk_adjustment_get_upper(a))
		})
	})
	talk.attach = class(iconButton("mail-attachment-symbolic", "", func() {
		ChooseFile("", func(path string) { talk.c.SendFile(path) })
	}), "flat", "circular")
	talk.line = class(expand(C.gtk_entry_new(), true, false), "say-line")
	say := func() {
		talk.c.SetInput(textIn(talk.line))
		talk.c.Send()
		setText(talk.line, "")
	}
	connect(ptr(talk.line), "activate", say)
	connect(ptr(talk.line), "changed", func() {
		talk.c.SetInput(textIn(talk.line))
		canSend()
	})
	talk.send = class(iconButton("go-up-symbolic", "", say), "suggested-action", "circular")
	return class(boxOf(down, 8, talk.scroll, boxOf(across, 8, talk.attach, talk.line, talk.send)), "card", "say-chat")
}

func canSend() {
	_, can := talk.c.Input()
	enable(talk.send, can && strings.TrimSpace(textIn(talk.line)) != "")
	enable(talk.attach, can)
}

// startTalk has the views with no video drawn as their snow moves, and the
// figures told, while the call is on.
func startTalk() {
	fillTalk()
	placeTalk()
	if talk.ticking {
		return
	}
	talk.ticking = true
	every(1000/snowRate, func() bool {
		if !talk.on {
			talk.ticking = false
			return false
		}
		if !win.shown || talk.ring != nil {
			return true
		}
		talk.tick++
		if talk.tick%snowRate == 0 {
			tellFigures()
		}
		for i := range talk.views {
			every := 1
			if f := shownAs(i); f.Edge().On() { // no snow: the face, moving as its shape does, or still
				if every = 3; f.Shine().Motion == 0 {
					continue
				}
			}
			frames.Lock()
			none := frames.px[i] == nil
			frames.Unlock()
			if none && talk.tick%every == 0 {
				drawView(i)
			}
		}
		return true
	})
}

// fillTalk puts the call as it is now into the controls.
func fillTalk() {
	if !talk.on || talk.ring != nil {
		return
	}
	setTitle(callName())
	for i, s := range switches {
		on := talk.c.On(s)
		C.gtk_button_set_icon_name(button(talk.keys[i]), str(switchIcons[i][b2i(on, 0, 1)]))
		if s == api.CallGhost {
			classIf(talk.keys[i], on, "say-lit")
		} else {
			classIf(talk.keys[i], !on, "say-off")
		}
	}
	said(talk.c.Messages())
	in, _ := talk.c.Input()
	if !focused(talk.line) {
		setText(talk.line, in)
	}
	C.gtk_entry_set_placeholder_text((*C.GtkEntry)(ptr(talk.line)), str(talk.c.Placeholder()))
	canSend()
}

// said shows the lines said, those before them left as they are.
func said(ls []model.Line) {
	if model.SameLines(ls, talk.said) {
		return
	}
	same := 0
	for same < len(ls) && same < len(talk.said) && ls[same].Same(talk.said[same]) {
		same++
	}
	for k := len(talk.said); k > same; k-- {
		C.gtk_box_remove(box(talk.bubbles), C.gtk_widget_get_last_child(talk.bubbles))
	}
	for _, l := range ls[same:] {
		w := words(l.Text, 0, 0)
		C.gtk_label_set_selectable(labelOf(w), 1)
		if l.Local {
			margins(class(w, "say-mine"), 0, 0, 0)
			C.gtk_widget_set_halign(w, C.GTK_ALIGN_END)
			C.gtk_widget_set_margin_start(w, 48)
		} else {
			class(w, "say-theirs")
			C.gtk_widget_set_halign(w, C.GTK_ALIGN_START)
			C.gtk_widget_set_margin_end(w, 48)
		}
		if len(l.Acts) > 0 { // a file's: the system's buttons under it, take it the one suggested
			var bs []widget
			for _, a := range l.Acts {
				local, key := l.Local, a.Key
				b := C.gtk_button_new_with_label(str(a.Text))
				if key == model.FileAccept || key == model.FileResume {
					class(b, "suggested-action")
				} else {
					class(b, "destructive-action")
				}
				connect(ptr(b), "clicked", func() { go talk.c.FileAct(local, key) })
				bs = append(bs, b)
			}
			acts := boxOf(across, 8, bs...)
			align := C.GtkAlign(C.GTK_ALIGN_START) // cgo's enum constants are untyped
			if l.Local {
				align = C.GTK_ALIGN_END
			}
			C.gtk_widget_set_halign(acts, align)
			w = boxOf(down, 6, w, acts)
		}
		C.gtk_box_append(box(talk.bubbles), w)
	}
	talk.said = slices.Clone(ls)
}

// placeTalk lays the call out in the room there is.
func placeTalk() {
	if talk.w <= 0 || talk.h <= 0 {
		return
	}
	const pad, gap = 12, 12
	l := model.LayoutCall(talk.w-2*pad, talk.h-2*pad, min(talk.w, talk.h)/3, gap, true, talk.c.PeerFace())
	for i := range talk.views {
		r := l.Panes[i]
		r.X, r.Y = r.X+pad, r.Y+pad
		talk.at[i] = r
		bs := talk.buttons[i]
		size := max(24, min(52, (r.H-2*10-(len(bs)-1)*10)/len(bs)))
		y := r.Y + (r.H-len(bs)*size-(len(bs)-1)*10)/2
		for _, b := range bs {
			C.gtk_fixed_move(talk.fixed, sized(b, size, size), C.double(r.X+r.W-10-size), C.double(y))
			y += size + 10
		}
		drawView(i)
	}
	c := l.Panes[2]
	C.gtk_fixed_move(talk.fixed, sized(talk.card, c.W, c.H), C.double(pad+c.X), C.double(pad+c.Y))
	tellFigures()
}

// tellFigures puts a view's figures at the left of what they go with: the
// route and the ping by its i, the frames and the video's rate by the
// camera's (the peer's: its video's) switch, the sound's by the microphone's.
func tellFigures() {
	for i, r := range talk.at {
		c := talk.c.Caption(i == 1)
		for k, row := range [][]string{{talk.c.Ping().Route()}, {c.FPS, c.Video}, {c.Audio}} {
			w := talk.told[i][k]
			clearBox(w)
			show(w, talk.figures[i])
			if !talk.figures[i] {
				continue
			}
			for _, s := range row {
				if s != "" {
					C.gtk_box_append(box(w), class(centred(words(s, -1, 0.5)), "say-figure"))
				}
			}
			var x, y C.double
			C.gtk_fixed_get_child_position(talk.fixed, talk.buttons[i][k], &x, &y)
			var size, high C.int
			C.gtk_widget_get_size_request(talk.buttons[i][k], &size, &high)
			var least, wide C.int
			C.gtk_widget_measure(w, across, -1, &least, &wide, nil, nil)
			if wide == 0 || int(x)-6-int(wide) < r.X+6 {
				show(w, false)
				continue
			}
			C.gtk_fixed_move(talk.fixed, sized(w, -1, int(high)), x-6-C.double(wide), y)
		}
	}
}

const (
	cardRound = 22  // the views' corners, at least
	mostDrawn = 960 // pixels along a view's longer side drawn with the effects: the rest GTK's stretching
)

// drawView draws view i: its video, or with none the snow and the face. With
// no effects GTK stretches and cuts the frame itself.
func drawView(i int) {
	frames.Lock()
	frames.fresh[i] = false
	frames.Unlock()
	r, w := talk.at[i], talk.views[i]
	if r.W <= 0 || r.H <= 0 || !talk.on || !win.shown {
		return
	}
	face := shownAs(i)
	_, round := face.Shape(1, 0)
	s := face.Shine()
	frames.Lock()
	var frame *image.RGBA
	if fw, fh := frames.w[i], frames.h[i]; frames.px[i] != nil && fw > 0 && fh > 0 {
		frame = &image.RGBA{Pix: slices.Clone(frames.px[i]), Stride: fw * 4, Rect: image.Rect(0, 0, fw, fh)}
	}
	frames.Unlock()
	worn := face.Edge().On() || s != look.Shine{}
	at := r
	if !worn {
		fit(w, C.GTK_CONTENT_FIT_COVER)
		if frame == nil {
			frame = paint.NoVideo(viewed(i), px(r.W), px(r.H))
		}
		picture(w, frame)
		if corners := max(cardRound, min(r.W, r.H)*round/200); style.radius[i] != corners {
			style.radius[i] = corners
			restyle()
		}
	} else {
		k := min(float64(scale()), mostDrawn/float64(max(r.W, r.H)))
		dw, dh := max(1, int(float64(r.W)*k)), max(1, int(float64(r.H)*k))
		if frame == nil {
			frame = paint.NoVideo(viewed(i), dw, dh)
		} else {
			frame = paint.Stretched(middle(frame, dw, dh), dw, dh)
		}
		m, glow := 0, 0
		if s.Neon > 0 {
			m, glow = int(paint.GlowRound*k), paint.GlowRound
		}
		fit(w, C.GTK_CONTENT_FIT_FILL)
		picture(w, paint.Dressed(frame, face, round, m, nil))
		at = model.Rect{X: r.X - glow, Y: r.Y - glow, W: r.W + 2*glow, H: r.H + 2*glow}
	}
	classIf(w, !worn, []string{"say-view0", "say-view1"}[i])
	C.gtk_fixed_move(talk.fixed, sized(w, at.W, at.H), C.double(at.X), C.double(at.Y))
}

// shownAs is how who view i is of is shown: the peer, or us.
func shownAs(i int) look.Face {
	if i == 1 {
		return talk.c.PeerFace()
	}
	return look.FaceNow()
}

// viewed is whose picture view i shows with no video: the peer's (ours: the figure).
func viewed(i int) *api.Avatar {
	if i == 1 {
		return talk.c.Peer().Avatar
	}
	return nil
}

// middle is img's middle in the shape of w x h.
func middle(img *image.RGBA, w, h int) *image.RGBA {
	fw, fh := img.Rect.Dx(), img.Rect.Dy()
	sw, sh := fw, fw*h/w
	if sh > fh {
		sw, sh = fh*w/h, fh
	}
	sw, sh = max(1, sw), max(1, sh)
	out := image.NewRGBA(image.Rect(0, 0, sw, sh))
	x, y := (fw-sw)/2, (fh-sh)/2
	for row := range sh {
		copy(out.Pix[row*out.Stride:(row+1)*out.Stride], img.Pix[(y+row)*img.Stride+x*4:])
	}
	return out
}

// ChooseFile shows the system's chooser of files of a kind ("image":
// pictures; "folder"; "": any) over Say's window and gives the path chosen
// to done (not called: none chosen).
func ChooseFile(kind string, done func(path string)) {
	do(func() {
		lastID++
		choosers[lastID] = done
		var over *C.GtkWindow
		if win.main != nil && (win.shown || grid.area != nil) {
			over = window()
		}
		C.say_choose(over, C.int(b2i(kind == "folder", 1, 0)), C.int(b2i(kind == "image", 1, 0)), C.uintptr_t(lastID))
	})
}
