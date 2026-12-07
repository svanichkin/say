// Package caption is what stands under a call's views, whoever draws it:
// under ours its frames a second and what we send (TX↑, the sound's rate A
// and the video's V), under the peer's what comes (RX↓); what is switched
// off says MUTE in place of its rate (AMUTE, VMUTE). Between them the
// peer's route and the ping. Each screen counts the frames it shows (FPS).
package caption

import (
	"fmt"
	"math"
	"strconv"
	"sync"
	"time"

	"github.com/svanichkin/say/core/callstate"
	"github.com/svanichkin/say/mediactrl"
)

// FPS counts the frames a screen shows of a view, a second at a time.
type FPS struct {
	mu       sync.Mutex
	lastTick time.Time
	frames   int
	display  string
}

// Note counts a frame shown at now.
func (c *FPS) Note(now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lastTick.IsZero() {
		c.lastTick = now
	}
	c.frames++
	if elapsed := now.Sub(c.lastTick); elapsed >= time.Second {
		c.display = strconv.Itoa(max(0, int(float64(c.frames)/elapsed.Seconds())))
		c.frames, c.lastTick = 0, now
	}
}

// Set makes the count n frames a second (a picture made for a shot).
func (c *FPS) Set(n int) {
	c.mu.Lock()
	c.display, c.frames, c.lastTick = strconv.Itoa(n), 0, time.Now()
	c.mu.Unlock()
}

// Label is the count as shown: "30fps".
func (c *FPS) Label() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.display == "" {
		return "0fps"
	}
	return c.display + "fps"
}

// Parts are a view's sound and video parts (peer: the peer's view): their
// rates now, or MUTE.
func Parts(peer bool) (a, v string) {
	txA, txV, rxA, rxV := callstate.NetRateSnapshot()
	if peer {
		return parts(rxA, rxV, mediactrl.PlaybackEnabled(), mediactrl.PeerVideoShown())
	}
	return parts(txA, txV, mediactrl.CaptureEnabled(), mediactrl.VideoEnabled())
}

func parts(audioKBps, videoKBps float64, audioOn, videoOn bool) (a, v string) {
	a, v = "A"+Rate(audioKBps), "V"+Rate(videoKBps)
	if !audioOn {
		a = "AMUTE"
	}
	if !videoOn {
		v = "VMUTE"
	}
	return a, v
}

// Line is a view's caption: fps (its FPS's Label), the direction and its
// Parts a and v: "30fps TX↑ A3kBps V12kBps".
func Line(peer bool, fps, a, v string) string {
	if peer {
		return fmt.Sprintf("%s RX↓ %s %s", fps, a, v)
	}
	return fmt.Sprintf("%s TX↑ %s %s", fps, a, v)
}

// Ping is the peer's route and the time there and back ("" each when not
// known).
func Ping() (path, latency string) {
	return callstate.PeerPathSnapshot(), Latency(callstate.PeerLatencySnapshot())
}

// Latency is a time there and back as shown: "42ms" ("" for none).
func Latency(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	return fmt.Sprintf("%dms", max(1, int(math.Round(float64(d)/float64(time.Millisecond)))))
}

// Rate is a rate as shown: "12kBps", "300Bps", "0Bps".
func Rate(kBps float64) string {
	if kBps <= 0 {
		return "0Bps"
	}
	if k := int(math.Round(kBps)); k > 0 {
		return strconv.Itoa(k) + "kBps"
	}
	return strconv.Itoa(int(math.Round(kBps*1024))) + "Bps"
}

// Join joins the non-empty labels with a space.
func Join(labels ...string) string {
	out := ""
	for _, l := range labels {
		if l == "" {
			continue
		}
		if out != "" {
			out += " "
		}
		out += l
	}
	return out
}
