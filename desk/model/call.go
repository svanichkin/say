package model

import (
	"encoding/json"
	"github.com/svanichkin/say/internal/actions"
	"github.com/svanichkin/say/internal/session"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"

	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/api"
)

// Call is a call's screen: our view and the peer's, each with its caption
// under it and its menu opened by a tap (menus.CallMenu: the microphone, the
// camera, ghost mode, hanging up; the peer's sound and video), and the
// chat (the conversation, a line being typed). Where they stand on a
// screen is a Layout; a call being dialled is the menu's Status.
type Call struct {
	mu      sync.Mutex
	open    Pane          // the view whose menu is open (None: no menu)
	cur     int           // the item chosen in it
	local   session.Calls // standalone screens, including mobile
	stop    func()
	stopped atomic.Bool

	// Changed: the model is not what it was (drawn again).
	Changed func()
}

// Pane is a part of the call's screen.
type Pane int

const (
	None Pane = iota
	Self      // our view
	Peer      // the peer's view
	Chat      // the conversation
)

// NewCall is a call's screen, hearing the chat until Stop.
func NewCall() *Call { return NewCallWithChanges(nil) }

// NewCallWithChanges installs the callback before the first chat event.
func NewCallWithChanges(changed func()) *Call {
	c := &Call{Changed: changed}
	c.stop = api.WatchChat(chatEvents{c}).Stop
	return c
}

// Stop: the screen is no more shown.
func (c *Call) Stop() {
	c.stopped.Store(true)
	c.mu.Lock()
	stop := c.stop
	c.stop = nil
	c.mu.Unlock()
	if stop != nil {
		stop()
	}
}

type chatEvents struct{ c *Call }

func (e chatEvents) Changed() { e.c.changed() }
func (e chatEvents) Call(on bool) {
	if !on {
		e.c.local.Edit(func(string) string { return "" })
	}
	e.c.changed()
}

func (c *Call) changed() {
	if f := c.Changed; f != nil && !c.stopped.Load() {
		f()
	}
}

// Tap: a view tapped. Its menu opens, its first item chosen; a tap with a
// menu open (not on an item) closes it.
func (c *Call) Tap(p Pane) {
	c.mu.Lock()
	if c.open != None || (p != Self && p != Peer) {
		c.open = None
	} else {
		c.open, c.cur = p, 0
	}
	c.mu.Unlock()
	c.changed()
}

// Pane is the view whose menu is open (None: none).
func (c *Call) Pane() Pane {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.open
}

// Open opens the menu of view p (our view's or the peer's), its first item
// chosen, whichever was open (the arrows: ← ours, → the peer's); None
// closes it.
func (c *Call) Open(p Pane) {
	c.mu.Lock()
	if p != Self && p != Peer {
		p = None
	}
	// Rendering the home screen also closes this menu. Repeating an
	// already-applied close must not enqueue another render.
	if c.open == p {
		c.mu.Unlock()
		return
	}
	c.open, c.cur = p, 0
	c.mu.Unlock()
	c.changed()
}

// Menu is the open menu: whose view's, its items and the one chosen
// (None: no menu open).
func (c *Call) Menu() (p Pane, items []menus.Item, cur int) {
	c.mu.Lock()
	p, cur = c.open, c.cur
	c.mu.Unlock()
	if p == None {
		return None, nil, 0
	}
	items = callMenu(p == Peer)
	return p, items, nearest(items, min(cur, max(0, len(items)-1)))
}

func callMenu(peer bool) []menus.Item {
	s, err := menus.CallMenu(peer)
	var items []menus.Item
	if err != nil || json.Unmarshal([]byte(s), &items) != nil {
		return nil
	}
	return items
}

// Up and Down move the chosen item of the open menu (not past its ends).
func (c *Call) Up()   { c.move(-1) }
func (c *Call) Down() { c.move(1) }

func (c *Call) move(d int) {
	p, items, cur := c.Menu()
	if p == None || len(items) == 0 {
		return
	}
	c.mu.Lock()
	c.cur = step(items, cur, d) // as every menu's: no further than its ends
	c.mu.Unlock()
	c.changed()
}

// Do does item i of the open menu (Enter, a tap on it); the menu closes,
// as every view's menu does.
func (c *Call) Do(i int) {
	p, items, _ := c.Menu()
	c.mu.Lock()
	c.open = None
	c.mu.Unlock()
	if p != None && i >= 0 && i < len(items) {
		menus.CallMenuDo(items[i].Key)
	}
	c.changed()
}

// Close closes the open menu.
func (c *Call) Close() { c.Open(None) }

// Turn turns the switch key of a view's menu where it stands (a caption's
// A or V, a native sheet's switch): the menu stays as it is.
func (c *Call) Turn(key string) {
	menus.CallMenuDo(key)
	c.changed()
}

