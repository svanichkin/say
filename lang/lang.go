// Package lang holds what Say says to the user, in the user's language: the
// system's (the first of its preferred languages that Say speaks) or the one
// -lang names. English is the default and fills any gap.
package lang

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync/atomic"

	locale "github.com/jeandeaual/go-locale"
)

// Key names a text.
type Key int

const (
	BootServer Key = iota
	BootClient
	Failure
	JackIn
	YggMesh
	NodeOnline
	HandOver
	Dialing
	Punching
	Redial
	Attempt
	Uplink
	Handshake
	SignalLost
	Rerouting
	LineBusy
	IncomingCall
	RingingThere
	BusyRetry
	NoCarrier
	Retry
	Standby
	AwaitSignal
	LinkActive
	TooSmall
	Mismatch
	PeerRuns
	YouRun
	PatchBoth
	OlderVersion
	ThisVersion
	NoSignal
	Copy
	Copied
	LegacyPeer
	UnknownCodec
	Codecs
	MsgFailed
	NotConnected
	WaitFile
	Sending
	ChatMessage
	Receiving
	Sent
	Unconfirmed
	Received
	RxFailed
	RxInterrupted
	TxFailed
	NotRegular
	PeerSaid
	AwaitConfirm
	Stopped
	MenuMic
	MenuCam
	MenuPeerSound
	MenuPeerVideo
	CallEnd
	HomeContacts
	HomeDial
	HomeMyAddresses
	HomeCopied
	HomeMe
	HomeCallOn
	HomePending
	HomeConfirm
	HomeAddTo
	HomeDelete
	HomeDeleteForever
	HomeSettings
	HomeFolder
	HomeGiven
	HomeFamily
	HomeMiddle
	HomeLabel
	HomeAddress
	HomeOSBook
	HomeMyCard
	HomeLaptop
	HomeComputer
	HomePhone
	HomeNetwork
	HomeThisDevice
	HomeNick
	HomeDisplay
	HomeSkin
	HomeSkinClassic
	HomeSkinSystem
	HomeGhost
	GhostVoice
	GhostNameGhost
	GhostNameRobot
	GhostVoiceN
	GhostSample
	GhostSampleFemale
	GhostSampleMale
	GhostSampleOwn
	GhostRecord
	GhostSpeak
	GhostRecorded
	GhostNoMic
	GhostRandom
	GhostReset
	GhostDefault
	GhostPitch
	GhostFormant
	GhostVary
	GhostDepth
	GhostMetal
	GhostSoft
	GhostWhisper
	GhostGlitch
	GhostSource
	GhostSaw
	GhostSquare
	GhostPulse
	GhostNoise
	GhostSteps
	GhostRadio
	GhostEcho
	GhostTremolo
	GhostOff
	GhostLook
	GhostCover
	GhostCoverEyes
	GhostCoverFace
	GhostTilt
	GhostFill
	GhostFillBlack
	GhostFillAccent
	GhostFillMosaic
	HomeLAN
	HomeP2P
	HomeMenuSounds
	HomeDiag
	HomeDiagNet
	HomeDiagRelay
	HomeDiagPush
	CallPlain
	CallGhost
	AnswerPlain
	AnswerGhost
	AnswerGhostToo
	Decline
	IncomingGhost
	TrayOpen
	TrayQuit
	HomeShowGivenFamily
	HomeShowFamilyGiven
	HomeShowShort
	HomeNoAccess

	numKeys
)

