package api

import (
	"fmt"
	"github.com/svanichkin/say/core/callstate"
	"log"
	"net"
	"sync"
	"time"

	"github.com/svanichkin/say/contacts"
	"github.com/svanichkin/say/core"
	"github.com/svanichkin/say/network/tcp"
	"github.com/svanichkin/say/network/udp"
)

// Events is what the app hears of calls (its CallKit or call screen):
// methods of an object the app gives to Listen.
type Events interface {
	// Ringing: a call from who (a name, or the caller's address) at host
	// rings; Answer answers it.
	Ringing(who, host string)
	// RingingOver: the ringing ended (answered, declined, or the caller
	// hung up).
	RingingOver()
	// CallStarted: the call's sound runs.
	CallStarted(host string)
	// CallEnded: the call is over, whoever ended it.
	CallEnded(host string)
}

// Version is the core's build (say's commit, set by mobile's Makefile),
// told to the peer in the handshake.
var Version = "mobile"

// earlyFor: an answer given before the call came (a woken phone's user
// answers CallKit's call at once, while the caller's call is still on its
// way) waits for it so long.
const earlyFor = time.Minute

var (
	callMu  sync.Mutex
	events  Events
	answer  func(yes, ghost bool) // the ringing call's, nil when none rings
	early   *bool                 // an answer given before the call came
	earlyAt time.Time
	stopSrv func() error
	udpConn net.PacketConn
)

// Listen takes calls on Say's port (7777), telling ev of them: the node must
// be started (Start). Once; later calls only change ev.
func Listen(ev Events) error {
	t, err := transport()
	if err != nil {
		return err
	}
	callMu.Lock()
	defer callMu.Unlock()
	events = ev
	if stopSrv != nil {
		return nil
	}
	pc, err := t.ListenUDP(contacts.DefaultPort)
	if err != nil {
		return fmt.Errorf("say: udp: %w", err)
	}
	ln, err := t.ListenTCP(contacts.DefaultPort)
	if err != nil {
		pc.Close()
		return fmt.Errorf("say: tcp: %w", err)
	}
	tcp.SetRingHook(ring)
	setupMedia()
	tcp.SetLocalInfo(Version, "amrnb")
	tcp.SetPixelVideo(true)
	tcp.SetOnPeerPixels(udp.SetPeerPixels)
	// The size we show the peer's video at, told at each call's start; the
	// one it shows ours at comes back (OnPeer).
	size := tcp.TermSize{Cols: videoCols, Rows: videoRows}
	sizes := &tcp.TermSizeSync{
		Local:   make(chan tcp.TermSize), // never changes; without it nothing is told
		Initial: &size,
		Current: func() (tcp.TermSize, bool) { return size, true },
		OnPeer:  callstate.SetPeerView,
	}
	media := func(peerHost string, remote *net.UDPAddr, peer tcp.PeerInfo) (tcp.MediaSession, error) {
		udp.ResetAudioSettings()
		udp.SetGhostVoice(false)
		sess, err := udp.StartSession(pc, remote, peer.AudioCodec, peer.Proto, peer.MonoView)
		if err != nil {
			return nil, err
		}
		if ev := currentEvents(); ev != nil {
			ev.CallStarted(peerHost)
		}
		go func() {
			<-sess.Done()
			if ev := currentEvents(); ev != nil {
				ev.CallEnded(peerHost)
			}
		}()
		// The call's links and ghost state, as Say's (package core): the peer
		// allowed a direct link, the local network and P2P on for the call.
		return core.StartCallGhost(sess, t, peerHost, remote != nil, peer.Ghost), nil
	}
	stop, err := tcp.StartSignalServerTCP(ln, nil, contacts.DefaultPort, sizes, media)
	if err != nil {
		ln.Close()
		pc.Close()
		return err
	}
	stopSrv, udpConn = stop, pc
	return nil
}

// Answer answers the ringing call (yes: take it; no: decline). Given before
// the call came (the phone woken, CallKit answered at once), it waits for
// the call a minute.
func Answer(yes bool) {
	callMu.Lock()
	a := answer
	if a == nil {
		early, earlyAt = &yes, time.Now()
	}
	callMu.Unlock()
	if a != nil {
		a(yes, false)
	}
}

// HangUp ends the call (or its ringing); an early answer is forgotten.
func HangUp() {
	callMu.Lock()
	a := answer
	early = nil
	callMu.Unlock()
	if a != nil {
		a(false, false)
	}
	tcp.HangUp()
}

// ring is tcp's RingHook: an early answer answers at once, else the app is
// told and Answer answers.
func ring(who, host string, peerGhost bool, reply func(yes, ghost bool)) func() {
	callMu.Lock()
	ev := events
	var pre *bool
	if early != nil && time.Since(earlyAt) < earlyFor {
		pre = early
	}
	early = nil
	if pre == nil {
		answer = reply
	}
	callMu.Unlock()
	if pre != nil {
		log.Printf("[api] call from %s answered before it came: %v", host, *pre)
		reply(*pre, false)
		return func() {}
	}
	if ev != nil {
		ev.Ringing(who, host)
	}
	return func() {
		callMu.Lock()
		answer = nil
		callMu.Unlock()
		if ev != nil {
			ev.RingingOver()
		}
	}
}

func currentEvents() Events {
	callMu.Lock()
	defer callMu.Unlock()
	return events
}

// stopCalls stops taking calls (Stop).
func stopCalls() {
	callMu.Lock()
	defer callMu.Unlock()
	tcp.SetRingHook(nil)
	if stopSrv != nil {
		_ = stopSrv()
		stopSrv = nil
	}
	if udpConn != nil {
		udpConn.Close()
		udpConn = nil
	}
}
