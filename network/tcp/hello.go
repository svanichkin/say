package tcp

import (
	"fmt"
	"github.com/svanichkin/say/core/chat"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/mediactrl"
	"log"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// Call protocol versions. ProtocolVersion covers the handshake, the control
// frames and the media formats: raise it with any change a peer of the
// previous version cannot handle. MinProtocolVersion is the oldest peer this
// build still talks to; raise it when support for older peers is dropped.
//
//	1  v1.0.0: no version in the handshake (a peer without one is taken as 1)
//	2  the handshake carries versions and the codec each side sends
//	3  video change frames may replace palette entries (codec frame type 3)
//	4  video frames may be range coded instead of zstd (codec frame types 4-7);
//	   voice datagrams carry bundles of frames, video datagrams a flags byte
//	   and may carry voice frames (network/udp/audio_bundle.go)
//	5  every video frame is one range-coded stream, the palette and palette
//	   patches included, with new models (codec/frames.go; frame types 0-3,
//	   no zstd)
//	6  video frames carry numbers and references (codec/refs.go; frame types
//	   4-7); a lost frame is answered by a recovery request (control frame
//	   0x0f) and, for a while, acknowledgements (0x10) instead of a keyframe
//	7  video in layers of small datagrams (network/udp/video_layers.go): a
//	   lower layer of the whole picture, each datagram carrying the frame
//	   before again, and the upper grid in bands of rows, each a stream of
//	   its own; one control frame (0x11) carries recovery requests,
//	   acknowledgements and keyframe requests for a layer, and the
//	   receiver's reports on what arrived (0x0c, 0x0f, 0x10 are gone)
//	8  video in bands of rows only, no lower layer; a band that hung shows
//	   noise; after a loss every frame is coded against an acknowledged one
//	9  a band's frame may be Babe's smooth coder's pixels (network/udp/
//	   video_smooth.go, mark 0xB5) in place of Say's cells, the default
//	10 Babe's smooth change frames take their image header from their
//	   reference's when the same (a byte instead of 20 of them)
//	11 Say's frames with the compact header (codec.appendCompactHeader:
//	   1-4 bytes where TEXT took 9-13)
//	12 Babe's cell colour layer may start its bands from the trained
//	   models (flag 128 of the layer)
//	13 the smooth video is Babe's final split coder (babe.SplitVideoEncoder,
//	   pkg/babe; the old classic coder is gone), a still band's frame may
//	   be skipped; Say's key and full frames carry the "as the left cell"
//	   flag (codec/frames.go)
//	14 a still band's heartbeat is the smooth frame's three bytes alone
//	   (network/udp/video_smooth.go), not a coded frame
//	15 each side sends its own card once after the handshake (frame 0x12,
//	   network/tcp/card.go); a peer of 14 ignores it, so 14 is still talked to
//	16 PING in place of HELLO asks whether Say runs there: PONG, the version
//	   and the protocol answer it and the connection closes, no call begun
//	   (network/tcp/presence.go); a peer of 14 or 15 answers it as a peer too
//	   old, an answer all the same, and is still talked to
//	17 a call rings before it is answered: to a caller of 17 the one called
//	   replies RING, then OK (answered) or DECLINED; the caller waits up to
//	   30 s and hangs up (network/tcp/ring.go); a caller of 14-16 is
//	   answered OK at once, a peer of 14-16 called answers OK as before
//	18 ghost mode: a caller in it says so (ghost=1 in HELLO) and the one
//	   called is offered to answer in it too; one who answers in it says so
//	   in OK; while either side is in it the caller asks no direct link, so
//	   neither learns the other's IP address (peers of 14-17 ignore the
//	   field, and are still talked to)
//	19 the smooth video's marks are Babe's new ones (BSP1, BBL1), its old
//	   formats gone: nothing of a peer before 19 could be shown, nor of ours
//	   to it, so 19 is the oldest talked to
//	20 a size request of 0x0: the one asking shows none of the other's
//	   video (its Their video off), and none is sent until it asks for a
//	   size again, then from keyframes (network/tcp/termSize.go); frame
//	   0x13: whether it plays the other's sound (its Their sound), none
//	   sent while it does not (network/tcp/hear.go); a voice call: its
//	   caller says so (video=0 in HELLO), and both sides' cameras start
//	   off, either turned on later; a peer of 19 ignores all three, goes on
//	   sending and starts its camera, so 19 is still talked to
//
// Peers from MinProtocolVersion on are accepted: the video formats of
// older ones are gone.
const (
	ProtocolVersion    = 20
	MinProtocolVersion = 19
)

// incompatibleReply answers a HELLO from a peer this build cannot talk to.
const incompatibleReply = "INCOMPATIBLE"

// PeerInfo is what a peer announced in the handshake.
type PeerInfo struct {
	Name string
	// Proto is the peer's protocol version and Min the oldest it talks to.
	Proto, Min int
	// App is the peer's Say version ("" for peers before protocol 2).
	App string
	// AudioCodec is the codec the peer encodes its voice with ("" if not
	// announced: such a peer expects ours).
	AudioCodec string
	// Legacy is set for a peer that announced nothing (before protocol 2).
	Legacy bool
	// MonoView: the peer shows video through a colour filter, which keeps
	// only brightness ("view=mono"; peers that do not know it ignore it).
	MonoView bool
	// Ghost: the peer is in ghost mode in this call ("ghost=1").
	Ghost bool
	// Voice: the peer calls without video ("video=0"): a voice call.
	Voice bool
}

var localInfo struct {
	sync.RWMutex
	app, codec string
	mono       bool
}

// callGhost: this side is in ghost mode in the call being made or
// answered (SetCallGhost), announced in HELLO and OK.
var callGhost atomic.Bool

// SetCallGhost puts this side's next HELLO, RING and OK in ghost mode or
// out of it: set before dialling, and as a call is answered.
func SetCallGhost(on bool) { callGhost.Store(on) }

// CallGhost reports whether this side is in ghost mode in the call.
func CallGhost() bool { return callGhost.Load() || ghostAlways.Load() }

// callVoice: the call being made is a voice call (SetCallVoice), said in
// HELLO.
var callVoice atomic.Bool

// SetCallVoice makes the next call a voice call or a video call: set
// before dialling.
func SetCallVoice(on bool) { callVoice.Store(on) }

// CallVoice reports whether the call being made is a voice call.
func CallVoice() bool { return callVoice.Load() }

// beginCallVideo puts our camera as the call begins: off in a voice call
// (ours, SetCallVoice, or the peer's, video=0), on in a video call; either
// side turns it on or off later.
func beginCallVideo(peer PeerInfo) {
	voice := CallVoice() || peer.Voice
	mediactrl.SetVideoEnabled(!voice)
	if voice {
		log.Printf("[p2p] a voice call: our camera off")
	}
}

// ghostName is the name a side in ghost mode gives in the handshake, in
// place of its computer's.
const ghostName = "ghost"

// ourName is the name to give in the handshake: name, or ghostName in
// ghost mode.
func ourName(name string) string {
	if CallGhost() {
		return ghostName
	}
	return name
}

// ghostAlways: every call in ghost mode (-ghost).
var ghostAlways atomic.Bool

// SetGhostAlways puts every call in ghost mode (-ghost).
func SetGhostAlways(on bool) { ghostAlways.Store(on) }

// ghostMemory remembers, by address, whether calls with it are in ghost
// mode (the incoming screen's choice made first); nil: none.
var ghostMemory struct {
	sync.Mutex
	get func(host string) bool
	set func(host string, on bool)
}

// SetGhostMemory gives the incoming screen the choice made last for an
// address, and keeps the one made.
func SetGhostMemory(get func(host string) bool, set func(host string, on bool)) {
	ghostMemory.Lock()
	ghostMemory.get, ghostMemory.set = get, set
	ghostMemory.Unlock()
}

func ghostFor(host string) bool {
	ghostMemory.Lock()
	get := ghostMemory.get
	ghostMemory.Unlock()
	return get != nil && get(host)
}

func keepGhostFor(host string, on bool) {
	ghostMemory.Lock()
	set := ghostMemory.set
	ghostMemory.Unlock()
	if set != nil {
		set(host, on)
	}
}

// SetLocalMonoView announces that this side shows video through a colour
// filter, so the peer may send it without colour.
func SetLocalMonoView(on bool) {
	localInfo.Lock()
	localInfo.mono = on
	localInfo.Unlock()
}

// SetLocalInfo sets the Say version and the voice codec this side announces.
func SetLocalInfo(app, audioCodec string) {
	localInfo.Lock()
	localInfo.app, localInfo.codec = helloToken(app), helloToken(audioCodec)
	localInfo.Unlock()
}

// LocalApp returns the announced Say version.
func LocalApp() string {
	localInfo.RLock()
	defer localInfo.RUnlock()
	return localInfo.app
}

// helloToken keeps a value to one word: the fields are space separated.
func helloToken(s string) string {
	return strings.Join(strings.Fields(s), "_")
}

// helloFields is appended to HELLO and OK after a tab. Peers of protocol 1
// read only the word after HELLO/OK, so the extra fields do not disturb them.
func helloFields() string {
	localInfo.RLock()
	defer localInfo.RUnlock()
	f := fmt.Sprintf("proto=%d min=%d", ProtocolVersion, MinProtocolVersion)
	// In ghost mode only what the call cannot do without: not our Say's
	// version (a mark of who we are), nor our name (ourName), nor our card.
	if localInfo.app != "" && !CallGhost() {
		f += " app=" + localInfo.app
	}
	if localInfo.codec != "" {
		f += " codec=" + localInfo.codec
	}
	if localInfo.mono {
		f += " view=mono"
	}
	if CallGhost() {
		f += " ghost=1"
	}
	if CallVoice() {
		f += " video=0"
	}
	return f
}

// helloLine builds a handshake line: "<verb> <name>\t<fields>\n".
func helloLine(verb, name string) string {
	return verb + " " + strings.ReplaceAll(name, "\t", " ") + "\t" + helloFields() + "\n"
}

// parseHello splits a handshake line after its verb into the name and the
// announced fields. A line without fields comes from a protocol 1 peer.
func parseHello(rest string) PeerInfo {
	rest = strings.TrimRight(rest, "\r\n")
	name, fields, tagged := strings.Cut(rest, "\t")
	info := PeerInfo{Name: strings.TrimSpace(name), Proto: 1, Min: 1, Legacy: !tagged}
	if !tagged {
		return info
	}
	for _, f := range strings.Fields(fields) {
		k, v, _ := strings.Cut(f, "=")
		switch k {
		case "proto":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				info.Proto = n
			}
		case "min":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				info.Min = n
			}
		case "app":
			info.App = v
		case "codec":
			info.AudioCodec = v
		case "view":
			info.MonoView = v == "mono"
		case "ghost":
			info.Ghost = v == "1"
		case "video":
			info.Voice = v == "0"
		}
	}
	return info
}

