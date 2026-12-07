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

// Label is the count as shown under a view: "30fps".
func (c *FPS) Label() string { return c.count() + "fps" }

// Spaced is the count as a figure apart: "30 fps".
func (c *FPS) Spaced() string { return c.count() + " fps" }

// Sent is our view's frames a second: those that went to the peer, not
// those the camera gave (an unchanged frame sends nothing): "30fps";
// SentSpaced as a figure apart, "30 fps".
func Sent() string { return strconv.Itoa(callstate.TxVideoFPS()) + "fps" }

func SentSpaced() string { return strconv.Itoa(callstate.TxVideoFPS()) + " fps" }

// received counts the peer's frames as the call's video gives them to the
// screens: every screen shows the same figure under the peer's view.
var received FPS

// NoteReceived counts a frame of the peer's given to the screens.
func NoteReceived() { received.Note(time.Now()) }

// Received is the peer view's frames a second: "25fps"; ReceivedSpaced as
// a figure apart, "25 fps".
func Received() string { return received.Label() }

func ReceivedSpaced() string { return received.Spaced() }

// SetReceived makes it n (a picture made for a shot).
func SetReceived(n int) { received.Set(n) }

func (c *FPS) count() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.display == "" {
		return "0"
	}
	return c.display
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

// Rates are a view's sound's and video's rates as figures apart ("12
// kBps"; "": switched off).
func Rates(peer bool) (a, v string) {
	txA, txV, rxA, rxV := callstate.NetRateSnapshot()
	aKBps, vKBps, aOn, vOn := txA, txV, mediactrl.CaptureEnabled(), mediactrl.VideoEnabled()
	if peer {
		aKBps, vKBps, aOn, vOn = rxA, rxV, mediactrl.PlaybackEnabled(), mediactrl.PeerVideoShown()
	}
	if aOn {
		a = RateSpaced(aKBps)
	}
	if vOn {
		v = RateSpaced(vKBps)
	}
	return a, v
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

// Latency is a time there and back as shown under a view: "42ms" (""
// for none); LatencySpaced as a figure apart: "42 ms".
func Latency(d time.Duration) string { return latency(d, "") }

func LatencySpaced(d time.Duration) string { return latency(d, " ") }

func latency(d time.Duration, gap string) string {
	if d <= 0 {
		return ""
	}
	return fmt.Sprintf("%d%sms", max(1, int(math.Round(float64(d)/float64(time.Millisecond)))), gap)
}

// Rate is a rate as shown under a view: "12kBps", "300Bps", "0Bps";
// RateSpaced as a figure apart: "12 kBps".
func Rate(kBps float64) string { return rate(kBps, "") }

func RateSpaced(kBps float64) string { return rate(kBps, " ") }

func rate(kBps float64, gap string) string {
	if kBps <= 0 {
		return "0" + gap + "Bps"
	}
	if k := int(math.Round(kBps)); k > 0 {
		return strconv.Itoa(k) + gap + "kBps"
	}
	return strconv.Itoa(int(math.Round(kBps*1024))) + gap + "Bps"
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
