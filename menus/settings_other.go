//go:build !darwin || ios

package menus

// systemSettings: no way here to open the system's settings from the menu
// (a phone's own screens open them: SetSettingsOpener).
func systemSettings() {}
