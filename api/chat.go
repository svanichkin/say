package api

import (
	"encoding/json"

	"github.com/svanichkin/say/core/chat"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/network/tcp"
)

// The call's chat (core/chat): the conversation with the peer while the
// call lasts, a file's progress among its messages.

// Chat is what a screen hears of the chat: Changed, the conversation is
// not what it was (Messages again); Call, a call's chat begins (true: it
// starts empty) or ends (false).
type Chat interface {
	Changed()
	Call(on bool)
}

// ChatWatch is a screen's watch of the chat (WatchChat), until Stop.
type ChatWatch struct{ stop func() }

// Stop ends the watch.
func (w *ChatWatch) Stop() {
	if w != nil && w.stop != nil {
		w.stop()
		w.stop = nil
	}
}

// Message is a line of the conversation: Local, ours.
type Message struct {
	Text  string `json:"text"`
	Local bool   `json:"local,omitempty"`
}

// WatchChat tells c of the conversation's changes and of a call's chat
// beginning and ending, until Stop: every screen showing the chat
// watches it (the window, a phone's views).
func WatchChat(c Chat) *ChatWatch {
	changed, call := chat.Watch(c.Changed), chat.WatchCall(c.Call)
	return &ChatWatch{stop: func() { changed(); call() }}
}

// Messages is the conversation now.
func Messages() []Message {
	ms := chat.Messages()
	out := make([]Message, len(ms))
	for i, m := range ms {
		out[i] = Message{Text: m.Text, Local: m.Local}
	}
	return out
}

// ChatNote puts a line of Say's own in the conversation, on the peer's
// side, not sent (Not connected).
func ChatNote(text string) { chat.Add(text, false) }

// ChatMessages is the conversation now (JSON: an array of Message).
func ChatMessages() (string, error) {
	b, err := json.Marshal(Messages())
	return string(b), err
}

// ChatSend sends text to the peer, shown as ours; false: no call.
func ChatSend(text string) bool { return chat.SendText(text) }

// ChatSendFile starts sending the file at path (absolute; the app's copy:
// it is read while it goes) to the peer, its progress and its end in the
// chat; false: no call, or a file is being sent.
func ChatSendFile(path string) bool { return chat.SendFile(path) }

// SetDownloads is the folder the files received in a call's chat are
// saved in (a phone's: one its Files app shows; "": the user's Downloads).
func SetDownloads(dir string) { tcp.SetDownloads(dir) }

// ChatConnected reports whether there is a peer to write to.
func ChatConnected() bool { return chat.Connected() }

// ChatPlaceholder is what the empty line to type in reads ("Message").
func ChatPlaceholder() string { return lang.T(lang.ChatMessage) }

// ChatAttachSign is the sign before the chat's line that sends a file.
const ChatAttachSign = chat.Attach

// ChatAttachPhoto and ChatAttachFile are the attaching menu's items: a
// photo or a video from the library, a file.
func ChatAttachPhoto() string { return lang.T(lang.ChatAttachPhoto) }
func ChatAttachFile() string  { return lang.T(lang.ChatAttachFile) }
