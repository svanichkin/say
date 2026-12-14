//go:build ios || android

package gui

import "sync/atomic"

// closed: the app shows its other look, Say's window is not there
// (Phone.Close). The app itself is hidden by the system, not by Say.
var closed atomic.Bool

func hideApp()        { closed.Store(true) }
func showApp()        { closed.Store(false) }
func appHidden() bool { return closed.Load() }
