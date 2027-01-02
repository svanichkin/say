package model

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/saycore/api"
)

// What the core tells of a call made and of the chat, in Say's words.

// Dial is where a call made is: Head what happens (Dialing, Line busy),
// Target the peer as shown, Detail the step's own (it rings there, the
// reason it failed, when it is tried again; lines of their own).
type Dial struct {
	Head   string `json:"head"`
	Target string `json:"target,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// Text is all of it, a line each.
func (d Dial) Text() string {
	var lines []string
	for _, l := range []string{d.Head, d.Target, d.Detail} {
		if l != "" {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}

func dialOf(d api.Dial) Dial {
	say := func(head, detail string) Dial { return Dial{Head: head, Target: d.Target, Detail: detail} }
	switch d.Step {
	case api.DialCalling:
		if d.Attempt <= 1 {
			return say(lang.T(lang.Dialing), lang.T(lang.Punching))
		}
		return say(lang.T(lang.Redial), lang.T(lang.Attempt, d.Attempt))
	case api.DialRinging:
		return say(lang.T(lang.Dialing), lang.T(lang.RingingThere))
	case api.DialConnected:
		return say(lang.T(lang.Uplink), lang.T(lang.Handshake))
	case api.DialLost:
		return say(lang.T(lang.SignalLost), lang.T(lang.Rerouting))
	case api.DialBusy:
		return say(lang.T(lang.LineBusy), lang.T(lang.BusyRetry, d.Retry))
	case api.DialFailed:
		if d.Retry > 0 {
			return say(lang.T(lang.NoCarrier), d.Reason+"\n"+lang.T(lang.Retry, d.Retry))
		}
		return say(lang.T(lang.NoCarrier), d.Reason)
	case api.DialIncompatible:
		theirs, ours := d.PeerApp, d.OurApp
		if theirs == "" {
			theirs = lang.T(lang.OlderVersion)
		}
		if ours == "" {
			ours = lang.T(lang.ThisVersion)
		}
		return Dial{Head: strings.Join([]string{lang.T(lang.Mismatch), lang.T(lang.PeerRuns, theirs, d.PeerProto),
			lang.T(lang.YouRun, ours, d.OurProto), lang.T(lang.PatchBoth)}, "\n")}
	}
	return Dial{}
}

// Line is an entry of the conversation as it reads: Local, ours.
type Line struct {
	Text  string `json:"text"`
	Local bool   `json:"local,omitempty"`
	// Acts: what can be done with a file's line now (Call.FileAct with
	// its Key and the line's Local): take or decline one offered, stop one
	// going either way.
	Acts []Act `json:"acts,omitempty"`
}

// Act is a thing a file's line does: Key (FileAccept and the others), its
// words.
type Act struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

// Same reports whether two lines read and do the same (a screen draws one
// anew only when it does not).
func (l Line) Same(o Line) bool {
	return l.Text == o.Text && l.Local == o.Local && slices.Equal(l.Acts, o.Acts)
}

// SameLines reports whether two conversations read and do the same.
func SameLines(a, b []Line) bool { return slices.EqualFunc(a, b, Line.Same) }

// A file's line's acts (Act.Key).
const (
	FileResume  = "resume"
	FileAccept  = "accept"  // the peer's file offered: take it
	FileDecline = "decline" // the peer's file offered: no
	FileCancel  = "cancel"  // a file going (ours offered or sent, theirs coming): stop it
)

func lineOf(m api.Message) Line {
	l := Line{Text: m.Text, Local: m.Local}
	switch {
	case m.File != nil:
		l.Text = fileText(*m.File, m.Local)
		l.Acts = fileActs(*m.File, m.Local)
	case m.Note != nil:
		l.Text = noteText(*m.Note)
	}
	return l
}

// fileActs are what a file's line does now: an offer of the peer's taken
// or declined, a file going stopped.
func fileActs(f api.File, ours bool) []Act {
	act := func(key string, k lang.Key) Act { return Act{Key: key, Text: lang.T(k)} }
	switch {
	case ours && f.State == api.FileWaiting && f.QueueID != 0:
		return []Act{act(fmt.Sprintf("cancel:%d", f.QueueID), lang.FileStop)}
	case !ours && f.State == api.FileOffered && f.Verified:
		return []Act{act(FileAccept, lang.FileTake), act(FileResume, lang.FileResume), act(FileDecline, lang.FileDecline)}
	case !ours && f.State == api.FileOffered:
		return []Act{act(FileAccept, lang.FileTake), act(FileDecline, lang.FileDecline)}
	case !ours && f.State == api.FileReceiving, ours && (f.State == api.FileAsking || f.State == api.FileSending):
		return []Act{act(FileCancel, lang.FileStop)}
	}
	return nil
}

func fileText(f api.File, ours bool) string {
	switch f.State {
	case api.FileWaiting:
		return lang.T(lang.WaitFile, f.Name)
	case api.FileOffered:
		text := lang.T(lang.FileOffer, f.Name, formatBytes(f.Total))
		if f.Legacy {
			text += " · " + lang.T(lang.FileLegacy)
		}
		return text
	case api.FileAsking:
		text := lang.T(lang.FileAsking, f.Name, formatBytes(f.Total))
		if f.Legacy {
			text += " · " + lang.T(lang.FileLegacy)
		}
		return text
	case api.FileDeclined:
		if f.AtPeer {
			return lang.T(lang.FilePeerDeclined, f.Name)
		}
		return lang.T(lang.FileDeclined, f.Name)
	case api.FileCancelled:
		if f.AtPeer {
			return lang.T(lang.FilePeerStopped, f.Name)
		}
		return lang.T(lang.FileStopped, f.Name)
	case api.FileSending:
		return progressText(lang.T(lang.Sending), f)
	case api.FileReceiving:
		return progressText(lang.T(lang.Receiving), f)
	case api.FileConfirming:
		return lang.T(lang.AwaitConfirm, f.Name)
	case api.FileSent:
		return lang.T(lang.Sent, f.Name, summary(f))
	case api.FileUnconfirmed:
		return lang.T(lang.Unconfirmed, lang.T(lang.Sent, f.Name, summary(f)))
	case api.FileReceived:
		return lang.T(lang.Received, f.Name, summary(f))
	case api.FileInterrupted:
		return lang.T(lang.RxInterrupted, f.Name)
	}
	why := f.Reason
	if why == api.FileNotRegular {
		why = lang.T(lang.NotRegular)
	}
	if f.AtPeer {
		why = lang.T(lang.PeerSaid, why)
	}
	if ours {
		return lang.T(lang.TxFailed, f.Name, why)
	}
	return lang.T(lang.RxFailed, f.Name, why)
}

func noteText(n api.Note) string {
	arg := func(i int) string {
		if i < len(n.Args) {
			return n.Args[i]
		}
		return ""
	}
	switch n.Kind {
	case api.NoteSendFailed:
		return lang.T(lang.MsgFailed, arg(0))
	case api.NoteOlderPeer:
		return lang.T(lang.LegacyPeer)
	case api.NoteUnknownCodec:
		return lang.T(lang.UnknownCodec, arg(0))
	case api.NoteCodecs:
		return lang.T(lang.Codecs, arg(0), arg(1))
	}
	return strings.Join(n.Args, " ")
}

// progressText is a transfer in progress: how much of how much, the
// percentage and the current speed.
func progressText(verb string, f api.File) string {
	pct := int64(0)
	if f.Total > 0 {
		pct = f.Done * 100 / f.Total
	}
	text := fmt.Sprintf("%s %s  %s / %s  %d%%", verb, f.Name, formatBytes(f.Done), formatBytes(f.Total), pct)
	if f.Rate > 0 {
		text += "  " + formatByteRate(f.Rate)
	}
	return text
}

// summary is a finished transfer: size, average speed and time.
func summary(f api.File) string {
	text := formatBytes(f.Total)
	if f.Seconds > 0 && f.Total > 0 {
		took := time.Duration(f.Seconds * float64(time.Second)).Round(100 * time.Millisecond)
		text += ", " + formatByteRate(float64(f.Total)/f.Seconds) + ", " + took.String()
	}
	return text
}

// formatBytes renders a size with a unit that fits it: B, kB, MB or GB
// (1024-based), with one decimal below 10 units ("3.4 MB", "512 kB").
func formatBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", max(n, 0))
	}
	value := float64(n)
	for _, unit := range []string{"kB", "MB", "GB", "TB"} {
		value /= 1024
		if value < 1024 || unit == "TB" {
			if value < 10 {
				return fmt.Sprintf("%.1f %s", value, unit)
			}
			return fmt.Sprintf("%.0f %s", value, unit)
		}
	}
	return ""
}

// formatByteRate renders a transfer speed like the call captions: Bps, kBps,
// MBps or GBps (bytes per second).
func formatByteRate(bytesPerSecond float64) string {
	if bytesPerSecond <= 0 {
		return "0 Bps"
	}
	s := formatBytes(int64(bytesPerSecond + 0.5))
	return s + "ps"
}
