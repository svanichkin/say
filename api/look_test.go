package api

import "testing"

// SelfPeer is our accent and the peer's (the tests').
func SelfPeer() (self, peer [3]int) { return SelfColour(), PeerColour() }

func TestFrameSeedsChangePerLaunchButNotOnRedraw(t *testing.T) {
	oldSalt, oldSeeds := frameLaunchSalt, seeds.Load()
	defer func() {
		frameLaunchSalt = oldSalt
		SetAddresses("", "") // the colours as at start (look's)
		seeds.Store(oldSeeds)
	}()
	frameLaunchSalt = 100
	SetAddresses("200::1", "200::2")
	a, b, c := FrameSeeds()
	selfColor, peerColor := SelfPeer()
	SetAddresses("200::1", "200::2")
	x, y, z := FrameSeeds()
	if a != x || b != y || c != z {
		t.Fatal("same launch regenerated its frames")
	}
	frameLaunchSalt = 101
	SetAddresses("200::1", "200::2")
	x, y, z = FrameSeeds()
	if a == x || b == y || c == z {
		t.Fatal("a new launch retained a frame seed")
	}
	newSelf, newPeer := SelfPeer()
	if selfColor != newSelf || peerColor != newPeer {
		t.Fatal("new frame geometry changed the address colours")
	}
}

// Both sides of a call see the same pair: each person's colour follows from
// their address, and when the two collide the same one moves on.
func TestAccentsAgreeOnBothSides(t *testing.T) {
	addrs := []string{"200:6ee:1bff:16e5:e8e0:f254:369c:ddcd", "200:d2f1:d881:3cbb:e606:b61a:8bd:a06d", "201:8f8a::1", "202:1::5", "203::9"}
	for _, a := range addrs {
		for _, b := range addrs {
			if a == b {
				continue
			}
			SetAddresses(a, b)
			aSelf, aPeer := SelfPeer()
			SetAddresses(b, a)
			bSelf, bPeer := SelfPeer()
			if aSelf != bPeer || aPeer != bSelf {
				t.Fatalf("%s and %s see different colours: %v/%v vs %v/%v", a, b, aSelf, aPeer, bSelf, bPeer)
			}
			if aSelf == aPeer {
				t.Fatalf("%s and %s share a colour", a, b)
			}
			SetAddresses(a, b)
			sa, sp, ca := FrameSeeds()
			SetAddresses(b, a)
			sb, sq, cb := FrameSeeds()
			if sa != sq || sp != sb || ca != cb || sa == sp {
				t.Fatalf("%s and %s: frame seeds %x/%x/%x vs %x/%x/%x", a, b, sa, sp, ca, sb, sq, cb)
			}
		}
	}
}
