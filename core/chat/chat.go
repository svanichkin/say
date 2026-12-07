// Package chat is a call's chat: the conversation (what was written either
// way, and the files' entries, updated in place while they go), the call's
// handlers that send to the peer, and the progress of a file sent or
// received. The network writes here; a screen draws Messages and is told
// of changes (Watch) and of a call's chat beginning and ending (OnCall).
// No screen is imported here.
package chat

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/svanichkin/say/lang"
)

// Message is one entry of the conversation: Local, ours.
type Message struct {
	Text  string
	Local bool
}

var state struct {
	sync.RWMutex
	messages []Message
	// A file being sent and one being received each show their progress
	// in a chat entry that is updated in place (see liveEntry).
	sending   liveEntry
	receiving liveEntry
	onText    func(string)
	onFile    func(string)
}

// liveEntry is a chat entry updated in place: a file transfer's progress,
// replaced by its result when it ends.
type liveEntry struct {
	active bool
	idx    int // 1-based index into state.messages; 0: not shown yet
	rate   transferRate
}

var (
	watchMu      sync.Mutex
	watchers     = map[*func()]struct{}{}
	callWatchers = map[*func(bool)]struct{}{}
)

// Watch tells f, until stop, when the conversation changed (a screen draws
// it anew): each screen showing it watches it.
func Watch(f func()) (stop func()) {
	p := &f
	watchMu.Lock()
	watchers[p] = struct{}{}
	watchMu.Unlock()
	return func() {
		watchMu.Lock()
		delete(watchers, p)
		watchMu.Unlock()
	}
}

// WatchCall tells f, until stop, when a call's chat begins (true) or ends
// (false): each screen showing the chat watches it.
func WatchCall(f func(on bool)) (stop func()) {
	p := &f
	watchMu.Lock()
	callWatchers[p] = struct{}{}
	watchMu.Unlock()
	return func() {
		watchMu.Lock()
		delete(callWatchers, p)
		watchMu.Unlock()
	}
}

func changed() {
	watchMu.Lock()
	fs := make([]func(), 0, len(watchers))
	for p := range watchers {
		fs = append(fs, *p)
	}
	watchMu.Unlock()
	for _, f := range fs {
		f()
	}
}

// SetActions installs the call's handlers: a message and a file to the
// peer (nil, nil: the call is over). A call's chat begins empty and is
// gone as the call ends: nothing of it is kept.
func SetActions(onText, onFile func(string)) {
	state.Lock()
	// Nothing of a conversation is kept: it begins empty with its call and
	// goes as the call ends (in memory only, never on disk).
	if (onText != nil) != (state.onText != nil) {
		state.messages = nil
	}
	state.onText, state.onFile = onText, onFile
	if onText == nil {
		state.sending = liveEntry{}
		state.receiving = liveEntry{}
	}
	state.Unlock()
	watchMu.Lock()
	fs := make([]func(bool), 0, len(callWatchers))
	for p := range callWatchers {
		fs = append(fs, *p)
	}
	watchMu.Unlock()
	for _, f := range fs {
		f(onText != nil)
	}
	changed()
}

// Connected reports whether a call's peer can receive chat messages.
func Connected() bool {
	state.RLock()
	defer state.RUnlock()
	return state.onText != nil
}

// Add appends a message to the conversation.
func Add(text string, local bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	state.Lock()
	appendLocked(Message{Text: text, Local: local})
	state.Unlock()
	changed()
}

// SendText sends text to the peer and shows it as ours; false: no call (it
// is not sent).
func SendText(text string) bool {
	state.RLock()
	onText := state.onText
	state.RUnlock()
	if onText == nil {
		return false
	}
	go onText(text)
	Add(text, true)
	return true
}

