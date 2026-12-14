package actions

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/svanichkin/say/internal/session"
)

func TestCallCommandOnce(t *testing.T) {
	var state session.Calls
	var answers, ends, dials atomic.Int32
	cmd := Commands{state: &state, answer: func(yes, ghost bool) { answers.Add(1) }, hangUp: func() { ends.Add(1) }}
	burst := func(f func()) {
		var wg sync.WaitGroup
		for range 20 {
			wg.Add(1)
			go func() { defer wg.Done(); f() }()
		}
		wg.Wait()
	}
	burst(func() { cmd.Dial(func() { dials.Add(1); state.Dial() }) })
	burst(cmd.HangUp)
	state.DialDone()
	state.Incoming("Bob", "B")
	burst(func() { cmd.Answer(true, true) })
	state.RingingOver()
	state.Starting("B")
	state.Started("B")
	burst(cmd.HangUp)
	state.End("B")
	state.End("B")
	cmd.HangUp()
	cmd.Answer(false, false)
	if dials.Load() != 1 || answers.Load() != 1 || ends.Load() != 2 {
		t.Fatalf("dial %d answer %d hangup %d", dials.Load(), answers.Load(), ends.Load())
	}
}

func TestIncomingRouting(t *testing.T) {
	for _, accept := range []bool{true, false} {
		var c session.Calls
		var displays, starts, stops, answers int
		cmd := Commands{state: &c, answer: func(yes, ghost bool) {
			if yes != accept || !ghost || stops != 1 {
				t.Fatalf("answer %v ghost %v stops %d", yes, ghost, stops)
			}
			answers++
		}}
		for range 2 {
			if c.Incoming("Bob", "B") {
				displays++
				c.PlayRing(func() func() { starts++; return func() { stops++ } })
			}
		}
		cmd.Answer(accept, true)
		if !c.RingingOver() || c.RingingOver() {
			t.Fatal("duplicate close")
		}
		cmd.Answer(!accept, false)
		if displays != 1 || starts != 1 || stops != 1 || answers != 1 {
			t.Fatalf("show %d start %d stop %d answer %d", displays, starts, stops, answers)
		}
		c.Incoming("Bob", "B")
		c.PlayRing(func() func() { c.RingingOver(); return func() { stops++ } })
		cmd.Answer(true, false)
		if stops != 2 || answers != 1 {
			t.Fatal("late ring or answer")
		}
	}
}
