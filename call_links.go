package main

import (
	"log"
	"sync"

	"github.com/svanichkin/say/network"
	"github.com/svanichkin/say/network/tcp"
)

// A call's links. At rest the node has the local network and direct links
// off: it shows no one its local or public address, and other Say nodes
// nearby do not find it (two machines with only a local network between
// them and no internet do not reach each other at rest). A call turns them
// on for its time, as the settings allow (Local network, P2P), unless it is
// in ghost mode: then nothing is turned on, and turning ghost mode on in
// the call turns them off. Each side allows the other a direct link (the
// callee before its OK, the caller before it asks for the link); the end
// of the call takes the allowance back and turns both off.

var callLinks struct {
	sync.Mutex
	calls    int    // calls going on (one at a time in practice)
	undo     func() // the peer's allowance
	lan, p2p bool   // as last applied
	applied  bool
}

func init() {
	tcp.SetCallLinks(beginCallLinks)
	onNetPrefs(applyCallLinks) // Local network or P2P turned during a call
}

// beginCallLinks: a call with the peer at host begins (the callee: just
// before its OK; the caller: once OK has come).
func beginCallLinks(host string) (end func()) {
	undo := network.AllowDirect(host)
	callLinks.Lock()
	callLinks.calls++
	prev := callLinks.undo
	callLinks.undo = undo
	callLinks.Unlock()
	if prev != nil {
		prev()
	}
	applyCallLinks()
	var once sync.Once
	return func() {
		once.Do(func() {
			callLinks.Lock()
			callLinks.calls--
			if callLinks.undo != nil && callLinks.calls == 0 {
				undo, callLinks.undo = callLinks.undo, nil
			} else {
				undo = nil
			}
			callLinks.Unlock()
			if undo != nil {
				undo() // closes the direct links with the peer
			}
			applyCallLinks()
		})
	}
}

// applyCallLinks turns the local network and direct links on or off as the
// call, its ghost mode and the settings have them.
func applyCallLinks() {
	callLinks.Lock()
	inCall := callLinks.calls > 0
	ghost := tcp.CallGhost()
	lan := inCall && !ghost && netLAN()
	p2p := inCall && !ghost && netDirect()
	changed := !callLinks.applied || lan != callLinks.lan || p2p != callLinks.p2p
	callLinks.lan, callLinks.p2p, callLinks.applied = lan, p2p, true
	callLinks.Unlock()
	if !changed {
		return
	}
	network.SetLinks(lan, p2p)
	log.Printf("[net] local network %s, P2P %s (call: %v, ghost mode: %v)", onOff(lan), onOff(p2p), inCall, ghost)
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}