// compatible reports whether this build and the peer can talk.
func compatible(peer PeerInfo) bool {
	return peer.Proto >= MinProtocolVersion && ProtocolVersion >= peer.Min
}

// IncompatibleError reports a peer whose protocol version does not fit.
type IncompatibleError struct{ Peer PeerInfo }

func (e *IncompatibleError) Error() string {
	return IncompatibleText(e.Peer)
}

// IncompatibleText explains an incompatible peer to the user.
func IncompatibleText(peer PeerInfo) string {
	return incompatibleText(peer, lang.T)
}

// incompatibleText says it with t: in the user's language (lang.T) or in
// English for the log (lang.En).
func incompatibleText(peer PeerInfo, t func(lang.Key, ...any) string) string {
	app := peer.App
	if app == "" {
		app = t(lang.OlderVersion)
	}
	ours := LocalApp()
	if ours == "" {
		ours = t(lang.ThisVersion)
	}
	return strings.Join([]string{
		t(lang.Mismatch),
		t(lang.PeerRuns, app, peer.Proto),
		t(lang.YouRun, ours, ProtocolVersion),
		t(lang.PatchBoth),
	}, "\n")
}

// notePeer tells the user in the chat about a peer from before protocol
// versions: its voice is understood only with the same codec.
func notePeer(peer PeerInfo) {
	if peer.Legacy {
		log.Printf("[p2p] the peer runs an older Say without version info (protocol 1)")
		chat.Add(lang.T(lang.LegacyPeer), false)
		return
	}
	log.Printf("[p2p] peer runs Say %s (protocol %d), sends voice as %s", peer.App, peer.Proto, peer.AudioCodec)
}