// The status screens take a heading (in capitals, where the script has
// them) on the first line and the details below it.
var en = map[Key]string{
	BootServer:          "BOOTING\nServer node",
	BootClient:          "BOOTING\nClient node",
	Failure:             "SYSTEM FAILURE",
	JackIn:              "JACKING IN",
	YggMesh:             "Yggdrasil mesh",
	NodeOnline:          "NODE ONLINE",
	HandOver:            "Hand this line to whoever calls in",
	Dialing:             "DIALING",
	Punching:            "Punching through the mesh",
	Redial:              "REDIAL",
	Attempt:             "Attempt #%d",
	Uplink:              "UPLINK ESTABLISHED",
	Handshake:           "Handshake complete",
	SignalLost:          "SIGNAL LOST",
	Rerouting:           "Rerouting",
	LineBusy:            "LINE BUSY",
	IncomingCall:        "INCOMING CALL",
	RingingThere:        "Ringing, waiting for an answer",
	BusyRetry:           "On another call · retry in %d s",
	NoCarrier:           "NO CARRIER",
	Retry:               "Retry in %d s",
	Standby:             "STANDBY",
	AwaitSignal:         "Awaiting signal",
	LinkActive:          "LINK ACTIVE",
	TooSmall:            "Viewport too small to render the feed",
	Mismatch:            "PROTOCOL MISMATCH",
	PeerRuns:            "Peer runs Say %s (protocol %d)",
	YouRun:              "You run Say %s (protocol %d)",
	PatchBoth:           "Patch both sides to the same version",
	OlderVersion:        "an older version",
	ThisVersion:         "this version",
	NoSignal:            "NO SIGNAL",
	Copy:                "Copy",
	Copied:              "Copied",
	LegacyPeer:          "The peer runs an older Say version. Voice works only if both sides use the same -audio-codec; update both sides to the same version.",
	UnknownCodec:        "The peer sends voice as %s, which this Say version cannot decode. Update both sides to the same version.",
	Codecs:              "Voice: you send %s, the peer sends %s.",
	MsgFailed:           "Message send failed: %s",
	NotConnected:        "Not connected",
	WaitFile:            "Wait until the current file is sent: %s",
	Sending:             "Sending",
	ChatMessage:         "Message",
	Receiving:           "Receiving",
	Sent:                "Sent %s (%s)",
	Unconfirmed:         "%s, but the peer did not confirm saving it",
	Received:            "Received %s (%s), saved to Downloads",
	RxFailed:            "File receive failed: %s: %s",
	RxInterrupted:       "File receive interrupted: %s",
	TxFailed:            "File send failed: %s: %s",
	NotRegular:          "only regular files can be sent",
	PeerSaid:            "peer: %s",
	AwaitConfirm:        "Awaiting confirmation: %s",
	Stopped:             "Say stopped: %v\n\nDetails, if it crashed: %s",
	MenuMic:             "Microphone",
	MenuCam:             "Camera",
	MenuPeerSound:       "Their sound",
	MenuPeerVideo:       "Their video",
	CallEnd:             "End call",
	HomeContacts:        "Contacts",
	HomeDial:            "Call an address",
	HomeMyAddresses:     "My addresses",
	HomeCopied:          "Copied",
	HomeMe:              "Me",
	HomeCallOn:          "Call %s",
	HomePending:         "Unconfirmed",
	HomeConfirm:         "Confirm",
	HomeAddTo:           "Add to %s",
	HomeDelete:          "Delete",
	HomeDeleteForever:   "Delete forever",
	HomeSettings:        "Settings",
	HomeFolder:          "Contacts folder",
	HomeGiven:           "First name",
	HomeFamily:          "Last name",
	HomeMiddle:          "Middle name",
	HomeLabel:           "Device label",
	HomeAddress:         "Address",
	HomeOSBook:          "OS address book",
	HomeMyCard:          "My card",
	HomeLaptop:          "Laptop",
	HomeComputer:        "Computer",
	HomePhone:           "Phone",
	HomeNetwork:         "Network",
	HomeThisDevice:      "This device",
	HomeNick:            "Nickname",
	HomeDisplay:         "Show contacts as",
	HomeSkin:            "Interface",
	HomeSkinClassic:     "Classic",
	HomeSkinSystem:      "System",
	HomeGhost:           "Ghost mode",
	GhostVoice:          "Voice",
	GhostNameGhost:      "Ghost",
	GhostNameRobot:      "Robot",
	GhostVoiceN:         "Voice %d",
	GhostSample:         "Voice sample",
	GhostSampleFemale:   "Female voice",
	GhostSampleMale:     "Male voice",
	GhostSampleOwn:      "My voice",
	GhostRecord:         "Record",
	GhostSpeak:          "Speak…",
	GhostRecorded:       "Recorded",
	GhostNoMic:          "No microphone",
	GhostRandom:         "Random",
	GhostReset:          "Reset",
	GhostDefault:        "Default",
	GhostPitch:          "Pitch",
	GhostFormant:        "Timbre",
	GhostVary:           "Variability",
	GhostDepth:          "Depth",
	GhostMetal:          "Metal",
	GhostSoft:           "Softness",
	GhostWhisper:        "Whisper",
	GhostGlitch:         "Glitch",
	GhostSource:         "Source",
	GhostSaw:            "Saw",
	GhostSquare:         "Square",
	GhostPulse:          "Pulses",
	GhostNoise:          "Noise",
	GhostSteps:          "Steps",
	GhostRadio:          "Radio",
	GhostEcho:           "Echo",
	GhostTremolo:        "Tremolo",
	GhostOff:            "Off",
	GhostLook:           "Appearance",
	GhostCover:          "Hide",
	GhostCoverEyes:      "Eyes",
	GhostCoverFace:      "Face",
	GhostTilt:           "Turn with the eyes",
	GhostFill:           "Fill",
	GhostFillBlack:      "Black",
	GhostFillAccent:     "Accent colour",
	GhostFillMosaic:     "Mosaic",
	HomeLAN:             "Local network",
	HomeP2P:             "P2P",
	HomeMenuSounds:      "Menu sounds",
	HomeDiag:            "Diagnostics",
	HomeDiagNet:         "Network",
	HomeDiagRelay:       "Relay",
	HomeDiagPush:        "Registered with the relay",
	CallPlain:           "Call",
	CallGhost:           "Call in ghost mode",
	AnswerPlain:         "Accept the call",
	AnswerGhost:         "Accept the call in ghost mode",
	AnswerGhostToo:      "Accept the call in ghost mode too",
	Decline:             "Decline the call",
	IncomingGhost:       "INCOMING CALL IN GHOST MODE",
	TrayOpen:            "Open Say",
	TrayQuit:            "Quit",
	HomeShowGivenFamily: "First last",
	HomeShowFamilyGiven: "Last first",
	HomeShowShort:       "Initials and last name",
	HomeNoAccess:        "No access: System Settings → Privacy → Contacts",
}

