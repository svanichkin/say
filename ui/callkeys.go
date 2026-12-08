package ui

import (
	"github.com/svanichkin/say/keys"
)

// Keys on the call's screen: the arrows choose a video and work its menu.
// ← opens our view's menu in its place, → the peer's (from one menu to the
// other too); ↑ and ↓ choose an item, Enter does it, Esc closes the menu.
// Whatever is typed goes to the chat (closing a menu); Enter there sends.

// callKey handles a key on the call's screen; false: it is the chat's
// (text, or Enter to send).
func callKey(r rune) bool {
	switch r {
	case keys.Left:
		if !selfMenuOpen() {
			setSelfMenu(true)
		}
	case keys.Right:
		if !peerMenuOpen() {
			setPeerMenu(true)
		}
	case keys.Up:
		callView().Up()
	case keys.Down:
		callView().Down()
	case '\r', '\n':
		if !menuOpen() {
			return false // sent
		}
		_, _, cur := callView().Menu()
		callView().Do(cur)
	case keys.Esc:
		setSelfMenu(false)
	default:
		if keys.Special(r) {
			return true
		}
		setSelfMenu(false) // typing: the chat's
		return false
	}
	RequestRedraw()
	return true
}
