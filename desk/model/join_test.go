package model

import (
	"strings"
	"testing"
)

// Each line is marked by whether it is there yet.
func TestJoining(t *testing.T) {
	marks := func(s string) string {
		var out []string
		for _, l := range strings.Split(s, "\n")[1:] {
			out = append(out, strings.Fields(l)[0])
		}
		return strings.Join(out, "")
	}
	for _, c := range []struct {
		peers, relay int
		want         string
	}{{0, 0, "●●"}, {16, 0, "✓●"}, {16, -1, "✓●"}, {16, 1, "✓✓"}} {
		if got := Joining(c.peers, c.relay, true); marks(got) != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
	if got := Joining(16, 0, false); marks(got) != "✓" { // a build with no relay
		t.Errorf("no relay: %q", got)
	}
}

// StartJoin shows it, JoinOver ends it (its network watched once the
// first start's steps are done: none here, no menu).
func TestJoinStartOver(t *testing.T) {
	JoinOver()
	StartJoin(nil)
	if _, on := JoinNow(); !on {
		t.Fatal("StartJoin: not shown")
	}
	JoinOver()
	if _, on := JoinNow(); on {
		t.Fatal("JoinOver: still shown")
	}
}
