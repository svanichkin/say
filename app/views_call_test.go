package app

import (
	"testing"

	"github.com/svanichkin/say/internal/session"
	"github.com/svanichkin/saycore/api"
)

// A network loss is delivered through CallEnded just like a remote hangup.
// No sockets, timers or platform windows are needed to replay that event.
func TestCallAcrossViews(t *testing.T) {
	defer installDesktop()()
	original := api.CurrentScreen()
	var c session.Calls
	defer session.Bind(&c)()
	check := func(phase session.Phase) {
		t.Helper()
		before := c.Snapshot()
		if before.Phase != phase {
			t.Fatalf("phase %+v want %d", before, phase)
		}
		for _, swap := range []func(){UseGridScreen, UseSystemScreen, UseGridScreen, UseSystemScreen} {
			swap()
			if session.Current() != &c || api.CurrentScreen() != original || c.Snapshot() != before {
				t.Fatalf("session changed: %+v -> %+v", before, c.Snapshot())
			}
		}
	}
	c.Dial()
	check(session.Dialing)
	if !c.RequestHangUp() || c.RequestHangUp() {
		t.Fatal("duplicate cancellation")
	}
	c.DialDone()
	check(session.Ended)
	for _, incoming := range []bool{false, true} {
		last := c.Snapshot().Number
		if incoming {
			c.Incoming("Test", "peer")
			check(session.Ringing)
			if !c.Answer(true) {
				t.Fatal("not accepted")
			}
			c.RingingOver()
			check(session.Answering)
		} else {
			c.Dial()
			check(session.Dialing)
		}
		c.Starting("peer")
		check(session.Connecting)
		c.Started("peer")
		if !incoming {
			c.DialDone()
		}
		c.Edit(func(string) string { return "pending" })
		check(session.Connected)
		if c.Snapshot().Number != last+1 || c.Draft().Text != "pending" {
			t.Fatal("lost draft or extra call")
		}
		if !incoming {
			c.RequestHangUp()
		}
		if !c.End("peer") || c.End("peer") {
			t.Fatal("end not unique")
		}
		check(session.Ended)
		if c.Draft().Text != "" {
			t.Fatal("draft carried over")
		}
	}
}
