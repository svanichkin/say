package model

import (
	"testing"
	"time"

	"github.com/svanichkin/saycore/api"
)

func TestCaption(t *testing.T) {
	for kBps, want := range map[float64]string{0: "0Bps", 0.3: "307Bps", 1.6: "2kBps", 11.8: "12kBps"} {
		if got := rate(kBps, ""); got != want {
			t.Errorf("rate(%v) = %q, want %q", kBps, got, want)
		}
	}
	ours := captionOf(api.Figures{FPS: 30, Audio: 1.6, Video: 12, AudioOn: true}, false)
	if want := (Caption{Line: "30fps TX↑ A2kBps VMUTE", A: "A2kBps", V: "VMUTE", FPS: "30 fps", Audio: "2 kBps"}); ours != want {
		t.Errorf("ours %+v, want %+v", ours, want)
	}
	theirs := captionOf(api.Figures{Video: 13.2, VideoOn: true}, true)
	if theirs.Line != "0fps RX↓ AMUTE V13kBps" {
		t.Errorf("the peer's: %q", theirs.Line)
	}
}

func TestPing(t *testing.T) {
	if got, want := pingOf("P2P", 38*time.Millisecond), (Ping{Path: "P2P", Latency: "38 ms", Line: "P2P 38ms", Short: "38ms"}); got != want {
		t.Errorf("%+v, want %+v", got, want)
	}
	if got := pingOf("", 38*time.Millisecond).Line; got != "38ms" {
		t.Errorf("no route: %q", got)
	}
	if got := pingOf("P2P", 0); got != (Ping{Path: "P2P"}) {
		t.Errorf("no time: %+v", got)
	}
}