// SendFile starts sending the file at path (absolute) to the peer; false:
// no call, or a file is being sent (one at a time: noted in the chat).
func SendFile(path string) bool {
	state.Lock()
	onFile := state.onFile
	if onFile == nil {
		state.Unlock()
		return false
	}
	if state.sending.active {
		appendLocked(Message{Text: lang.T(lang.WaitFile, filepath.Base(path)), Local: true})
		state.Unlock()
		changed()
		return false
	}
	state.sending = liveEntry{active: true}
	state.Unlock()
	go onFile(path)
	changed()
	return true
}

// Messages is the conversation now (a copy).
func Messages() []Message {
	state.RLock()
	defer state.RUnlock()
	return append([]Message(nil), state.messages...)
}

// historyLimit is how many chat entries are kept.
const historyLimit = 500

// Attach is the sign before the line being typed where a file can be
// chosen to send (the window's, a phone's): a paperclip, the font's own.
const Attach = "📎"

// appendLocked adds an entry, dropping the oldest beyond the limit (and
// keeping the live entries pointing at theirs).
func appendLocked(m Message) {
	state.messages = append(state.messages, m)
	if drop := len(state.messages) - historyLimit; drop > 0 {
		state.messages = append([]Message(nil), state.messages[drop:]...)
		for _, e := range []*liveEntry{&state.sending, &state.receiving} {
			e.idx = max(0, e.idx-drop)
		}
	}
}

// setLiveLocked shows text in e's chat entry, adding the entry if needed.
func setLiveLocked(e *liveEntry, local bool, text string) {
	if e.idx > 0 && e.idx <= len(state.messages) {
		state.messages[e.idx-1].Text = text
		return
	}
	appendLocked(Message{Text: text, Local: local})
	e.idx = len(state.messages)
}

// progressText describes a transfer in progress: how much of how much, the
// percentage and the current speed.
func progressText(verb, name string, done, total int64, rate *transferRate) string {
	pct := int64(0)
	if total > 0 {
		pct = done * 100 / total
	}
	text := fmt.Sprintf("%s %s  %s / %s  %d%%", verb, filepath.Base(name), FormatBytes(done), FormatBytes(total), pct)
	if speed := rate.observe(done, time.Now()); speed > 0 {
		text += "  " + FormatByteRate(speed)
	}
	return text
}

// SetTransferProgress shows the progress of the file being sent in its chat
// entry on our side.
func SetTransferProgress(name string, sent, total int64) {
	state.Lock()
	setLiveLocked(&state.sending, true, progressText(lang.T(lang.Sending), name, sent, total, &state.sending.rate))
	state.Unlock()
	changed()
}

// SetTransferStatus shows a status of the file being sent (e.g. waiting for
// the peer's confirmation) in its chat entry.
func SetTransferStatus(text string) {
	state.Lock()
	setLiveLocked(&state.sending, true, text)
	state.Unlock()
	changed()
}

// FinishTransfer replaces the sent file's entry with the result; another
// file can be sent after it.
func FinishTransfer(text string) {
	state.Lock()
	setLiveLocked(&state.sending, true, text)
	state.sending = liveEntry{}
	state.Unlock()
	changed()
}

// SetReceiveProgress shows an incoming file's progress in its chat entry on
// the peer's side; FinishReceive replaces it with the result.
func SetReceiveProgress(name string, received, total int64) {
	state.Lock()
	state.receiving.active = true
	setLiveLocked(&state.receiving, false, progressText(lang.T(lang.Receiving), name, received, total, &state.receiving.rate))
	state.Unlock()
	changed()
}

// FinishReceive replaces the incoming file's entry with the result, or adds
// it as a new entry if there is none.
func FinishReceive(text string) {
	state.Lock()
	setLiveLocked(&state.receiving, false, text)
	state.receiving = liveEntry{}
	state.Unlock()
	changed()
}

// TransferSummary describes a finished transfer for its chat entry:
// size, average speed and time.
func TransferSummary(size int64, elapsed time.Duration) string {
	text := FormatBytes(size)
	if elapsed > 0 && size > 0 {
		text += ", " + FormatByteRate(float64(size)/elapsed.Seconds()) + ", " + elapsed.Round(100*time.Millisecond).String()
	}
	return text
}
