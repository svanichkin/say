//go:build windows

package win

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A choice among several, as Windows 11's Settings have it: a flat button
// reading the one chosen, a chevron at its right; pressed, Windows' own
// menu of them, the one chosen checked.

// drawChoice draws the button, on a card.
func drawChoice(d *drawItem) {
	dc, rc := d.DC, d.Rc
	off := d.State&odsDisabled != 0
	call(pFillRect, dc, ptr(&rc), brushOf(theme.cCard))
	bg, ink := theme.cInput, theme.cText
	if !off && (d.Ctl == hovered || d.State&odsSelected != 0) {
		bg = theme.cPressed
	}
	if off {
		ink = theme.cOff
	}
	rounded(dc, rc, px(5, wnd.dpi), bg, theme.cLine)
	t := rc
	t.Right -= int32(px(12, wnd.dpi))
	t.Left = t.Right - int32(px(12, wnd.dpi))
	sign := theme.cGrey
	if off {
		sign = theme.cOff
	}
	label(dc, t, fonts.small, sign, "\uE70D", dtCenter) // ChevronDown
	t.Right = t.Left - int32(px(8, wnd.dpi))
	t.Left = rc.Left + int32(px(12, wnd.dpi))
	label(dc, t, fonts.text, ink, text(d.Ctl), dtLeft)
	keyboardFocus(d)
}

// openChoice opens the menu of row i's choices under its button, and does
// the one chosen.
func openChoice(i int) {
	r := wnd.rows[i]
	menu := call(pCreatePopupMenu)
	for k, c := range r.line.Choices {
		name, _ := wnd.m.ShownAt(r.line.Keys, c)
		flags := uintptr(mfString)
		if c.Tick {
			flags |= mfChecked
		}
		if c.Off {
			flags |= mfGrayed
		}
		call(pAppendMenu, menu, flags, uintptr(k+1), uintptr(unsafe.Pointer(utf16(strings.ReplaceAll(name, "&", "&&")))))
	}
	var at rect
	call(pGetWindowRect, r.edit, ptr(&at))
	// The rows may be made again while it is open: the line kept is the one done.
	k := int(call(pTrackPopupMenu, menu, tpmReturnCmd, uintptr(at.Left), uintptr(int(at.Bottom)+px(4, wnd.dpi)), 0, wnd.main, 0)) - 1
	call(pDestroyMenu, menu)
	if k >= 0 && k < len(r.line.Choices) && !r.line.Choices[k].Tick {
		wnd.m.Do(r.line.Keys, r.line.Choices[k])
	}
}

// openActs opens the menu of what row i does under its …, and does the
// one chosen; one that deletes asked once more.
func openActs(i int) {
	r := wnd.rows[i]
	menu := call(pCreatePopupMenu)
	for k, a := range r.line.More {
		flags := uintptr(mfString)
		if a.Off {
			flags |= mfGrayed
		}
		call(pAppendMenu, menu, flags, uintptr(k+1), uintptr(unsafe.Pointer(utf16(strings.ReplaceAll(a.Text, "&", "&&")))))
	}
	var at rect
	call(pGetWindowRect, r.open, ptr(&at))
	k := int(call(pTrackPopupMenu, menu, tpmReturnCmd|tpmRightAlign, uintptr(at.Right), uintptr(int(at.Bottom)+px(4, wnd.dpi)), 0, wnd.main, 0)) - 1
	call(pDestroyMenu, menu)
	if k < 0 || k >= len(r.line.More) {
		return
	}
	a := r.line.More[k]
	if a.Danger && !ask(firstNonEmpty(a.Confirm, a.Text)) {
		return
	}
	wnd.m.Do(r.line.Keys, a)
}

// ask is Windows' question: yes pressed.
func ask(question string) bool {
	const yesNo, warning, yes = 0x4, 0x30, 6
	return call(pMessageBox, wnd.main, uintptr(unsafe.Pointer(utf16(question))), uintptr(unsafe.Pointer(utf16("Say"))), yesNo|warning) == yes
}

// menusTheme: the program's menus dark with Windows' apps (Windows gives it
// by number alone: uxtheme's SetPreferredAppMode, FlushMenuThemes).
func menusTheme() {
	if windows.RtlGetVersion().BuildNumber < 18362 || uxtheme.Load() != nil {
		return
	}
	const allowDark = 1
	for _, f := range []struct{ ordinal, arg uintptr }{{135, allowDark}, {136, 0}} {
		if p, err := windows.GetProcAddressByOrdinal(windows.Handle(uxtheme.Handle()), f.ordinal); err == nil {
			callAt(p, f.arg)
		}
	}
}
