package model

import (
	"strings"
	"sync"
	"time"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/saycore/api"
)

// JoinWait is how long Say's first screen waits for the network before the
// menu: more than it takes to come in from a start (the contacts and the
// settings are of use without one).
const JoinWait = 15 * time.Second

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

// JoinOf is how far the node is: our address once known (addr "": not
// yet), its peers, the network found.
func JoinOf(addr string, n *api.Net) Join {
	j := Join{Head: lang.T(lang.JackIn)}
	if addr != "" {
		j.Lines = append(j.Lines, JoinLine{addr, true})
	}
	j.Lines = append(j.Lines, JoinLine{lang.T(lang.Peers, n.Peers), n.Peers > 0}, JoinLine{lang.T(lang.YggMesh), n.Found()})
	return j
}

// Joining is JoinOf in words, a line each (Say's own look draws it): what
// is there has ✓ before it, what is waited for ●.
func Joining(addr string, n *api.Net) string { return JoinText(JoinOf(addr, n)) }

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
// StartJoin (as the node starts) until it has found it, JoinWait has gone,
// or JoinOver (the user went on, a call came). The network is asked apart
// from the screens (api.Network waits while the node starts).
var join struct {
	sync.Mutex
	on      bool
	now     Join
	changed func()
}

// StartJoin shows it (again, when it is over), as the node starts; changed
// is told as it changes (any goroutine; nil: nothing told). Started already,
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
	join.on, join.now, join.changed = true, JoinOf("", &api.Net{}), changed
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

// JoinAs shows it as it is at n, at addr (on), or no more, still: the
// screenshots'.
func JoinAs(on bool, addr string, n *api.Net) {
	JoinOver()
	if on {
		join.Lock()
		join.on, join.now = true, JoinOf(addr, n)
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

func watchJoin() {
	end := time.Now().Add(JoinWait)
	for time.Now().Before(end) {
		n := api.Network()
		j := JoinOf(api.Address(), n)
		join.Lock()
		on, same := join.on, joinSame(join.now, j)
		if on {
			join.now = j
		}
		join.Unlock()
		if !on {
			return
		}
		if n.Found() {
			break
		}
		if !same {
			tellJoin()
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
