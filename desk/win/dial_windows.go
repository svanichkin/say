//go:build windows

package win

import (
	"github.com/svanichkin/say/menus"
	"strings"
	"unsafe"

	"github.com/svanichkin/saycore/api"
)

// The first column's field (an address to call) is a page of its own, as the
// Mac's tab: the field, then a call by voice, by video, and ghost mode as a
// switch beside them. Enter calls by video. Not an address: a beep, the
// field kept to be put right.
var dial struct {
	edit, voice, video, ghost hwnd
	on                        bool
}

const (
	idDialEdit = 200 + iota
	idDialVoice
	idDialVideo
	idDialGhost
)

// showDial shows the page for the first column's field it, or hides it.
func showDial(on bool, it menus.Item) {
	if on && dial.edit == 0 {
		dial.edit = create(wsExClientEdge, "EDIT", "", wsChild|wsTabStop|esAutoHScroll, 0, 0, 0, 0, wnd.pane)
		setID(dial.edit, idDialEdit)
		send(dial.edit, wmSetFont, fonts.text, 1)
		dial.voice = control(wnd.pane, "BUTTON", "", bsPushButton|wsTabStop, idDialVoice)
		dial.video = control(wnd.pane, "BUTTON", "", bsPushButton|wsTabStop, idDialVideo)
		dial.ghost = control(wnd.pane, "BUTTON", menus.GhostMode(), bsCheckBox|bsPushLike|wsTabStop, idDialGhost)
		send(dial.voice, wmSetFont, fonts.icon, 1)
		send(dial.video, wmSetFont, fonts.icon, 1)
	}
	if dial.edit == 0 {
		return
	}
	if on && it.Field != nil {
		send(dial.edit, emSetCue, 1, uintptr(unsafe.Pointer(utf16(it.Field.Placeholder))))
	}
	for _, w := range []hwnd{dial.edit, dial.voice, dial.video, dial.ghost} {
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
	some := strings.TrimSpace(text(dial.edit)) != ""
	enable(dial.voice, some)
	enable(dial.video, some)
}

// placeDial lays the page out from y; where it ends.
func placeDial(x, y, inner int) int {
	line := px(32, wnd.dpi)
	gap := px(8, wnd.dpi)
	move(dial.edit, x, y, min(inner, px(420, wnd.dpi)), px(26, wnd.dpi))
	y += px(26, wnd.dpi) + px(16, wnd.dpi)
	bw := px(56, wnd.dpi)
	move(dial.voice, x, y, bw, line)
	move(dial.video, x+bw+gap, y, bw, line)
	gw := px(24, wnd.dpi) + px(8, wnd.dpi)*len([]rune(menus.GhostMode()))
	move(dial.ghost, x+2*(bw+gap), y, gw, line)
	return y + line + gap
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
		send(dial.ghost, bmSetCheck, b2u(send(dial.ghost, bmGetCheck, 0, 0) == 0), 0)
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
	ghost := send(dial.ghost, bmGetCheck, 0, 0) != 0
	go func() {
		if err := api.CallAddress(addr, way, ghost); err != nil {
			do(func() {
				call(pMessageBeep, mbIconWarning)
				call(pSetFocus, dial.edit)
				send(dial.edit, emSetSel, 0, ^uintptr(0))
			})
		}
	}()
}
