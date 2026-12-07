package caption

import (
	"testing"
	"time"
)

func TestCaption(t *testing.T) {
	for kBps, want := range map[float64]string{0: "0Bps", 0.3: "307Bps", 1.6: "2kBps", 11.8: "12kBps"} {
		if got := Rate(kBps); got != want {
			t.Errorf("Rate(%v) = %q, want %q", kBps, got, want)
		}
	}
	if got := Latency(38 * time.Millisecond); got != "38ms" {
		t.Errorf("Latency = %q", got)
	}
	if got := LatencySpaced(38 * time.Millisecond); got != "38 ms" {
		t.Errorf("LatencySpaced = %q", got)
	}
	if got := RateSpaced(12); got != "12 kBps" {
		t.Errorf("RateSpaced = %q", got)
	}
	if got := Latency(0); got != "" {
		t.Errorf("Latency(0) = %q", got)
	}
	if got := Line(false, "30fps", "A2kBps", "VMUTE"); got != "30fps TX↑ A2kBps VMUTE" {
		t.Errorf("Line = %q", got)
	}
	if got := Line(true, "0fps", "AMUTE", "V13kBps"); got != "0fps RX↓ AMUTE V13kBps" {
		t.Errorf("Line(peer) = %q", got)
	}
	if got := Join("", "Yggdrasil", "", "38ms"); got != "Yggdrasil 38ms" {
		t.Errorf("Join = %q", got)
	}
	var c FPS
	if c.Spaced() != "0 fps" {
		t.Errorf("a new count apart: %q", c.Spaced())
	}
	if c.Label() != "0fps" {
		t.Errorf("a new count: %q", c.Label())
	}
	now := time.Now()
	for i := 0; i <= 30; i++ {
		c.Note(now.Add(time.Duration(i) * time.Second / 30))
	}
	if c.Label() != "31fps" && c.Label() != "30fps" {
		t.Errorf("30 frames a second: %q", c.Label())
	}
}
