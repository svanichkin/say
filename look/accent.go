// Package look is what Say's pictures are made of, apart from any screen:
// the accent colours that follow from the addresses (ours, the peer's, the
// chat's), and the no-signal noise. The core uses them (ghost mode's cover
// in our accent, a lost band of video as noise) and so do the screens.
package look

import (
	"bytes"
	"hash/fnv"
	"math"
	"net"
	"strings"
	"sync/atomic"
)

// The two accent colours, from the colour filter presets: ours (our
// messages, the input line and its cursor, our pane) and the peer's (its
// messages, its pane). Each person's colour follows from their address (and
// so their key): the same in both windows and in every call.
var accents atomic.Pointer[[2][3]int]

// accentPresets are the colour filters bright enough on black (blue and
// purple lightened).
var accentPresets = [][3]int{
	{255, 64, 64}, {255, 128, 0}, {255, 230, 0}, {0, 255, 64},
	{0, 255, 255}, {80, 150, 255}, {200, 90, 255}, {255, 64, 160},
}

// BrickColour is the preset furthest in hue from c: the bricks on a frame
// of colour c stand out from it, and so does the text in the status frame.
func BrickColour(c [3]int) [3]int {
	hue := func(c [3]int) float64 {
		r, g, b := float64(c[0]), float64(c[1]), float64(c[2])
		mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
		if mx == mn {
			return 0
		}
		var h float64
		switch mx {
		case r:
			h = math.Mod((g-b)/(mx-mn), 6)
		case g:
			h = (b-r)/(mx-mn) + 2
		default:
			h = (r-g)/(mx-mn) + 4
		}
		return h * 60
	}
	h0 := hue(c)
	best, bestD := accentPresets[0], -1.0
	for _, p := range accentPresets {
		d := math.Abs(hue(p) - h0)
		d = math.Min(d, 360-d)
		if d > bestD {
			best, bestD = p, d
		}
	}
	return best
}

// Accents returns our accent colour and the peer's.
func Accents() (self, peer [3]int) {
	a := accents.Load()
	if a == nil {
		return accentPresets[1], accentPresets[4]
	}
	return a[0], a[1]
}

// AddressKey is an address in a comparable form: its 16 bytes when it is an
// IP address.
func AddressKey(addr string) []byte {
	if ip := net.ParseIP(strings.Trim(strings.TrimSpace(addr), "[]")); ip != nil {
		return ip.To16()
	}
	return []byte(addr)
}

// AddressHash is a hash of an address (0 for none).
func AddressHash(addr string) uint32 {
	if addr == "" {
		return 0
	}
	h := fnv.New32a()
	_, _ = h.Write(AddressKey(addr))
	return h.Sum32()
}

// addressColour picks a preset for an address.
func addressColour(addr string) int {
	return int(AddressHash(addr) % uint32(len(accentPresets)))
}

var chatAccent atomic.Pointer[[3]int]

// ChatAccent is the colour of the chat's frame: neither ours nor the peer's.
func ChatAccent() [3]int {
	if c := chatAccent.Load(); c != nil {
		return *c
	}
	return accentPresets[3]
}

// SetAddresses sets the accent colours from our address and the peer's
// ("" while it is unknown). When the two come out the same, the larger
// address takes the next colour: both sides apply the same rule, so both
// see the same pair. The chat's is the first colour neither of us has.
func SetAddresses(self, peer string) {
	n := len(accentPresets)
	a, b := addressColour(self), addressColour(peer)
	if peer == "" {
		b = (a + n/2) % n // until the peer is known: far from ours
	}
	if a == b {
		if bytes.Compare(AddressKey(self), AddressKey(peer)) > 0 {
			a = (a + 1) % n
		} else {
			b = (b + 1) % n
		}
	}
	accents.Store(&[2][3]int{accentPresets[a], accentPresets[b]})
	c := 0
	for c == a || c == b {
		c++
	}
	chatAccent.Store(&accentPresets[c])
}
