package ui

import (
	"github.com/svanichkin/say/desk/model"
	"github.com/svanichkin/say/keys"
	"github.com/svanichkin/say/look"
	"github.com/svanichkin/saycore/api"
	"strings"
	"sync"
	"time"
)

// The chat's input line is the call's model's (callView: what is typed,
// sending it, a file's path or one pasted sending the file); here only its
// cursor's blink. The conversation itself, sending and the files' progress
// are the core's (api.Messages).
var chatState struct {
	sync.RWMutex
	typedAt time.Time // last edit; the cursor stays solid right after typing
}

func init() {
	api.WatchChat(chatWatch{}) // for as long as Say runs
}

// chatWatch is the window's (and the terminal's) watch of the chat (api).
type chatWatch struct{}

func (chatWatch) Changed() { RequestRedraw() }

func (chatWatch) Call(on bool) {
	if on {
		if f := showWindow.get(); f != nil {
			f() // a call begins: a hidden window comes back (a peer of 14-16 does not ring)
		}
	}
}

// cursorBlinkPeriod is one on or off phase of the input cursor.
const cursorBlinkPeriod = 530 * time.Millisecond

// blinkEpoch is where the cursor's blink counts from until something is
// typed: from the zero time the span overflows and stays put, and the
// cursor would not blink.
var blinkEpoch = time.Now()

// noteTyped restarts the cursor's blink: shown while keys are pressed.
func noteTyped() {
	chatState.Lock()
	chatState.typedAt = time.Now()
	chatState.Unlock()
}

// inputCursor is the input's cursor as its blink is now: the chat's and a
// menu field's ("▏", a block in the window; a space when off).
func inputCursor() string {
	if !inputCursorVisible(time.Now()) {
		return " "
	}
	if framed() {
		return "█"
	}
	return "▏"
}

// inputCursorVisible reports the blink phase of the input cursor at now.
func inputCursorVisible(now time.Time) bool {
	chatState.RLock()
	from := chatState.typedAt
	chatState.RUnlock()
	if from.IsZero() {
		from = blinkEpoch
	}
	return (now.Sub(from)/cursorBlinkPeriod)%2 == 0
}

func chatKey(r rune) {
	if _, on := joinShown(); on { // Enter: the menu at once
		if r == '\r' || r == '\n' {
			JoinOver()
		}
		return
	}
	if HomeShown() {
		homeKey(r)
		return
	}
	if statusKey(r) {
		return // the status screen's items: a dial's x, a ringing call's ✓ and x (ring.go)
	}
	if api.ChatConnected() && callKey(r) {
		return // the windows and their menus (callkeys.go)
	}
	if keys.Special(r) {
		return // not text
	}
	if !api.ChatConnected() {
		return
	}
	noteTyped()
	switch r {
	case '\r', '\n':
		callView().Send()
	case 0x7f, 0x08:
		callView().Backspace()
	default:
		callView().Type(r)
	}
}

func chatPaste(s string) {
	s = strings.TrimSpace(s)
	if s == "" {
		return
	}
	if HomeShown() {
		homePaste(s)
		return
	}
	noteTyped()
	callView().Paste(s)
}

// chatActAt is where an act of a file's line is in the chat (its row,
// first column and width in cells), the line's side and the act's key
// (model.FileAccept and the others).
type chatActAt struct {
	row, col, cols int
	local          bool
	key            string
}

// chatActs are the file lines' acts as last drawn.
var chatActs struct {
	sync.Mutex
	at []chatActAt
}

func setChatActs(at []chatActAt) {
	chatActs.Lock()
	chatActs.at = at
	chatActs.Unlock()
}

// chatActGap is the cells between two acts on a line.
const chatActGap = 3

// chatActMark is an act's mark and its colour: ✓ green takes the file,
// x red (an x with words) declines or stops it (CLAUDE.md, Интерфейс 7).
func chatActMark(key string) (string, [3]int) {
	if key == model.FileAccept || key == model.FileResume {
		return "✓", look.Green
	}
	return "x", look.Red
}

// chatActsText is the acts as their line reads.
func chatActsText(acts []model.Act) string {
	parts := make([]string, len(acts))
	for i, a := range acts {
		mark, _ := chatActMark(a.Key)
		parts[i] = mark + " " + a.Text
	}
	return strings.Join(parts, strings.Repeat(" ", chatActGap))
}

// chatActAtCell is the act at the cell col, row (1-based); false: none.
func chatActAtCell(col, row int) (chatActAt, bool) {
	chatActs.Lock()
	defer chatActs.Unlock()
	for _, a := range chatActs.at {
		if row == a.row && col >= a.col && col < a.col+a.cols {
			return a, true
		}
	}
	return chatActAt{}, false
}

// chatActClick does the act of a file's line clicked; false: not on one.
func chatActClick(col, row int) bool {
	a, ok := chatActAtCell(col, row)
	if !ok {
		return false
	}
	callView().FileAct(a.local, a.key)
	return true
}

// chatAttachAt is where the window's paperclip is (its row, first column
// and width in cells; 0 wide: none), as last drawn.
var chatAttachAt struct {
	sync.Mutex
	row, col, cols int
}

// attachSign is the sign before the line being typed where a file can be
// chosen to send (the window's): a paperclip, the font's own.
const attachSign = "📎"

func setChatAttach(row, col, cols int) {
	chatAttachAt.Lock()
	chatAttachAt.row, chatAttachAt.col, chatAttachAt.cols = row, col, cols
	chatAttachAt.Unlock()
}

// chatFrameAt is the chat's frame's cells (its lines and the line typed in,
// 1-based), as last drawn; 0 wide: none.
var chatFrameAt struct {
	sync.Mutex
	top, left, cols, rows int
}

func setChatFrame(top, left, cols, rows int) {
	chatFrameAt.Lock()
	chatFrameAt.top, chatFrameAt.left, chatFrameAt.cols, chatFrameAt.rows = top, left, cols, rows
	chatFrameAt.Unlock()
}

// TypedAt reports whether the cell col, row (1-based), just clicked, is
// on a line typed in: the call's chat (not its paperclip), no menu taking
// the keys; or the menu's field the click chose. A phone brings its
// keyboard up there (gui.Input.Typed).
func TypedAt(col, row int) bool {
	if homeFieldChosen() {
		return true
	}
	chatFrameAt.Lock()
	top, left, cols, rows := chatFrameAt.top, chatFrameAt.left, chatFrameAt.cols, chatFrameAt.rows
	chatFrameAt.Unlock()
	chatAttachAt.Lock()
	clip := chatAttachAt.cols > 0 && row == chatAttachAt.row && col >= chatAttachAt.col && col < chatAttachAt.col+chatAttachAt.cols
	chatAttachAt.Unlock()
	_, act := chatActAtCell(col, row)
	return api.ChatConnected() && !menuOpen() && !clip && !act && cols > 0 &&
		row >= top && row < top+rows && col >= left && col < left+cols
}

// chatAttachClick opens the system's chooser on a click on the paperclip,
// the file chosen sent to the peer; false: not on it.
func chatAttachClick(col, row int) bool {
	chatAttachAt.Lock()
	on := chatAttachAt.cols > 0 && row == chatAttachAt.row && col >= chatAttachAt.col && col < chatAttachAt.col+chatAttachAt.cols
	chatAttachAt.Unlock()
	choose := chooser()
	if !on || choose == nil {
		return false
	}
	choose("", func(path string) { callView().SendFile(path) })
	return true
}
