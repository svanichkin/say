package tcp

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"time"

	"github.com/svanichkin/say/conf"
	"github.com/svanichkin/say/core/screen"
	"github.com/svanichkin/say/device"
	"github.com/svanichkin/say/tones"
)

// A call rings before it is answered (protocol 17): to a caller of 17 on,
// the one called replies RING at once, the line already taken (a third
// caller gets BUSY), and asks its user; ✓ replies OK as before, x replies
// DECLINED and closes. The caller waits up to ringTimeout for the answer
// and hangs up then (no answer); hanging up closes the line, which is how
// the one called learns of it. A caller of 14-16 is answered at once, as
// before.

const (
	ringReply     = "RING"
	declinedReply = "DECLINED"
	ringProto     = 17
	// ringTimeout is how long a call rings unanswered.
	ringTimeout = 30 * time.Second
)

var (
	// ErrDeclined: the one called declined the call.
	ErrDeclined = errors.New("the call was declined")
	// ErrNoAnswer: the call rang unanswered for ringTimeout.
	ErrNoAnswer = errors.New("no answer")
)

// playTone plays the ring (device.PlayTone; the tests' plays nothing).
var playTone = device.PlayTone

// RingHook, when set, asks about a ringing call in place of the screen and
// the ring (a phone's app: CallKit or Android's call screen ring it): who
// and host as for the screen, peerVoice a voice call; answer is called once
// (later calls are ignored); over is called when the ringing ends, answered
// or not.
type RingHook func(who, host string, peerGhost, peerVoice bool, answer func(yes, ghost bool)) (over func())

var ringHook RingHook

// SetRingHook sets (nil: takes away) the hook asking about calls.
func SetRingHook(h RingHook) { ringHook = h }

// rings reports whether a call from peer rings before it is answered.
func rings(peer PeerInfo) bool { return peer.Proto >= ringProto }

// awaitAnswer rings a call from who (a name, an address), telling the
// caller (RING) once it shows: the screen asks whether to answer it, until
// the user does, the caller hangs up (its line closes: it sends nothing
// before our answer) or ringTimeout and a little more pass. It reports whether the call was answered; br is left as it
// was, for the call. ghost: answered in ghost mode (host's choice kept;
// offered first as the one made last with host, or as the caller's when it
// calls in ghost mode, peerGhost).
func awaitAnswer(conn net.Conn, br *bufio.Reader, who, host string, peerGhost, peerVoice bool) (yes, ghost bool) {
	type choice struct{ yes, ghost bool }
	answer := make(chan choice, 1)
	reply := func(yes, ghost bool) {
		select {
		case answer <- choice{yes, ghost}:
		default:
		}
	}
	if h := ringHook; h != nil {
		defer h(who, host, peerGhost, peerVoice, reply)()
	} else {
		screen.Get().Ringing(who, peerGhost, peerGhost || ghostFor(host), reply)
		defer screen.Get().RingingOver()
		defer playTone(tones.Ring(), tones.Rate, true)() // stopped before the call's sound starts
	}
	name := ourName(conf.HostnameOr("me"))
	if peerGhost || ghostFor(host) { // it may be answered in ghost mode: nothing of us yet
		name = ghostName
	}
	fmt.Fprint(conn, helloLine(ringReply, name)) // ringing here: told once it shows

	gone := make(chan struct{})
	go func() {
		_, _ = br.Peek(1) // the caller hanging up (or, unexpected, sending)
		close(gone)
	}()
	defer func() { // the watch stops before the call reads br
		_ = conn.SetReadDeadline(time.Now())
		<-gone
		_ = conn.SetReadDeadline(time.Time{})
	}()

	timer := time.NewTimer(ringTimeout + 5*time.Second)
	defer timer.Stop()
	select {
	case c := <-answer:
		if c.yes {
			keepGhostFor(host, c.ghost)
		}
		return c.yes, c.ghost
	case <-gone:
		return false, false
	case <-timer.C:
		return false, false
	}
}
