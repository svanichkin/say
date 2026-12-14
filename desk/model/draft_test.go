package model

import (
	"github.com/svanichkin/say/internal/session"
	"testing"
)

func TestChatDraftSwitch(t *testing.T) {
	var calls session.Calls
	t.Cleanup(session.Bind(&calls))
	calls.Starting("A")
	calls.Started("A")
	first := NewCall()
	first.SetInput("Привет")
	first.Type('!')
	first.Stop()
	old := calls.Draft()
	second := NewCall()
	defer second.Stop()
	if text, _ := second.Input(); text != "Привет!" {
		t.Fatalf("remount: %q", text)
	}
	second.Backspace()
	calls.Sent(old)
	if text, _ := second.Input(); text != "Привет" {
		t.Fatalf("lost edit: %q", text)
	}
	calls.End("A")
	if text, _ := second.Input(); text != "" {
		t.Fatalf("retained after end: %q", text)
	}
	calls.Starting("A")
	calls.Started("A")
	second.SetInput("Привет")
	second.Type('!')
	calls.Sent(old)
	if text, _ := second.Input(); text != "Привет!" {
		t.Fatalf("old send affected new call: %q", text)
	}
	calls.Starting("B")
	calls.Started("B")
	if text, _ := second.Input(); text != "" {
		t.Fatalf("draft leaked: %q", text)
	}
}
