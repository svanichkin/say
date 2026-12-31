//go:build ((linux && !android) || freebsd || netbsd) && cgo

package gtk

/*
#include "say_gtk.h"
*/
import "C"

import (
	"fmt"
	"image"
	"strings"
	"unsafe"

	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/desk/paint"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/saycore/api"
)

// A call dialled or coming in, in place of the menu (the Mac's CallingView):
// the person's picture, their name, which device, what goes on, and round
// buttons: the end; or decline, accept in ghost mode, accept (the ring is
// Say's own), the system's notification beside it with the same three.

var calling struct {
	face    widget
	words   [4]widget // who; which device; what goes on; more of it
	cancel  widget
	choose  [3]widget // decline, ghost, accept
	card    *image.RGBA
	round   int
	who     *api.Avatar // whose picture it is
	faced   string      // whose face it shows, in which shape
	ticking bool
}

type ringing struct {
	who, host         string
	answered          bool
	head              string
	accept, ghost, no string
}

func makeCalling() widget {
	calling.face = portrait()
	fit(calling.face, C.GTK_CONTENT_FIT_CONTAIN)
	place := C.adw_clamp_new() // no higher than it is, smaller where there is no room
	C.gtk_orientable_set_orientation((*C.GtkOrientable)(ptr(place)), down)
	C.adw_clamp_set_maximum_size((*C.AdwClamp)(ptr(place)), paint.PictureSide+2*paint.GlowRound)
	C.adw_clamp_set_child((*C.AdwClamp)(ptr(place)), calling.face)
	for i, look := range []string{"title-1", "dim-label", "heading", "dim-label"} {
		calling.words[i] = class(words("", b2i(i == 3, 0, 1), 0.5), look)
		C.gtk_label_set_justify(labelOf(calling.words[i]), C.GTK_JUSTIFY_CENTER)
	}
	margins(calling.words[2], 12, 0, 0)
	round := func(name, look string, f func()) widget {
		return class(iconButton(name, "", f), "say-round", "say-big", look)
	}
	calling.cancel = round("call-stop-symbolic", "say-end", func() { go talk.c.HangUp() })
	calling.choose = [3]widget{
		round("call-stop-symbolic", "say-end", func() { answer(false, false) }),
		round("security-high-symbolic", "say-plain", func() { answer(true, true) }),
		round("camera-video-symbolic", "say-accept", func() { answer(true, false) }),
	}
	buttons := margins(centred(boxOf(across, 40, append([]widget{calling.cancel}, calling.choose[:]...)...)), 24, 0, 0)
	in := margins(boxOf(down, 4, append([]widget{place}, append(calling.words[:], buttons)...)...), 12, 24, 12)
	C.gtk_widget_set_valign(in, C.GTK_ALIGN_CENTER)
	return class(expand(boxOf(down, 0, expand(in, true, true)), true, true), "say-page")
}

// makeRing: the notification's answers.
func makeRing() {
	a := (*C.GApplication)(unsafe.Pointer(app))
	for name, f := range map[string]func(){
		"accept": func() { answer(true, false) }, "ghost": func() { answer(true, true) }, "decline": func() { answer(false, false) },
		"show": func() { Window(true) },
	} {
		C.say_action(a, str(name), handler(plain(f)))
	}
}

// Dialling: a call is being dialled: shown in the window until it is on or over.
func Dialling() {
	do(func() { talk.dial = true; screen() })
	Window(true)
}

// Ringing: a call from who at host rings: its answers in the window, in
// front, and the system's notification beside it.
func Ringing(who, host string, peerGhost, _ bool) {
	r := &ringing{who: who, host: host, head: lang.T(lang.IncomingCall),
		accept: lang.T(lang.AnswerPlain), ghost: lang.T(lang.AnswerGhost), no: lang.T(lang.Decline)}
	if peerGhost {
		r.head, r.ghost = lang.T(lang.IncomingGhost), lang.T(lang.AnswerGhostToo)
	}
	do(func() {
		talk.ring = r
		screen()
		C.say_notify((*C.GApplication)(unsafe.Pointer(app)), str(r.head), str(strings.TrimSpace(who+"\n"+host)), str(r.accept), str(r.ghost), str(r.no))
	})
	Window(true)
}

// RingingOver: answered, declined, or the caller gone.
func RingingOver() {
	do(func() {
		talk.ring = nil
		C.say_notify((*C.GApplication)(unsafe.Pointer(app)), nil, nil, nil, nil, nil)
		screen()
	})
}

// answer gives the choice to the call ringing, once (a second would answer
// the next call: api.Answer's, given early).
func answer(yes, ghost bool) {
	if r := talk.ring; r != nil && !r.answered {
		r.answered = true
		go model.Answer(yes, ghost)
	}
}

// fillCalling puts the call being dialled, or ringing, into the screen.
func fillCalling() {
	ring := talk.ring
	show(calling.cancel, ring == nil)
	for _, w := range calling.choose {
		show(w, ring != nil)
	}
	peer := talk.c.Peer()
	if ring != nil {
		if peer.Host != ring.host {
			peer = api.Peer{Host: ring.host, Avatar: api.PortraitOf(ring.host)}
		}
		if peer.Name == "" {
			peer.Name = ring.who
		}
		sayCalling(peer, ring.host, ring.head, "")
		tip(calling.choose[0], ring.no)
		tip(calling.choose[1], ring.ghost)
		tip(calling.choose[2], ring.accept)
		return
	}
	if d, ok := talk.c.Dialing(); ok {
		sayCalling(peer, d.Target, d.Head, d.Detail)
	}
}

func sayCalling(who api.Peer, address, head, more string) {
	if who.Name == "" {
		who.Name = address
	}
	for i, s := range []string{who.Name, who.Label, head, more} {
		setWords(calling.words[i], s)
		show(calling.words[i], s != "")
	}
	setTitle(model.PeerName(who))
	if key := fmt.Sprint(who.Avatar, paint.ShapeNow(who.Avatar), scale()); key != calling.faced {
		calling.faced = key
		calling.who = who.Avatar
		calling.card, calling.round = paint.CardFace(who.Avatar, px(paint.PictureSide))
		wearCalling()
	}
}

func wearCalling() {
	if calling.card != nil {
		wear(calling.face, calling.card, paint.FaceOf(calling.who), calling.round)
		sized(calling.face, -1, 96) // as large as there is room for
	}
}

// callTimers: while a call is dialled, where it is is asked now and then.
func callTimers() {
	if win.main == nil || !(talk.dial || talk.ring != nil) {
		return
	}
	fillCalling()
	if calling.ticking {
		return
	}
	calling.ticking = true
	every(300, func() bool {
		if talk.dial && !talk.on {
			if _, ok := talk.c.Dialing(); !ok {
				talk.dial = false
				screen()
			}
		}
		if talk.ring == nil && (!talk.dial || talk.on) {
			calling.ticking = false
			return false
		}
		fillCalling()
		return true
	})
}

func b2i(b bool, yes, no int) int {
	if b {
		return yes
	}
	return no
}
