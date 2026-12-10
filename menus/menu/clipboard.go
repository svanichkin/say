package menu

import "sync/atomic"

// Copier is the app's clipboard: what the menu copies (an address,
// our card's file) goes there. The core has none of its own: the app gives
// its (the system's on a computer, a phone's own; api.SetClipboard).
type Copier interface {
	Copy(text string)
	CopyFile(path string)
}

var clipboard atomic.Pointer[Copier]

// SetClipboard gives the menu's copies to c (nil: they go nowhere).
func SetClipboard(c Copier) {
	if c == nil {
		clipboard.Store(nil)
		return
	}
	clipboard.Store(&c)
}

// Copy copies text to the app's clipboard.
func Copy(text string) {
	if c := clipboard.Load(); c != nil {
		(*c).Copy(text)
	}
}

// CopyFile copies the file at path to the app's clipboard.
func CopyFile(path string) {
	if c := clipboard.Load(); c != nil {
		(*c).CopyFile(path)
	}
}
