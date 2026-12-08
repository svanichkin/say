package api

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/svanichkin/say/core"
	"github.com/svanichkin/say/core/callmenu"
	"github.com/svanichkin/say/core/callstate"
	"github.com/svanichkin/say/core/caption"
	"github.com/svanichkin/say/core/menu"
)

// A call's views: their menus (core/callmenu): a tap on our view opens ours (the
// microphone, the camera, ghost mode, hanging up: x), a tap on the peer's
// opens its (its sound, its video). The app draws them as it likes.

// The call menus' keys (CallMenuDo, CallSwitchOn).
const (
	CallMic    = callmenu.Mic
	CallCamera = callmenu.Camera
	CallGhost  = callmenu.Ghost
	CallHangUp = callmenu.HangUp
	CallSound  = callmenu.Sound
	CallVideo  = callmenu.Video
)

func callMenu(peer bool) []menu.Item {
	if peer {
		return callmenu.Peer()
	}
	return callmenu.Self()
}

// CallMenu is our view's menu (peer false) or the peer view's (JSON: an
// array of Item, each switch's mark ✓ or x in its colour; x: hanging up).
func CallMenu(peer bool) (string, error) {
	col := callMenu(peer)
	b, err := json.Marshal(itemsOf(col))
	return string(b), err
}

// CallSwitchOn reports whether the switch key of a view's menu is on.
func CallSwitchOn(key string) bool { return callmenu.On(key) }

// CallMenuDo does the item key of either view's menu; CallMenu then tells
// what it changed.
func CallMenuDo(key string) error {
	if !callmenu.Do(key) {
		return fmt.Errorf("say: no %q in the call's menus", key)
	}
	return nil
}

// Caption is what stands under a view in a call (core/caption): Line all
// of it ("30fps TX↑ A2kBps V12kBps"), A and V its sound's and video's
// parts (their rates, or AMUTE, VMUTE: switched off); and the same as
// figures apart, shown by the view's switches: FPS "30 fps", Audio and
// Video "2 kBps" ("": switched off).
type Caption struct {
	Line  string `json:"line"`
	A     string `json:"a"`
	V     string `json:"v"`
	FPS   string `json:"fps"`
	Audio string `json:"audio,omitempty"`
	Video string `json:"video,omitempty"`
}

// CaptionOf is our view's caption (peer false) or the peer view's, now:
// the frames a second are, ours, those sent to the peer, the peer's, those
// the call's video gave the screens (the core's count, every screen's).
func CaptionOf(peer bool) Caption {
	label, spaced := caption.Sent(), caption.SentSpaced()
	if peer {
		label, spaced = caption.Received(), caption.ReceivedSpaced()
	}
	a, v := caption.Parts(peer)
	audio, video := caption.Rates(peer)
	return Caption{Line: caption.Line(peer, label, a, v), A: a, V: v, FPS: spaced, Audio: audio, Video: video}
}

// CallCaption is CaptionOf as JSON (an app's).
func CallCaption(peer bool) (string, error) {
	b, err := json.Marshal(CaptionOf(peer))
	return string(b), err
}

// Ping is the peer's route and the time there and back, between the
// views ("" each when not known): Path "P2P", Latency as a figure apart
// "42 ms"; as a caption reads it, Line the route and the time "P2P 42ms",
// Short the time alone "42ms" (where the route does not fit).
type Ping struct {
	Path    string `json:"path,omitempty"`
	Latency string `json:"latency,omitempty"`
	Line    string `json:"line,omitempty"`
	Short   string `json:"short,omitempty"`
}

// PeerLatency is the time there and back to the peer now (0: not known).
func PeerLatency() time.Duration { return callstate.PeerLatencySnapshot() }

// VideoLag is how far the peer's video runs behind now (0: not known).
func VideoLag() time.Duration { return callstate.VideoLagSnapshot() }

// OnPingChange tells f when the route the call takes changes (a screen
// draws the ping anew); one f at a time.
func OnPingChange(f func()) { callstate.OnPathChange(f) }

// ShotRates makes the call's figures n frames a second, ours sent and the
// peer's shown, as a picture made for a shot has them.
func ShotRates(n int) {
	callstate.UpdateTxVideoFPS(n)
	caption.SetReceived(n)
}

// PingOf is the call's Ping now.
func PingOf() Ping {
	path, short := caption.Ping()
	p := Ping{Path: path, Latency: caption.LatencySpaced(PeerLatency()), Short: short}
	if short != "" {
		p.Line = caption.Join(path, short)
	}
	return p
}

// CallPing is PingOf as JSON (an app's).
func CallPing() (string, error) {
	b, err := json.Marshal(PingOf())
	return string(b), err
}

// Peer is who a call is with (being dialled, ringing or talking): their
// name and picture from the address book ("", nil: not there), the
// device's label and its address.
type Peer struct {
	Name   string  `json:"name,omitempty"`
	Label  string  `json:"label,omitempty"`
	Host   string  `json:"host"`
	Avatar *Avatar `json:"avatar,omitempty"`
}

// Dial is where a call made is (core.DialParts): Head what happens
// (Dialing, Line busy), Target the peer as shown, Detail the step's own.
type Dial struct {
	Head   string `json:"head"`
	Target string `json:"target,omitempty"`
	Detail string `json:"detail,omitempty"`
}

var talk struct {
	sync.Mutex
	host string
	dial *Dial // the call being dialled's last step (nil: none)
}

// notePeer: the call is with host.
func notePeer(host string) {
	talk.Lock()
	talk.host = host
	talk.Unlock()
	SetAddresses(Address(), host) // the frames' colours and seeds by the two addresses, as Say's window's
}

// noteDial: the call being dialled is at e (nil: dialled no more).
func noteDial(e *core.DialEvent) {
	var d *Dial
	if e != nil {
		head, target, detail := core.DialParts(*e)
		d = &Dial{Head: head, Target: target, Detail: detail}
	}
	talk.Lock()
	talk.dial = d
	talk.Unlock()
}

// CallPeer is who the call is with (JSON: a Peer; "" before any call).
func CallPeer() (string, error) {
	talk.Lock()
	host := talk.host
	talk.Unlock()
	if host == "" {
		return "", nil
	}
	p := Peer{Host: host}
	menuMu.Lock()
	a := menuApp
	menuMu.Unlock()
	if a != nil {
		var av *menu.Avatar
		p.Name, p.Label, av = a.PersonAt(host)
		if av != nil {
			p.Avatar = &Avatar{UID: av.UID, Tag: av.Tag, Initials: av.Initials}
		}
	}
	b, err := json.Marshal(p)
	return string(b), err
}

// Dialing is where the call being dialled is (JSON: a Dial; "": none).
func Dialing() (string, error) {
	talk.Lock()
	d := talk.dial
	talk.Unlock()
	if d == nil {
		return "", nil
	}
	b, err := json.Marshal(d)
	return string(b), err
}
