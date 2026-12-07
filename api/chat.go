package api

import (
	"encoding/json"
	"sync"

	"github.com/svanichkin/say/core/chat"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/network/tcp"
)

// The call's chat (core/chat): the conversation with the peer while the
// call lasts, a file's progress among its messages.

// Chat is what the app hears of the chat: Changed, the conversation is
// not what it was (ChatMessages again).
type Chat interface {
	Changed()
}

// Message is a line of the conversation: Local, ours.
type Message struct {
	Text  string `json:"text"`
	Local bool   `json:"local,omitempty"`
}

var (
	chatMu   sync.Mutex
	chatStop func()
)

// WatchChat tells c of the conversation's changes (nil: no more).
func WatchChat(c Chat) {
	chatMu.Lock()
	defer chatMu.Unlock()
	if chatStop != nil {
		chatStop()
		chatStop = nil
	}
	if c != nil {
		chatStop = chat.Watch(c.Changed)
	}
}

// ChatMessages is the conversation now (JSON: an array of Message).
func ChatMessages() (string, error) {
	ms := chat.Messages()
	out := make([]Message, len(ms))
	for i, m := range ms {
		out[i] = Message{Text: m.Text, Local: m.Local}
	}
	b, err := json.Marshal(out)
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
