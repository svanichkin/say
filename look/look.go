// Package look is how Say looks, whatever draws it: the accent colours
// (ours, the peer's, the chat's) and the seeds its frames are generated
// from (hud.StyleOf). They follow from the two addresses of the call, which
// the core knows (api.Address, api.PeerHost): the same in both windows and
// in every call.
package look

import (
	"bytes"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"net"
	"strings"
	"sync/atomic"

	"github.com/svanichkin/saycore/api"
)

// Golden is an avatar's width to its height (the golden ratio).
const Golden = 1.618

// presets are the colour filters bright enough on black (blue and purple
// lightened).
var presets = [][3]int{
	{255, 64, 64}, {255, 128, 0}, {255, 230, 0}, {0, 255, 64},
	{0, 255, 255}, {80, 150, 255}, {200, 90, 255}, {255, 64, 160},
}

// pair is what follows from two addresses.
type pair struct {
	self, peer                  string
	salt                        uint64
	ours, theirs, chat          [3]int
	ourSeed, peerSeed, chatSeed uint64
}

var (
	last atomic.Pointer[pair]
	// salt: the colours are tied to the addresses, the frames' geometry to
	// this launch: drawn once, so redraws and reconnects cannot reshuffle it.
	salt atomic.Uint64
)

func init() { salt.Store(rand.Uint64()) }

// now is the call's pair: made again only when an address is another.
func now() *pair {
	self, peer, s := strings.TrimSpace(api.Address()), api.PeerHost(), salt.Load()
	if p := last.Load(); p != nil && p.self == self && p.peer == peer && p.salt == s {
		return p
	}
	p := pairOf(self, peer, s)
	last.Store(p)
	return p
}

// pairOf makes the colours and the seeds of two addresses ("" while one is
// not known). When the two colours come out the same, the larger address
// takes the next one: both sides apply the same rule, so both see the same
// pair. The chat's is the first colour neither of us has.
func pairOf(self, peer string, salt uint64) *pair {
	p := &pair{self: self, peer: peer, salt: salt}
	if self == "" { // the node is not up yet
		p.ours, p.theirs, p.chat = presets[1], presets[4], presets[3]
		p.ourSeed, p.peerSeed, p.chatSeed = 1, 2, 3
		return p
	}
	n := len(presets)
	a, b := addressColour(self), addressColour(peer)
	if peer == "" {
		b = (a + n/2) % n // until the peer is known: far from ours
	}
	if a == b {
		if bytes.Compare(addressKey(self), addressKey(peer)) > 0 {
			a = (a + 1) % n
		} else {
			b = (b + 1) % n
		}
	}
	c := 0
	for c == a || c == b {
		c++
	}
	p.ours, p.theirs, p.chat = presets[a], presets[b], presets[c]
	ha, hb := uint64(addressHash(self)), uint64(addressHash(peer))
	if peer == "" {
		hb = ha ^ 0x9e3779b9
	}
	p.ourSeed, p.peerSeed, p.chatSeed = seed(ha|1<<32, salt), seed(hb|1<<32, salt), seed((ha^hb)|2<<32, salt)
	return p
}

// Self is our accent: our video's frame, our messages, the input line.
func Self() [3]int { return now().ours }

// Peer is the peer's accent: their video's frame, their messages.
func Peer() [3]int { return now().theirs }

// Chat is the chat's accent, neither ours nor the peer's: the frame of
// every window without video.
func Chat() [3]int { return now().chat }

// Seeds are the seeds the call's frames are made from: our view's, the
// peer's and the chat's.
func Seeds() (self, peer, chat uint64) {
	p := now()
	return p.ourSeed, p.peerSeed, p.chatSeed
}

// MenuSeed is the seed of a menu column's frame: where it is in the menu
// (the keys chosen on the way to it), salted for the launch as the call's
// frames are.
func MenuSeed(path []string) uint64 {
	h := fnv.New64a()
	for _, k := range path {
		h.Write([]byte(k))
		h.Write([]byte{0})
	}
	return seed(h.Sum64()^3<<32, salt.Load())
}

// Steady makes the frames the same from run to run (the documentation's
// screenshots).
func Steady() { salt.Store(1) }

func seed(identity, salt uint64) uint64 {
	x := identity + salt
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

// Brick is the preset furthest in hue from c: the bricks on a frame
// of colour c stand out from it, and so does the text in the status frame.
func Brick(c [3]int) [3]int {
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
	best, bestD := presets[0], -1.0
	for _, p := range presets {
		d := math.Abs(hue(p) - h0)
		d = math.Min(d, 360-d)
		if d > bestD {
			best, bestD = p, d
		}
	}
	return best
}

// addressKey is an address in a comparable form: its 16 bytes when it is an
// IP address.
func addressKey(addr string) []byte {
	if ip := net.ParseIP(strings.Trim(strings.TrimSpace(addr), "[]")); ip != nil {
		return ip.To16()
	}
	return []byte(addr)
}

// addressHash is a hash of an address (0 for none).
func addressHash(addr string) uint32 {
	if addr == "" {
		return 0
	}
	h := fnv.New32a()
	_, _ = h.Write(addressKey(addr))
	return h.Sum32()
}

// addressColour picks a preset for an address.
func addressColour(addr string) int {
	return int(addressHash(addr) % uint32(len(presets)))
}
