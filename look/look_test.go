package look

import "testing"

// A launch keeps its frames; the next has others, in the same colours.
func TestSeedsChangePerLaunchOnly(t *testing.T) {
	a, again, next := pairOf("200::1", "200::2", 100), pairOf("200::1", "200::2", 100), pairOf("200::1", "200::2", 101)
	if *a != *again {
		t.Fatal("same launch regenerated its frames")
	}
	if a.ourSeed == next.ourSeed || a.peerSeed == next.peerSeed || a.chatSeed == next.chatSeed {
		t.Fatal("a new launch retained a frame seed")
	}
	if a.ours != next.ours || a.theirs != next.theirs || a.chat != next.chat {
		t.Fatal("new frame geometry changed the address colours")
	}
}

// Both sides of a call see the same pair: each person's colour follows from
// their address, and when the two collide the same one moves on.
func TestAccentsAgreeOnBothSides(t *testing.T) {
	addrs := []string{"200:6ee:1bff:16e5:e8e0:f254:369c:ddcd", "200:d2f1:d881:3cbb:e606:b61a:8bd:a06d", "201:8f8a::1", "202:1::5", "203::9"}
	for _, x := range addrs {
		for _, y := range addrs {
			if x == y {
				continue
			}
			a, b := pairOf(x, y, 7), pairOf(y, x, 7)
			if a.ours != b.theirs || a.theirs != b.ours || a.chat != b.chat {
				t.Fatalf("%s and %s see different colours", x, y)
			}
			if a.ours == a.theirs || a.chat == a.ours || a.chat == a.theirs {
				t.Fatalf("%s and %s share a colour", x, y)
			}
			if a.ourSeed != b.peerSeed || a.peerSeed != b.ourSeed || a.chatSeed != b.chatSeed || a.ourSeed == a.peerSeed {
				t.Fatalf("%s and %s: frame seeds differ", x, y)
			}
		}
	}
}
