//go:build ios

package gui

// A phone's app is not hidden by Say: the system shows it or not.
func hideApp()        {}
func showApp()        {}
func appHidden() bool { return false }
