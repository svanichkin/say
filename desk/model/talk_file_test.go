package model

import (
	"slices"
	"strings"
	"testing"

	"github.com/svanichkin/saycore/api"
)

// A file's line does what can be done now: the peer's offer taken or
// declined, a file going stopped; nothing once it is over. Its words tell
// who declined or stopped it.
func TestFileLineActs(t *testing.T) {
	keys := func(l Line) []string {
		var ks []string
		for _, a := range l.Acts {
			ks = append(ks, a.Key)
		}
		return ks
	}
	for _, c := range []struct {
		state string
		local bool
		want  []string
	}{
		{api.FileOffered, false, []string{FileAccept, FileDecline}},
		{api.FileReceiving, false, []string{FileCancel}},
		{api.FileAsking, true, []string{FileCancel}},
		{api.FileSending, true, []string{FileCancel}},
		{api.FileConfirming, true, nil},
		{api.FileReceived, false, nil},
		{api.FileDeclined, false, nil},
		{api.FileCancelled, true, nil},
	} {
		l := lineOf(api.Message{Local: c.local, File: &api.File{Name: "a.pdf", State: c.state, Total: 2048}})
		if got := keys(l); !slices.Equal(got, c.want) {
			t.Errorf("%s (ours %v): %v, want %v", c.state, c.local, got, c.want)
		}
		if !strings.Contains(l.Text, "a.pdf") {
			t.Errorf("%s: %q names no file", c.state, l.Text)
		}
	}
	ours := fileText(api.File{Name: "a.pdf", State: api.FileDeclined}, false)
	theirs := fileText(api.File{Name: "a.pdf", State: api.FileDeclined, AtPeer: true}, true)
	if ours == theirs {
		t.Errorf("declined by whom: %q", ours)
	}
	if !strings.Contains(fileText(api.File{Name: "a.pdf", State: api.FileOffered, Total: 2048}, false), "2.0 kB") {
		t.Error("an offer without its size")
	}
	a := Line{Text: "x", Acts: []Act{{FileCancel, "Cancel"}}}
	if !a.Same(a) || a.Same(Line{Text: "x"}) || !SameLines([]Line{a}, []Line{a}) {
		t.Error("lines compared wrong")
	}
}

func TestFileQueueActionsAndResumeConsent(t *testing.T) {
	queued := fileActs(api.File{QueueID: 92, State: api.FileWaiting}, true)
	if len(queued) != 1 || queued[0].Key != "cancel:92" {
		t.Fatal(queued)
	}
	for _, verified := range []bool{false, true} {
		acts := fileActs(api.File{State: api.FileOffered, Verified: verified}, false)
		if (len(acts) == 3 && acts[1].Key == FileResume) != verified {
			t.Fatal(verified, acts)
		}
	}
}