func init() { tables["en"] = en }

var current atomic.Pointer[string]

// Code is the language in use.
func Code() string {
	if c := current.Load(); c != nil {
		return *c
	}
	return "en"
}

// T is the text for k in the language in use (English where it has none),
// with args put in as fmt does.
func T(k Key, args ...any) string {
	s := tables[Code()][k]
	if s == "" {
		s = en[k]
	}
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, args...)
}

// En is the text for k in English, as T does it: for the log.
func En(k Key, args ...any) string {
	if len(args) == 0 {
		return en[k]
	}
	return fmt.Sprintf(en[k], args...)
}

// Supported lists the language codes Say speaks.
func Supported() []string {
	out := make([]string, 0, len(tables))
	for c := range tables {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// Match finds the language Say speaks for a tag (ru, pt-BR, zh_TW.UTF-8 and
// the like); ok is false when it speaks none of it.
func Match(tag string) (code string, ok bool) {
	t := strings.ToLower(strings.TrimSpace(tag))
	if i := strings.IndexAny(t, ".@"); i >= 0 {
		t = t[:i]
	}
	t = strings.ReplaceAll(t, "_", "-")
	if t == "" {
		return "", false
	}
	base, region, _ := strings.Cut(t, "-")
	switch base {
	case "zh":
		if strings.Contains(t, "hant") || slices.Contains([]string{"tw", "hk", "mo"}, region) {
			return "zh-Hant", true
		}
		return "zh", true
	case "no", "nn":
		base = "nb"
	}
	if _, ok := tables[base]; ok {
		return base, true
	}
	return "", false
}

// Set picks the language for a tag; false when Say does not speak it.
func Set(tag string) bool {
	code, ok := Match(tag)
	if ok {
		current.Store(&code)
	}
	return ok
}

// Init picks the language: the one -lang names among args, else the first
// of the system's preferred languages that Say speaks, else English.
func Init(args []string) {
	if tag, given := flagValue(args); given && Set(tag) {
		return
	}
	tags, _ := locale.GetLocales()
	if len(tags) == 0 {
		if t, err := locale.GetLocale(); err == nil {
			tags = []string{t}
		}
	}
	for _, t := range tags {
		if Set(t) {
			return
		}
	}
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
