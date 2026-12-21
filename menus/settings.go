package menus

import "sync"

var settingsOpener struct {
	sync.Mutex
	open func()
}

// SetSettingsOpener is how the screen shown opens the system's settings at
// Say's access to the contacts (a native look's own way; nil: the menu's,
// where it has one).
func SetSettingsOpener(open func()) {
	settingsOpener.Lock()
	settingsOpener.open = open
	settingsOpener.Unlock()
}

// openSettings opens the system's settings at Say's access to the
// contacts: the screen's way, else the menu's own.
func openSettings() {
	settingsOpener.Lock()
	open := settingsOpener.open
	settingsOpener.Unlock()
	if open != nil {
		open()
		return
	}
	systemSettings()
}
