//go:build !darwin || ios

package menus

// systemSettings: the app's own way to the system's settings, where it gave
// one (Phone; a phone's native screens have theirs: SetSettingsOpener).
func systemSettings() {
	if p := thePhone(); p != nil {
		p.OpenSettings()
	}
}
