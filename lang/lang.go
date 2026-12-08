// Package lang holds what Say's programs say of their own (the status
// screens, a call made or coming in, the files in the chat, the tray, the chat's line, the phone's
// permissions), in the language the core speaks (saycore/lang: its own
// texts, the menu's, are there; so are the languages).
package lang

import (
	"embed"
	"strings"

	core "github.com/svanichkin/saycore/lang"
)

// The texts' keys: their names in texts/<code>.json, one a language,
// English the default.
const (
	BootServer       core.Key = "BootServer"
	BootClient       core.Key = "BootClient"
	Failure          core.Key = "Failure"
	JackIn           core.Key = "JackIn"
	YggMesh          core.Key = "YggMesh"
	Peers            core.Key = "Peers"
	Face             core.Key = "Face"
	FaceSquare       core.Key = "FaceSquare"
	FaceWide         core.Key = "FaceWide"
	FaceRound        core.Key = "FaceRound"
	NodeOnline       core.Key = "NodeOnline"
	HandOver         core.Key = "HandOver"
	IncomingCall     core.Key = "IncomingCall"
	Standby          core.Key = "Standby"
	AwaitSignal      core.Key = "AwaitSignal"
	LinkActive       core.Key = "LinkActive"
	TooSmall         core.Key = "TooSmall"
	NoSignal         core.Key = "NoSignal"
	Copy             core.Key = "Copy"
	Copied           core.Key = "Copied"
	ChatMessage      core.Key = "ChatMessage"
	ChatAttachPhoto  core.Key = "ChatAttachPhoto"
	ChatAttachFile   core.Key = "ChatAttachFile"
	Stopped          core.Key = "Stopped"
	AnswerPlain      core.Key = "AnswerPlain"
	AnswerGhost      core.Key = "AnswerGhost"
	AnswerGhostToo   core.Key = "AnswerGhostToo"
	Decline          core.Key = "Decline"
	IncomingGhost    core.Key = "IncomingGhost"
	TrayOpen         core.Key = "TrayOpen"
	TrayQuit         core.Key = "TrayQuit"
	PermCamera       core.Key = "PermCamera"
	PermMicrophone   core.Key = "PermMicrophone"
	PermContacts     core.Key = "PermContacts"
	PermLocalNetwork core.Key = "PermLocalNetwork"
	Dialing          core.Key = "Dialing"
	Punching         core.Key = "Punching"
	Redial           core.Key = "Redial"
	Attempt          core.Key = "Attempt"
	Uplink           core.Key = "Uplink"
	Handshake        core.Key = "Handshake"
	SignalLost       core.Key = "SignalLost"
	Rerouting        core.Key = "Rerouting"
	LineBusy         core.Key = "LineBusy"
	BusyRetry        core.Key = "BusyRetry"
	NoCarrier        core.Key = "NoCarrier"
	Retry            core.Key = "Retry"
	RingingThere     core.Key = "RingingThere"
	Mismatch         core.Key = "Mismatch"
	PeerRuns         core.Key = "PeerRuns"
	YouRun           core.Key = "YouRun"
	PatchBoth        core.Key = "PatchBoth"
	OlderVersion     core.Key = "OlderVersion"
	ThisVersion      core.Key = "ThisVersion"
	LegacyPeer       core.Key = "LegacyPeer"
	MsgFailed        core.Key = "MsgFailed"
	RxFailed         core.Key = "RxFailed"
	RxInterrupted    core.Key = "RxInterrupted"
	Received         core.Key = "Received"
	Receiving        core.Key = "Receiving"
	Sending          core.Key = "Sending"
	Sent             core.Key = "Sent"
	AwaitConfirm     core.Key = "AwaitConfirm"
	Unconfirmed      core.Key = "Unconfirmed"
	TxFailed         core.Key = "TxFailed"
	PeerSaid         core.Key = "PeerSaid"
	NotRegular       core.Key = "NotRegular"
	WaitFile         core.Key = "WaitFile"
	UnknownCodec     core.Key = "UnknownCodec"
	Codecs           core.Key = "Codecs"
)

// The status screens take a heading (in capitals, where the script has
// them) on the first line and the details below it.
//
//go:embed texts/*.json
var files embed.FS

var texts = core.Load(files)

// T is the text for k in the language in use, with args put in as fmt does.
func T(k core.Key, args ...any) string { return texts.T(k, args...) }

// Init picks the language: the one -lang names among args, else the
// system's, else English.
func Init(args []string) {
	if tag, given := flagValue(args); given && core.Set(tag) {
		return
	}
	core.UseSystem()
}

// flagValue finds -lang (or --lang) among the arguments: -lang=xx or
// -lang xx.
func flagValue(args []string) (string, bool) {
	for i, a := range args {
		if a == "--" {
			break
		}
		name, value, hasValue := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if !strings.HasPrefix(a, "-") || name != "lang" {
			continue
		}
		if hasValue {
			return value, true
		}
		if i+1 < len(args) {
			return args[i+1], true
		}
	}
	return "", false
}
