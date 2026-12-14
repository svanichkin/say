//go:build sayintegration

package app

import (
	"testing"
	"time"

	"github.com/svanichkin/saycore/api"
)

// The receiving node uses the public callback interface bound by gomobile,
// without the desktop session adapter. The caller switches views mid-call.
func TestMobileEventCompatibility(t *testing.T) { runPair(t, true) }

type mobileEvent struct {
	name, host                 string
	named, video, ghost, first bool
}
type mobileEvents chan mobileEvent

func (m mobileEvents) Ringing(who, host string, video, ghost, first bool) {
	m <- mobileEvent{"Ringing", host, who != "", video, ghost, first}
}
func (m mobileEvents) RingingOver()             { m <- mobileEvent{name: "RingingOver"} }
func (m mobileEvents) CallStarting(host string) { m <- mobileEvent{name: "CallStarting", host: host} }
func (m mobileEvents) CallStarted(host string)  { m <- mobileEvent{name: "CallStarted", host: host} }
func (m mobileEvents) CallEnded(host string)    { m <- mobileEvent{name: "CallEnded", host: host} }

func (m mobileEvents) expect(t *testing.T, name, host string) {
	t.Helper()
	select {
	case got := <-m:
		if got != (mobileEvent{name: name, host: host, named: name == "Ringing"}) {
			t.Fatalf("expected %s from test peer, got %s (host match %t, named %t, video %t, ghost %t, first %t)", name, got.name, got.host == host, got.named, got.video, got.ghost, got.first)
		}
	case <-time.After(35 * time.Second):
		t.Fatalf("missing %s", name)
	}
}

func (m mobileEvents) accept(t *testing.T, peer string) {
	t.Helper()
	m.expect(t, "Ringing", peer)
	api.Answer(true, false)
	m.expect(t, "RingingOver", "")
	m.expect(t, "CallStarting", peer)
	m.expect(t, "CallStarted", peer)
}
