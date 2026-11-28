package udp

import "sync/atomic"

// Ghost mode's voice (package ghost): our voice is masked after the echo
// canceller and before the encoder, so the peer never gets it.

var ghostVoice atomic.Bool

// SetGhostVoice turns the ghost voice on or off for what we send.
func SetGhostVoice(on bool) { ghostVoice.Store(on) }

// GhostVoice reports whether what we send is in the ghost voice.
func GhostVoice() bool { return ghostVoice.Load() }
