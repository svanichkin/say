//go:build windows

package win

import (
	"github.com/svanichkin/say/internal/actions"
	"strings"
	"unsafe"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
)

// The first column's field (an address to call) is a page of its own, as the
// Mac's tab: the field, then round buttons: a call by voice, by video,
// ghost mode's switch. Enter calls by video. Not an address: a beep, the
// field kept to be put right.
var dial struct {
	edit, voice, video, ghost, info hwnd
	on, ghostOn                     bool
}

const (
	idDialEdit = 200 + iota
	idDialVoice
	idDialVideo
	idDialGhost
	idDialInfo
)

// showDial shows the page for the first column's field it, or hides it.
func showDial(on bool, it menus.Item) {
	if on && dial.edit == 0 {
		dial.edit = create(0, "EDIT", "", wsChild|wsTabStop|esAutoHScroll, 0, 0, 0, 0, wnd.pane)
		setID(dial.edit, idDialEdit)
		send(dial.edit, wmSetFont, fonts.text, 1)
		dial.voice = control(wnd.pane, "BUTTON", "", bsOwnerDraw|wsTabStop, idDialVoice)
		dial.video = control(wnd.pane, "BUTTON", "", bsOwnerDraw|wsTabStop, idDialVideo)
		dial.info = control(wnd.pane, "BUTTON", "", bsOwnerDraw|wsTabStop, idDialInfo)
		dial.ghost = control(wnd.pane, "BUTTON", "", bsOwnerDraw|wsTabStop, idDialGhost)
	}
	if dial.edit == 0 {
		return
	}
	tip(dial.voice, lang.T(lang.CallPlain)) // in the language now chosen
	tip(dial.video, lang.T(lang.CallVideo))
	tip(dial.ghost, menus.GhostMode())
	tip(dial.info, menus.ServiceLookupName()+" · "+menus.ServiceLookupNotice())
	if on && it.Field != nil {
		send(dial.edit, emSetCue, 1, uintptr(unsafe.Pointer(utf16(it.Field.Placeholder))))
	}
	for _, w := range []hwnd{dial.edit, dial.voice, dial.video, dial.ghost, dial.info} {
		call(pShowWindow, w, uintptr(b2i(on, swShow, swHide)))
	}
	if on && !dial.on {
		call(pSetFocus, dial.edit)
	}
	dial.on = on
	dialTyped()
}

// dialTyped: the call buttons only with an address typed.
func dialTyped() {
	addr := strings.TrimSpace(text(dial.edit))
	some := addr != ""
	enable(dial.info, !dial.ghostOn && menus.CanLookupService(addr))
	enable(dial.voice, some)
	enable(dial.video, some)
}

// placeDial lays the page out from y; where it ends.
func placeDial(x, y, inner int) int {
	pad := px(12, wnd.dpi)
	move(dial.edit, x+pad, y+px(9, wnd.dpi), inner-2*pad, px(20, wnd.dpi))
	y += px(52, wnd.dpi)
	return placeRound(x, y+px(8, wnd.dpi), inner, []hwnd{dial.voice, dial.video, dial.ghost, dial.info}) + px(16, wnd.dpi)
}

// dialCommand: a control of the page told code (false: not one of its).
func dialCommand(id, code int) bool {
	switch {
	case id == idDialEdit && code == enChange:
		dialTyped()
	case id == idDialVoice && code == bnClicked:
		dialCall(api.WayVoice)
	case id == idDialVideo && code == bnClicked:
		dialCall(api.WayVideo)
	case id == idDialGhost && code == bnClicked:
		dial.ghostOn = !dial.ghostOn
		invalidate(dial.ghost)
		dialTyped()
	case id == idDialInfo && code == bnClicked:
		wnd.m.LookupDial(text(dial.edit), dial.ghostOn)
	default:
		return false
	}
	return true
}

// dialCall calls the address typed, the way way.
func dialCall(way int) {
	addr := strings.TrimSpace(text(dial.edit))
	if addr == "" {
		return
	}
	ghost := dial.ghostOn
	go func() {
		if err := actions.Current().DialAddress(addr, way, ghost); err != nil {
			do(func() {
				call(pMessageBeep, mbIconWarning)
				call(pSetFocus, dial.edit)
				send(dial.edit, emSetSel, 0, ^uintptr(0))
			})
		}
	}()
}
