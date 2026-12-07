package api

import "github.com/svanichkin/say/core/screen"

// Screen is a screen calls are shown on (Say's window, a terminal): the
// frames of both views as the call's video gives them (in a terminal's
// cells, or pixels); a call coming in rings through Listen's Events. A
// phone's app has its own (SetVideo); a Go app sets its own (SetScreen).
type Screen = screen.Screen

// FreezeAfter: a view no new frame came to for so long has lost its
// picture (the camera off, the video stopped).
const FreezeAfter = screen.FreezeAfter

// SetScreen makes s the screen calls are shown on, before calls begin.
func SetScreen(s Screen) { screen.Set(s) }
