package udp

import "sync/atomic"

// Ghost mode (package ghost): our voice is masked after the echo canceller and
// before the encoder, so the peer never gets it; the eyes in our camera's
// frames are covered before the video's encoder (startVideoSender).

var ghostVoice atomic.Bool

// SetGhostVoice turns ghost mode's voice and picture on or off for what we send.
func SetGhostVoice(on bool) { ghostVoice.Store(on) }

// GhostVoice reports whether what we send is in the ghost voice.
func GhostVoice() bool { return ghostVoice.Load() }
