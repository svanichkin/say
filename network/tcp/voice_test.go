package tcp

import (
	"strings"
	"testing"

	"github.com/svanichkin/say/mediactrl"
)

// A voice call: its caller's HELLO says video=0, and either side's camera
// starts off; a video call's says nothing and the camera starts on.
func TestVoiceCall(t *testing.T) {
	defer mediactrl.SetVideoEnabled(true)
	if line := helloLine("HELLO", "me"); strings.Contains(line, "video=") || parseHello(strings.TrimPrefix(line, "HELLO ")).Voice {
		t.Fatalf("a video call's HELLO %q", line)
	}
	SetCallVoice(true)
	line := helloLine("HELLO", "me")
	beginCallVideo(PeerInfo{})
	SetCallVoice(false)
	if !strings.Contains(line, "video=0") || mediactrl.VideoEnabled() {
		t.Fatalf("our voice call: HELLO %q, camera on %v", line, mediactrl.VideoEnabled())
	}
	peer := parseHello(strings.TrimPrefix(line, "HELLO "))
	beginCallVideo(PeerInfo{}) // a video call: on again
	if !mediactrl.VideoEnabled() {
		t.Fatal("a video call: the camera off")
	}
	beginCallVideo(peer) // called by a voice call
	if !peer.Voice || mediactrl.VideoEnabled() {
		t.Fatalf("the peer's voice call: parsed %+v, camera on %v", peer, mediactrl.VideoEnabled())
	}
}
