package model

import (
	"testing"

	"github.com/svanichkin/saycore/api"
)

func TestDialText(t *testing.T) {
	for want, d := range map[string]api.Dial{
		"DIALING\nJordan\nPunching through the mesh": {Step: api.DialCalling, Target: "Jordan", Attempt: 1},
		"REDIAL\nJordan\nAttempt #2":                 {Step: api.DialCalling, Target: "Jordan", Attempt: 2},
		"NO CARRIER\nJordan\nno route\nRetry in 5 s": {Step: api.DialFailed, Target: "Jordan", Reason: "no route", Retry: 5},
		"PROTOCOL MISMATCH\nPeer runs Say an older version (protocol 3)\nYou run Say 4.0 (protocol 20)\nPatch both sides to the same version": {Step: api.DialIncompatible, Target: "x", PeerProto: 3, OurApp: "4.0", OurProto: 20},
	} {
		if got := dialOf(d).Text(); got != want {
			t.Errorf("%+v: %q, want %q", d, got, want)
		}
	}
}

func TestFileText(t *testing.T) {
	for _, c := range []struct {
		f    api.File
		ours bool
		want string
	}{
		{api.File{Name: "a.pdf", State: api.FileSending, Done: 3 << 20, Total: 10 << 20, Rate: 2.5 * 1024 * 1024}, true, "Sending a.pdf  3.0 MB / 10 MB  30%  2.5 MBps"},
		{api.File{Name: "a.pdf", State: api.FileSent, Total: 10 << 20, Seconds: 4.2}, true, "Sent a.pdf (10 MB, 2.4 MBps, 4.2s)"},
		{api.File{Name: "a.pdf", State: api.FileFailed, Reason: "disk full", AtPeer: true}, true, "File send failed: a.pdf: peer: disk full"},
		{api.File{Name: "a.pdf", State: api.FileFailed, Reason: api.FileNotRegular}, true, "File send failed: a.pdf: only regular files can be sent"},
		{api.File{Name: "a.pdf", State: api.FileFailed, Reason: "disk full"}, false, "File receive failed: a.pdf: disk full"},
	} {
		if got := lineOf(api.Message{File: &c.f, Local: c.ours}).Text; got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
	for n, want := range map[int64]string{0: "0 B", 512: "512 B", 1536: "1.5 kB", 500 * 1024: "500 kB", 5 << 30: "5.0 GB"} {
		if got := formatBytes(n); got != want {
			t.Errorf("formatBytes(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestNoteText(t *testing.T) {
	if got := lineOf(api.Message{Note: &api.Note{Kind: api.NoteCodecs, Args: []string{"Opus", "G722"}}}).Text; got != "Voice: you send Opus, the peer sends G722." {
		t.Errorf("%q", got)
	}
}
