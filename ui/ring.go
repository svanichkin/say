package ui

import (
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/look"
	"sync"

	"github.com/svanichkin/say/keys"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/saycore/api"
)

// A call coming in rings on the status screen: its heading (in ghost mode
// when the caller is), who calls and their address, and under a line
// "✓ Accept the call", "✓ Accept the call in ghost mode" ("… too" when the
// caller is in it) and "x Decline the call", as a menu's last items: ↑ and
// ↓ choose, Enter or a click does it, Esc declines. While it rings the home
// screen is not shown.

var ringing struct {
	sync.Mutex
	on        bool
	sel       int // 0 accept, 1 accept in ghost mode, 2 decline
	peerGhost bool
	before    string // the status message it replaced
	answered  bool   // the choice is given (once)
}

// answerCall gives the user's choice to the call ringing (the tests' keep
// it).
var answerCall = model.Answer

// Ringing shows a call from who (a name) at host ringing; the caller is in
// ghost mode (peerGhost), and answering in it is chosen first (ghostFirst).
// The user's choice goes to api.Answer, once.
func Ringing(who, host string, peerGhost, ghostFirst bool) {
	ringing.Lock()
	ringing.on, ringing.sel, ringing.answered, ringing.peerGhost = true, 0, false, peerGhost
	if ghostFirst {
		ringing.sel = 1
	}
	ringing.before = currentStatusMessage()
	ringing.Unlock()
	heading := lang.T(lang.IncomingCall)
	if peerGhost {
		heading = lang.T(lang.IncomingGhost)
	}
	if a, err := api.TheApp(); err == nil {
		if _, label, _ := a.PersonAt(host); label != "" && label != who {
			who += " · " + label
		}
	}
	SetStatusMessage(heading + "\n" + who + "\n" + host)
	if f := showWindow.get(); f != nil {
		f() // a hidden window comes back to ring
	}
}

// showWindow brings the window back (SetShowWindow).
var showWindow atomicFunc

type atomicFunc struct {
	mu sync.Mutex
	f  func()
}

func (a *atomicFunc) set(f func()) { a.mu.Lock(); a.f = f; a.mu.Unlock() }
func (a *atomicFunc) get() func() {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.f
}

// SetShowWindow is what brings a hidden window back when a call comes in.
func SetShowWindow(f func()) { showWindow.set(f) }

// RingingOver takes the ringing call off the screen: answered, declined, or
// its caller gone.
func RingingOver() {
	ringing.Lock()
	was, before := ringing.on, ringing.before
	ringing.on = false
	ringing.Unlock()
	if was {
		SetStatusMessage(before)
	}
}

func ringingOn() bool {
	ringing.Lock()
	defer ringing.Unlock()
	return ringing.on
}

// ringAnswer gives the user's choice to the ringing call, once: a second
// would be an answer to the next call (api.Answer's, given early).
func ringAnswer(yes, ghost bool) {
	ringing.Lock()
	give := ringing.on && !ringing.answered
	ringing.answered = true
	ringing.Unlock()
	if give {
		answerCall(yes, ghost)
	}
}

// statusAction is an item under the status screen's line: its mark, the
// mark's colour, its text after the mark (none: the mark alone), what it
// does.
type statusAction struct {
	mark   string
	colour [3]int
	text   string
	do     func()
}

// label is what the item shows: its mark, then its text.
func (a statusAction) label() string {
	if a.text == "" {
		return a.mark
	}
	return a.mark + " " + a.text
}

// statusActions are the status screen's items under its line and the one
// chosen: ✓ and x while a call rings, x while one is dialled.
func statusActions() ([]statusAction, int) {
	if api.ChatConnected() {
		return nil, 0
	}
	ringing.Lock()
	on, sel, peerGhost := ringing.on, ringing.sel, ringing.peerGhost
	ringing.Unlock()
	if on {
		ghostText := lang.T(lang.AnswerGhost)
		if peerGhost {
			ghostText = lang.T(lang.AnswerGhostToo)
		}
		return []statusAction{
			{"✓", look.Green, lang.T(lang.AnswerPlain), func() { ringAnswer(true, false) }},
			{"✓", look.Green, ghostText, func() { ringAnswer(true, true) }},
			{"x", look.Red, lang.T(lang.Decline), func() { ringAnswer(false, false) }}, // x with words: red; alone, orange
		}, sel
	}
	if dialing() {
		return []statusAction{{"x", look.Orange, "", cancelDial}}, 0
	}
	return nil, 0
}

// statusKey handles a key on the status screen's items; false: not theirs.
func statusKey(r rune) bool {
	acts, sel := statusActions()
	if len(acts) == 0 {
		return false
	}
	switch r {
	case keys.Up, keys.Down:
		ringing.Lock()
		if ringing.on {
			if r == keys.Up {
				ringing.sel = max(0, ringing.sel-1)
			} else {
				ringing.sel = min(len(acts)-1, ringing.sel+1)
			}
		}
		ringing.Unlock()
		RequestRedraw()
	case '\r', '\n':
		acts[sel].do()
	case keys.Esc:
		acts[len(acts)-1].do() // x
	default:
		return false
	}
	return true
}

// The status screen's items as drawn: their row, columns.
var statusItems struct {
	sync.Mutex
	at []statusItemAt
}

type statusItemAt struct{ row, from, to int }

func setStatusItems(at []statusItemAt) {
	statusItems.Lock()
	statusItems.at = at
	statusItems.Unlock()
}

// statusClick does the status screen's item clicked, if any.
func statusClick(col, row int) bool {
	statusItems.Lock()
	at := append([]statusItemAt(nil), statusItems.at...)
	statusItems.Unlock()
	acts, _ := statusActions()
	for i, a := range at {
		if i < len(acts) && row == a.row && col >= a.from && col <= a.to {
			acts[i].do()
			return true
		}
	}
	return false
}