// On reports whether the switch key of a view's menu is on.
func (c *Call) On(key string) bool { return actions.CallMedia().On(key) }

// Caption is what stands under a view now.
func (c *Call) Caption(peer bool) Caption { return captionOf(api.FiguresOf(peer), peer) }

// Ping is the peer's route and the time there and back now.
func (c *Call) Ping() Ping { return pingOf(api.PeerPath(), api.PeerLatency()) }

// Peer is who the call is with (a zero Peer before any call).
func (c *Call) Peer() api.Peer {
	var out api.Peer
	if s, err := api.CallPeer(); err == nil && s != "" {
		json.Unmarshal([]byte(s), &out)
	}
	return out
}

// Answer is shared by the desktop and terminal ring controls. Mobile
// CallKit has its own early-answer path.
func Answer(yes, ghost bool) {
	actions.Current().Answer(yes, ghost)
}

// HangUp ends the call, or cancels the one being dialled.
func (c *Call) HangUp() { actions.Current().HangUp() }

// Dialing is where the call being dialled is (false: none is).
func (c *Call) Dialing() (Dial, bool) { return dialing() }

func dialing() (Dial, bool) {
	var d api.Dial
	s, err := api.Dialing()
	if err != nil || s == "" || json.Unmarshal([]byte(s), &d) != nil {
		return Dial{}, false
	}
	return dialOf(d), true
}

// Messages is the conversation now.
func (c *Call) Messages() []Line {
	ms := api.Messages()
	out := make([]Line, len(ms))
	for i, m := range ms {
		out[i] = lineOf(m)
	}
	return out
}

func (c *Call) conversation() *session.Calls {
	if state := session.Current(); state != nil {
		return state
	}
	return &c.local
}

// FileAct does act (FileAccept, FileDecline, FileCancel) to the file of a
// line: ours (local) or the peer's; false: nothing to do it to now.
func (c *Call) FileAct(local bool, act string) bool {
	switch act {
	case FileAccept:
		return !local && api.ChatAcceptFile()
	case FileDecline:
		return !local && api.ChatDeclineFile()
	case FileCancel:
		return api.ChatCancelFile(local)
	}
	return false
}

// Input is the line being typed; CanSend: there is a peer to send it to.
func (c *Call) Input() (text string, canSend bool) {
	return c.conversation().Draft().Text, api.ChatConnected()
}

// Placeholder is what the empty line reads.
func (c *Call) Placeholder() string { return lang.T(lang.ChatMessage) }

// SetInput is the line as typed now (a native field's).
func (c *Call) SetInput(s string) {
	c.conversation().Edit(func(string) string { return s })
	c.changed()
}

// Type adds a letter to the line (not a control: no letter), Backspace
// takes the last away.
func (c *Call) Type(r rune) {
	if r < 0x20 || unicode.IsControl(r) {
		return
	}
	c.conversation().Edit(func(text string) string { return text + string(r) })
	c.changed()
}

func (c *Call) Backspace() {
	c.conversation().Edit(func(text string) string {
		if rs := []rune(text); len(rs) > 0 {
			return string(rs[:len(rs)-1])
		}
		return text
	})
	c.changed()
}

// Send sends the line, which is then empty: a file's path (FilePath) sends
// the file. Nothing is sent while there is no peer (or a file is on its
// way), the line kept; nor nothing but spaces.
func (c *Call) Send() {
	state := c.conversation()
	draft := state.Draft()
	text := strings.TrimSpace(draft.Text)
	if text == "" {
		return
	}
	if path, ok := FilePath(text); ok {
		if !api.ChatSendFile(path) {
			return
		}
	} else if !api.ChatSend(text) {
		return
	}
	state.Sent(draft)
	c.changed()
}

// Paste: text pasted (or a file dropped) on the line. A file's path sends
// the file; other text joins the line, its line breaks spaces. Nothing
// while there is no peer.
func (c *Call) Paste(text string) {
	text = strings.TrimSpace(text)
	if text == "" || !api.ChatConnected() {
		return
	}
	if path, ok := FilePath(text); ok && api.ChatSendFile(path) {
		c.changed()
		return
	}
	c.conversation().Edit(func(existing string) string { return existing + strings.ReplaceAll(text, "\n", " ") })
	c.changed()
}

