package tcp

import (
	"sync"
	"time"
)

// The tests' user before a ringing call (the RingHook): answerRing answers
// it as the user would (yes: take it; no: decline). Nothing ringing:
// nothing.
var testRing struct {
	sync.Mutex
	answer func(yes, ghost bool)
}

func ringTest(_, _ string, _, _, _ bool, answer func(yes, ghost bool)) func() {
	testRing.Lock()
	testRing.answer = answer
	testRing.Unlock()
	return func() {
		testRing.Lock()
		testRing.answer = nil
		testRing.Unlock()
	}
}

// answerRing answers the call ringing now, waiting a moment for it to ring.
func answerRing(yes bool) {
	for end := time.Now().Add(time.Second); ; time.Sleep(5 * time.Millisecond) {
		testRing.Lock()
		a := testRing.answer
		testRing.Unlock()
		if a != nil {
			a(yes, false)
			return
		}
		if time.Now().After(end) {
			return
		}
	}
}
