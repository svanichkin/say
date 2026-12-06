package tcp

import (
	"sync"
	"time"

	"github.com/svanichkin/say/core/screen"
)

// testScreen is the user before a ringing call: answerRing answers it as
// the user would (yes: take it; no: decline). Nothing ringing: nothing.
type testScreen struct {
	screen.Screen // the rest: nothing shown (screen.Get before any Set)
	mu            sync.Mutex
	answer        func(yes, ghost bool)
}

func (s *testScreen) Ringing(_ string, _, _ bool, answer func(yes, ghost bool)) {
	s.mu.Lock()
	s.answer = answer
	s.mu.Unlock()
}

func (s *testScreen) RingingOver() {
	s.mu.Lock()
	s.answer = nil
	s.mu.Unlock()
}

var ringScreen = &testScreen{Screen: screen.Get()}

func init() { screen.Set(ringScreen) }

// answerRing answers the call ringing now, waiting a moment for it to ring.
func answerRing(yes bool) {
	for end := time.Now().Add(time.Second); ; time.Sleep(5 * time.Millisecond) {
		ringScreen.mu.Lock()
		a := ringScreen.answer
		ringScreen.mu.Unlock()
		if a != nil {
			a(yes, false)
			return
		}
		if time.Now().After(end) {
			return
		}
	}
}
