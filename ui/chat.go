package ui

import (
	"github.com/svanichkin/say/api"
	"github.com/svanichkin/say/keys"
	"github.com/svanichkin/say/lang"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// The chat's input line (what is typed, its cursor) and the keys that
// write it. The conversation itself, sending and the files' progress are
// the core's (core/chat): drawn from chat.Messages.
var chatState struct {
	sync.RWMutex
	input   string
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
		return
	}
	chatState.Lock()
	chatState.input = ""
	chatState.Unlock()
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
	if HomeShown() {
		homeKey(r)
		return
	}
	if !HomeShown() && statusKey(r) {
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
	chatState.Lock()
	chatState.typedAt = time.Now()
	switch r {
	case '\r', '\n':
		line := strings.TrimSpace(chatState.input)
		chatState.input = ""
		if line != "" {
			if info, ok := droppedFile(line); ok {
				chatState.Unlock()
				if !api.ChatSendFile(info) {
					chatState.Lock()
					chatState.input = line // keep it to send later
					chatState.Unlock()
				}
				RequestRedraw()
				return
			}
			chatState.Unlock()
			if !api.ChatSend(line) {
				api.ChatNote(lang.T(lang.NotConnected))
			}
			return
		}
	case 0x7f, 0x08:
		if chatState.input != "" {
			_, n := utf8.DecodeLastRuneInString(chatState.input)
			chatState.input = chatState.input[:len(chatState.input)-n]
		}
	default:
		if r >= 0x20 && !unicode.IsControl(r) {
			chatState.input += string(r)
		}
	}
	chatState.Unlock()
	RequestRedraw()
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
	if !api.ChatConnected() {
		return
	}
	if abs, ok := droppedFile(s); ok && api.ChatSendFile(abs) {
		RequestRedraw()
		return
	}
	chatState.Lock()
	chatState.typedAt = time.Now()
	chatState.input += strings.ReplaceAll(s, "\n", " ")
	chatState.Unlock()
	RequestRedraw()
}

// droppedFile resolves text that a terminal inserts when a file is dragged
// onto it, or that is typed or pasted as a path, to an existing regular file.
// Terminals differ: macOS Terminal and iTerm2 escape spaces and special
// characters with backslashes ("My\ File.txt") and append a space, others
// quote the path or paste a file:// URI.
func droppedFile(text string) (string, bool) {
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

// chatAttachAt is where the window's paperclip is (its row, first column
// and width in cells; 0 wide: none), as last drawn.
var chatAttachAt struct {
	sync.Mutex
	row, col, cols int
}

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
	return api.ChatConnected() && !menuOpen() && !clip && cols > 0 &&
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
	choose("", func(path string) {
		api.ChatSendFile(path)
		RequestRedraw()
	})
	return true
}
