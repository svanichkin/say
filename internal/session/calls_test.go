package session

import "testing"

func TestCallTransitions(t *testing.T) {
	var c Calls
	check := func(phase Phase, n uint64, host string) {
		t.Helper()
		got := c.Snapshot()
		if got.Phase != phase || got.Number != n || got.Host != host {
			t.Fatalf("got %+v, want phase %d, number %d, host %q", got, phase, n, host)
		}
	}
	check(Idle, 0, "")
	c.Dial()
	check(Dialing, 1, "")
	c.DialDone()
	check(Ended, 1, "")
	c.Dial()
	c.Starting("A")
	c.DialDone()
	check(Connecting, 2, "A")
	if !c.Started("A") || c.Started("A") {
		t.Fatal("duplicate start")
	}
	check(Connected, 2, "A")
	if !c.End("A") || c.End("A") {
		t.Fatal("duplicate end")
	}
	check(Ended, 2, "A")
	if !c.Incoming("Bob", "B") || c.Incoming("Bob", "B") || c.Snapshot().Who != "Bob" {
		t.Fatal("duplicate incoming")
	}
	check(Ringing, 3, "B")
	if !c.Answer(true) || c.Answer(false) {
		t.Fatal("answer was not unique")
	}
	c.RingingOver()
	check(Answering, 3, "B")
	c.Starting("B")
	c.Started("B")
	if c.End("A") {
		t.Fatal("old end accepted")
	}
	check(Connected, 3, "B")
	c.End("B")
	c.Incoming("Bob", "B")
	c.Answer(false)
	c.RingingOver()
	check(Rejected, 4, "B")
	c.Incoming("Bob", "B")
	c.RingingOver()
	if c.Answer(true) {
		t.Fatal("late answer")
	}
	check(Ended, 5, "B")
}

func TestSessionBinding(t *testing.T) {
	var old, next Calls
	closeOld := Bind(&old)
	closeNext := Bind(&next)
	defer closeNext()
	closeOld()
	if Current() != &next {
		t.Fatal("old cleanup detached new session")
	}
	closeNext()
	if Current() != nil {
		t.Fatal("binding leaked")
	}
}

func TestRedialCanBeCancelledBetweenAttempts(t *testing.T) {
	var c Calls
	c.Dial()
	c.Starting("A")
	c.Started("A")
	c.End("A")
	if !c.RequestHangUp() || c.RequestHangUp() {
		t.Fatal("cannot cancel redial exactly once")
	}
	c.DialDone()
	if c.Snapshot().Phase != Ended {
		t.Fatal("still dialing")
	}
}
