package core

import (
	"testing"

	"github.com/svanichkin/say/network/tcp"
)

// state returns what applyCallLinks last turned on.
func callLinksState() (lan, p2p bool) {
	callLinks.Lock()
	defer callLinks.Unlock()
	return callLinks.lan, callLinks.p2p
}

func TestCallLinksOnlyDuringACall(t *testing.T) {
	netPrefs.Lock()
	saved := []bool{netPrefs.LAN, netPrefs.Direct, netPrefs.forcedLAN, netPrefs.forcedP2P}
	netPrefs.LAN, netPrefs.Direct, netPrefs.forcedLAN, netPrefs.forcedP2P = true, true, false, false
	netPrefs.Unlock()
	t.Cleanup(func() {
		netPrefs.Lock()
		netPrefs.LAN, netPrefs.Direct, netPrefs.forcedLAN, netPrefs.forcedP2P = saved[0], saved[1], saved[2], saved[3]
		netPrefs.Unlock()
		applyCallLinks()
	})

	applyCallLinks()
	if lan, p2p := callLinksState(); lan || p2p {
		t.Fatalf("at rest: local network %v, P2P %v; want both off", lan, p2p)
	}

	end := beginCallLinks("200::1")
	if lan, p2p := callLinksState(); !lan || !p2p {
		t.Fatalf("in a call: local network %v, P2P %v; want both on", lan, p2p)
	}

	// Ghost mode turned on in the call: both off; off again: both on.
	tcp.SetCallGhost(true)
	applyCallLinks()
	if lan, p2p := callLinksState(); lan || p2p {
		t.Fatalf("ghost mode: local network %v, P2P %v; want both off", lan, p2p)
	}
	tcp.SetCallGhost(false)
	applyCallLinks()
	if lan, p2p := callLinksState(); !lan || !p2p {
		t.Fatal("ghost mode off again: both should be on")
	}

	// A switch turned off in the settings during the call.
	netPrefs.Lock()
	netPrefs.Direct = false
	netPrefs.Unlock()
	applyCallLinks()
	if lan, p2p := callLinksState(); !lan || p2p {
		t.Fatalf("P2P off in the settings: local network %v, P2P %v", lan, p2p)
	}

	end()
	end() // again: nothing
	if lan, p2p := callLinksState(); lan || p2p {
		t.Fatalf("after the call: local network %v, P2P %v; want both off", lan, p2p)
	}
	callLinks.Lock()
	calls, undo := callLinks.calls, callLinks.undo
	callLinks.Unlock()
	if calls != 0 || undo != nil {
		t.Fatalf("after the call: %d calls, allowance kept: %v", calls, undo != nil)
	}
}
