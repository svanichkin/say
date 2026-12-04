package gui

import "sync/atomic"

// windowHidden is whether the window is off the screen (hidden, minimized),
// as Update saw it last; never on systems that do not hide it.
var windowHidden atomic.Bool

// Hidden reports whether the window is off the screen: what it shows is
// seen by no one (our camera's picture in the settings stops).
func Hidden() bool { return windowHidden.Load() }
