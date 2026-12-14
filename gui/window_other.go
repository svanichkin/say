//go:build !android && !darwin && !windows && !plan9 && !(((linux && !android) || freebsd || netbsd) && cgo)

package gui

import "errors"

// Available reports whether this system has the pixel window.
func Available() bool { return false }

// Run is not available here: Linux needs cgo (X11, GTK), others have none yet.
func Run(app func() error, in Input) error {
	return errors.New("the pixel window (-gui) is not available on this system yet")
}

// HideWindow and ShowWindow do nothing here (no window to hide).
func HideWindow() {}

// ShowWindow: see HideWindow.
func ShowWindow() {}

// Quitting: no Quit but the window's here.
func Quitting() bool { return false }
