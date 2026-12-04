package main

import (
	"log"
	"sync"

	"github.com/svanichkin/say/network"
	"github.com/svanichkin/say/network/tcp"
	"github.com/svanichkin/say/network/udp"
	"github.com/svanichkin/say/ui"
)

// Ghost mode during a call: the call's menu (our view's) turns it on and
// off. On: our voice masked, our direct link with the peer gone, and none
// asked again. Off: our voice again and, for the caller, a direct link asked
// again (if P2P is on and the peer is not in ghost mode). What was given at
// the call's start (cards, the computer's name, the version) stays given:
// ghost mode from the start of a call is the one that gives nothing.

var callGhost struct {
	sync.Mutex
	on         bool // a call is on
	transport  network.Transport
	peer       string
	caller     bool
	peerGhost  bool
	stopDirect func()
}

// callSession is a call's media and its direct link, both stopped with it.
type callSession struct {
	tcp.MediaSession
}

func (s *callSession) Stop() error {
	callGhost.Lock()
	stop := callGhost.stopDirect
	callGhost.on, callGhost.stopDirect = false, nil
	callGhost.Unlock()
	if stop != nil {
		stop()
	}
	return s.MediaSession.Stop()
}

// startCallGhost begins a call's ghost state with its session: the caller
// asks for a direct link unless either side is in ghost mode.
func startCallGhost(sess tcp.MediaSession, t network.Transport, peer string, caller, peerGhost bool) tcp.MediaSession {
	callGhost.Lock()
	callGhost.on, callGhost.transport, callGhost.peer = true, t, peer
	callGhost.caller, callGhost.peerGhost, callGhost.stopDirect = caller, peerGhost, nil
	callGhost.Unlock()
	syncCallDirect()
	return &callSession{MediaSession: sess}
}

// syncCallDirect asks for the direct link or drops it, as the call's ghost
// mode and the settings have it.
func syncCallDirect() {
	applyCallLinks() // ghost mode turned: the local network and P2P too
	callGhost.Lock()
	defer callGhost.Unlock()
	if !callGhost.on {
		return
	}
	want := callGhost.caller && !callGhost.peerGhost && !tcp.CallGhost() && netDirect()
	switch {
	case want && callGhost.stopDirect == nil:
		callGhost.stopDirect = callGhost.transport.StartDirect(callGhost.peer)
	case !want && callGhost.stopDirect != nil:
		callGhost.stopDirect()
		callGhost.stopDirect = nil
		log.Printf("[p2p] ghost mode: no direct link")
	case !want && tcp.CallGhost():
		log.Printf("[p2p] ghost mode: no direct link")
	}
}

// toggleCallGhost turns the call's ghost mode (the call's menu).
func toggleCallGhost() {
	on := !tcp.CallGhost()
	tcp.SetCallGhost(on)
	udp.SetGhostVoice(tcp.CallGhost())
	syncCallDirect()
	log.Printf("[ghost] ghost mode %v in the call (menu)", tcp.CallGhost())
}

func init() {
	ui.SetGhostToggle(tcp.CallGhost, toggleCallGhost)
	onNetPrefs(syncCallDirect) // P2P turned in the settings during a call
}
