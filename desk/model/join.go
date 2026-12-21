package model

import (
	"strings"
	"sync"
	"time"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus"
	"github.com/svanichkin/saycore/api"
)

// JoinWait is how long Say's first screen waits for the network before the
// menu: more than it takes to come in from a start (the contacts and the
// settings are of use without one).
const JoinWait = 15 * time.Second

// joinDone is how long the screen stays with every step done (✓) before
// the menu: seen, not gone as the network is found (a test's own).
var joinDone = time.Second

// Join is the node coming into the network as Say starts: its heading, and
// a line for each step, done (✓) or waited for (●).
type Join struct {
	Head  string     `json:"head"`
	Lines []JoinLine `json:"lines"`
}

// JoinLine is a step of it.
type JoinLine struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// JoinOf is how far Say is, as the diagnostics tell it (Settings →
// Diagnostics: the same lines): the network's peers found, the relay (1
// answered, -1 not, 0 being asked), if this build has one (there).
func JoinOf(peers, relay int, there bool) Join {
	j := Join{Head: lang.T(lang.JackIn), Lines: []JoinLine{{lang.T(lang.Peers, peers), peers > 0}}}
	if there {
		j.Lines = append(j.Lines, JoinLine{lang.T(lang.HomeDiagRelay), relay > 0})
	}
	return j
}

// Joining is JoinOf in words, a line each (Say's own look draws it): what
// is there has ✓ before it, what is waited for ●.
func Joining(peers, relay int, there bool) string { return JoinText(JoinOf(peers, relay, there)) }

// JoinText is j in words, a line each.
func JoinText(j Join) string {
	lines := []string{j.Head}
	for _, l := range j.Lines {
		mark := "● "
		if l.Done {
			mark = "✓ "
		}
		lines = append(lines, mark+l.Text)
	}
	return strings.Join(lines, "\n")
}

// Say's first screen, in every look: its node coming into the network, from
// StartJoin (as Say starts) until it has found it, JoinWait has gone, or
// JoinOver (the user went on, a call came). The first start's steps are
// over it (the screens show them first): its wait and the network's begin
// once they are done.
var join struct {
	sync.Mutex
	on      bool
	now     Join
	changed func()
}

// StartJoin shows it (again, when it is over), as Say starts; changed is
// told as it changes (any goroutine; nil: nothing told). Started already,
// it goes on, told to changed (another look shows it now).
func StartJoin(changed func()) {
	join.Lock()
	if join.on {
		if changed != nil {
			join.changed = changed
		}
		join.Unlock()
		return
	}
	join.on, join.now, join.changed = true, JoinOf(0, 0, api.HasRelay()), changed
	join.Unlock()
	tellJoin()
	go watchJoin()
}

// JoinNow is the screen while it is shown (false: over).
func JoinNow() (Join, bool) {
	join.Lock()
	defer join.Unlock()
	return join.now, join.on
}

// JoinShown is the screen while it is what is seen: the first start's
// steps are over it (the menu shows them), the rule of every look.
func JoinShown() (Join, bool) {
	j, on := JoinNow()
	return j, on && !menus.Walled()
}

// JoinOver ends it: the menu, or what is to be seen instead.
func JoinOver() {
	join.Lock()
	was := join.on
	join.on = false
	join.Unlock()
	if was {
		tellJoin()
	}
}

// JoinAs shows it as it is at peers and relay (on), or no more, still:
// the screenshots'.
func JoinAs(on bool, peers, relay int) {
	JoinOver()
	if on {
		join.Lock()
		join.on, join.now = true, JoinOf(peers, relay, true)
		join.Unlock()
	}
}

func tellJoin() {
	join.Lock()
	f := join.changed
	join.Unlock()
	if f != nil {
		f()
	}
}

// watchJoin, once the first start's steps are done, follows how Say is
// connected until the network's peers are there
// and the relay, if there is one, has answered (or not), or JoinWait.
func watchJoin() {
	menus.WaitWall() // the first start's steps first: no network before them
	end := time.Now().Add(JoinWait)
	for time.Now().Before(end) {
		peers, relay := 0, 0
		if a, err := api.TheApp(); err == nil {
			peers = a.Peers()
			relay, _ = a.Diag()
		}
		there := api.HasRelay()
		j := JoinOf(peers, relay, there)
		join.Lock()
		on, same := join.on, joinSame(join.now, j)
		if on {
			join.now = j
		}
		join.Unlock()
		if !on {
			return
		}
		if !same {
			tellJoin()
		}
		if peers > 0 && (relay != 0 || !there) {
			time.Sleep(joinDone) // every ✓ seen
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	JoinOver()
}

func joinSame(a, b Join) bool {
	if a.Head != b.Head || len(a.Lines) != len(b.Lines) {
		return false
	}
	for i := range a.Lines {
		if a.Lines[i] != b.Lines[i] {
			return false
		}
	}
	return true
}