// FilePath resolves text that a terminal inserts when a file is dragged
// onto it, or that is typed or pasted as a path, to an existing regular
// file (its absolute path). Terminals differ: macOS Terminal and iTerm2
// escape spaces and special characters with backslashes ("My\ File.txt")
// and append a space, others quote the path or paste a file:// URI.
func FilePath(text string) (string, bool) {
	path := strings.TrimSpace(text)
	if len(path) >= 2 && (path[0] == '"' || path[0] == '\'') && path[len(path)-1] == path[0] {
		path = path[1 : len(path)-1]
	} else if strings.Contains(path, "\\") {
		var b strings.Builder
		escaped := false
		for _, r := range path {
			if r == '\\' && !escaped {
				escaped = true
				continue
			}
			escaped = false
			b.WriteRune(r)
		}
		path = b.String()
	}
	if strings.HasPrefix(path, "file://") {
		if parsed, err := url.Parse(path); err == nil {
			if decoded, err := url.PathUnescape(parsed.Path); err == nil {
				path = decoded
			}
		}
	}
	if path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, strings.TrimPrefix(path, "~"))
		}
	}
	if path == "" {
		return "", false
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	if st, err := os.Stat(abs); err != nil || !st.Mode().IsRegular() {
		return "", false
	}
	return abs, true
}

// SendFile sends the file at path (absolute), its progress and its end in
// the chat; false: no peer, or a file is being sent.
func (c *Call) SendFile(path string) bool {
	ok := api.ChatSendFile(path)
	c.changed()
	return ok
}

// Rect is a pane's place: from its top left corner, its size.
type Rect struct{ X, Y, W, H int }

// Layout is where a call's panes stand on a screen, one after another: our
// view, the peer's, the chat; top to bottom on a screen held upright,
// left to right on one wider than tall (Across). When all of them fit,
// the screen is theirs, the chat's what the views leave; when they do not,
// the chat is as long as the screen less a view (the screen itself, when
// a view and the chat do not fit either), and the screen scrolls a whole
// pane at a time, along the way they stand: Stops are where it rests
// (Snap).
type Layout struct {
	Panes  [3]Rect // Self, Peer, Chat (Pane-1)
	Across bool    // the panes stand left to right, the screen scrolls sideways
	Length int     // all of them, along the way they stand
	Stops  []int   // the scroll's resting offsets; one: no scroll
}

// LayoutCall lays a call's panes out on a screen w x h: each view in the
// shape people are shown in (look.FaceShape; its own: a square, as a window's
// views are, at most), the chat at least chatMin long, gap between them.
// pair: a tablet's, as Say's window: the views side by side
// on top, the chat across both under them, one screen.
func LayoutCall(w, h, chatMin, gap int, pair bool) Layout {
	ratio, _ := look.FaceShape(1, 0)
	if pair {
		video := min((w-gap)/2, int(float64(h-gap-chatMin)*ratio))
		left, tall := (w-2*video-gap)/2, int(float64(video)/ratio)
		return Layout{
			Panes:  [3]Rect{{left, 0, video, tall}, {left + video + gap, 0, video, tall}, {left, tall + gap, 2*video + gap, h - tall - gap}},
			Length: h,
			Stops:  []int{0},
		}
	}
	l := Layout{Across: w > h}
	long, cross := h, w
	if l.Across {
		long, cross = w, h
	}
	video := int(float64(cross) / ratio) // a view along the way they stand
	if l.Across {
		video = min(int(float64(cross)*ratio), long)
	}
	chat := long - 2*video - 2*gap
	if chat < chatMin { // no room for all: one view leaves
		chat = long - video - gap
		if chat < chatMin { // nor for a view and the chat: a pane a screen
			chat = long
		}
	}
	at := 0
	for i, n := range []int{video, video, chat} {
		l.Panes[i] = Rect{0, at, cross, n}
		if l.Across {
			l.Panes[i] = Rect{at, 0, n, cross}
		}
		at += n + gap
	}
	l.Length = at - gap
	last := max(0, l.Length-long)
	for _, at := range []int{0, video + gap, 2 * (video + gap)} {
		stop := min(at, last)
		if n := len(l.Stops); n == 0 || l.Stops[n-1] != stop {
			l.Stops = append(l.Stops, stop)
		}
		if stop == last {
			break
		}
	}
	return l
}

// SnapShare: a drag shorter than this share of the way to the next stop
// goes back where it began; a longer one goes on to that stop.
const SnapShare = 0.25

// Snap is where a scroll comes to rest: dragged from the offset from (a
// stop) to to. Not far: back to from; far: the stop nearest to to past
// from in the drag's direction.
func (l Layout) Snap(from, to int) int {
	if len(l.Stops) == 0 {
		return 0
	}
	from = l.nearest(from)
	next, best := -1, -1
	for _, s := range l.Stops {
		if (to > from && s > from) || (to < from && s < from) {
			if next < 0 || abs(s-from) < abs(next-from) {
				next = s
			}
			if best < 0 || abs(s-to) < abs(best-to) {
				best = s
			}
		}
	}
	if next < 0 || float64(abs(to-from)) < SnapShare*float64(abs(next-from)) {
		return from
	}
	return best
}

func (l Layout) nearest(at int) int {
	best := l.Stops[0]
	for _, s := range l.Stops {
		if abs(s-at) < abs(best-at) {
			best = s
		}
	}
	return best
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
