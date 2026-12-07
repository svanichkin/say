// Package lang holds what Say says to the user, in the user's language: the
// system's (the first of its preferred languages that Say speaks) or the one
// -lang names. English is the default and fills any gap.
package lang

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
	"sync/atomic"

	locale "github.com/jeandeaual/go-locale"
)

// Key names a text: its name in the texts' files (texts/<code>.json, one
// a language, English the default; the same files every project of Say
// takes its texts from).
type Key string

const (
	BootServer          Key = "BootServer"
	BootClient          Key = "BootClient"
	Failure             Key = "Failure"
	JackIn              Key = "JackIn"
	YggMesh             Key = "YggMesh"
	NodeOnline          Key = "NodeOnline"
	HandOver            Key = "HandOver"
	Dialing             Key = "Dialing"
	Punching            Key = "Punching"
	Redial              Key = "Redial"
	Attempt             Key = "Attempt"
	Uplink              Key = "Uplink"
	Handshake           Key = "Handshake"
	SignalLost          Key = "SignalLost"
	Rerouting           Key = "Rerouting"
	LineBusy            Key = "LineBusy"
	IncomingCall        Key = "IncomingCall"
	RingingThere        Key = "RingingThere"
	BusyRetry           Key = "BusyRetry"
	NoCarrier           Key = "NoCarrier"
	Retry               Key = "Retry"
	Standby             Key = "Standby"
	AwaitSignal         Key = "AwaitSignal"
	LinkActive          Key = "LinkActive"
	TooSmall            Key = "TooSmall"
	Mismatch            Key = "Mismatch"
	PeerRuns            Key = "PeerRuns"
	YouRun              Key = "YouRun"
	PatchBoth           Key = "PatchBoth"
	OlderVersion        Key = "OlderVersion"
	ThisVersion         Key = "ThisVersion"
	NoSignal            Key = "NoSignal"
	Copy                Key = "Copy"
	Copied              Key = "Copied"
	LegacyPeer          Key = "LegacyPeer"
	UnknownCodec        Key = "UnknownCodec"
	Codecs              Key = "Codecs"
	MsgFailed           Key = "MsgFailed"
	NotConnected        Key = "NotConnected"
	WaitFile            Key = "WaitFile"
	Sending             Key = "Sending"
	ChatMessage         Key = "ChatMessage"
	ChatAttachPhoto     Key = "ChatAttachPhoto"
	ChatAttachFile      Key = "ChatAttachFile"
	Receiving           Key = "Receiving"
	Sent                Key = "Sent"
	Unconfirmed         Key = "Unconfirmed"
	Received            Key = "Received"
	RxFailed            Key = "RxFailed"
	RxInterrupted       Key = "RxInterrupted"
	TxFailed            Key = "TxFailed"
	NotRegular          Key = "NotRegular"
	PeerSaid            Key = "PeerSaid"
	AwaitConfirm        Key = "AwaitConfirm"
	Stopped             Key = "Stopped"
	MenuMic             Key = "MenuMic"
	MenuCam             Key = "MenuCam"
	MenuPeerSound       Key = "MenuPeerSound"
	MenuPeerVideo       Key = "MenuPeerVideo"
	CallEnd             Key = "CallEnd"
	HomeContacts        Key = "HomeContacts"
	HomeDial            Key = "HomeDial"
	HomeCopied          Key = "HomeCopied"
	HomeCallOn          Key = "HomeCallOn"
	HomePending         Key = "HomePending"
	HomeConfirm         Key = "HomeConfirm"
	HomeAddTo           Key = "HomeAddTo"
	HomeDelete          Key = "HomeDelete"
	HomeDeleteForever   Key = "HomeDeleteForever"
	HomeSettings        Key = "HomeSettings"
	HomeFolder          Key = "HomeFolder"
	HomeGiven           Key = "HomeGiven"
	HomeFamily          Key = "HomeFamily"
	HomeMiddle          Key = "HomeMiddle"
	HomeLabel           Key = "HomeLabel"
	HomeAddress         Key = "HomeAddress"
	HomeDialTab         Key = "HomeDialTab"
	HomeOSBook          Key = "HomeOSBook"
	HomeMyCard          Key = "HomeMyCard"
	HomeChooseMe        Key = "HomeChooseMe"
	HomeLaptop          Key = "HomeLaptop"
	HomeComputer        Key = "HomeComputer"
	HomePhone           Key = "HomePhone"
	HomeNetwork         Key = "HomeNetwork"
	HomeThisDevice      Key = "HomeThisDevice"
	HomeNick            Key = "HomeNick"
	HomePhoto           Key = "HomePhoto"
	HomePhotoFile       Key = "HomePhotoFile"
	HomePhotoCamera     Key = "HomePhotoCamera"
	HomePhotoNoCamera   Key = "HomePhotoNoCamera"
	HomePhotoShoot      Key = "HomePhotoShoot"
	HomePhotoSave       Key = "HomePhotoSave"
	HomePhotoRetake     Key = "HomePhotoRetake"
	HomeDisplay         Key = "HomeDisplay"
	HomeSkin            Key = "HomeSkin"
	HomeSkinClassic     Key = "HomeSkinClassic"
	HomeSkinSystem      Key = "HomeSkinSystem"
	HomeGhost           Key = "HomeGhost"
	GhostVoice          Key = "GhostVoice"
	GhostNameGhost      Key = "GhostNameGhost"
	GhostNameRobot      Key = "GhostNameRobot"
	GhostVoiceN         Key = "GhostVoiceN"
	GhostSample         Key = "GhostSample"
	GhostSampleFemale   Key = "GhostSampleFemale"
	GhostSampleMale     Key = "GhostSampleMale"
	GhostSampleOwn      Key = "GhostSampleOwn"
	GhostRecord         Key = "GhostRecord"
	GhostSpeak          Key = "GhostSpeak"
	GhostRecorded       Key = "GhostRecorded"
	GhostNoMic          Key = "GhostNoMic"
	GhostRandom         Key = "GhostRandom"
	GhostReset          Key = "GhostReset"
	GhostDefault        Key = "GhostDefault"
	GhostPitch          Key = "GhostPitch"
	GhostFormant        Key = "GhostFormant"
	GhostVary           Key = "GhostVary"
	GhostDepth          Key = "GhostDepth"
	GhostMetal          Key = "GhostMetal"
	GhostSoft           Key = "GhostSoft"
	GhostWhisper        Key = "GhostWhisper"
	GhostGlitch         Key = "GhostGlitch"
	GhostSource         Key = "GhostSource"
	GhostSaw            Key = "GhostSaw"
	GhostSquare         Key = "GhostSquare"
	GhostPulse          Key = "GhostPulse"
	GhostNoise          Key = "GhostNoise"
	GhostSteps          Key = "GhostSteps"
	GhostRadio          Key = "GhostRadio"
	GhostEcho           Key = "GhostEcho"
	GhostTremolo        Key = "GhostTremolo"
	GhostOff            Key = "GhostOff"
	GhostLook           Key = "GhostLook"
	GhostCover          Key = "GhostCover"
	GhostCoverEyes      Key = "GhostCoverEyes"
	GhostCoverFace      Key = "GhostCoverFace"
	GhostTilt           Key = "GhostTilt"
	GhostFill           Key = "GhostFill"
	GhostFillBlack      Key = "GhostFillBlack"
	GhostFillAccent     Key = "GhostFillAccent"
	GhostFillMosaic     Key = "GhostFillMosaic"
	HomeLAN             Key = "HomeLAN"
	HomeP2P             Key = "HomeP2P"
	HomeMenuSounds      Key = "HomeMenuSounds"
	HomeDiag            Key = "HomeDiag"
	HomeDiagNet         Key = "HomeDiagNet"
	HomeDiagRelay       Key = "HomeDiagRelay"
	HomeDiagPush        Key = "HomeDiagPush"
	CallPlain           Key = "CallPlain"
	CallVideo           Key = "CallVideo"
	AnswerPlain         Key = "AnswerPlain"
	AnswerGhost         Key = "AnswerGhost"
	AnswerGhostToo      Key = "AnswerGhostToo"
	Decline             Key = "Decline"
	IncomingGhost       Key = "IncomingGhost"
	TrayOpen            Key = "TrayOpen"
	TrayQuit            Key = "TrayQuit"
	HomeShowGivenFamily Key = "HomeShowGivenFamily"
	HomeShowFamilyGiven Key = "HomeShowFamilyGiven"
	HomeShowShort       Key = "HomeShowShort"
	HomeNoAccess        Key = "HomeNoAccess"
	PermCamera          Key = "PermCamera"
	PermMicrophone      Key = "PermMicrophone"
	PermContacts        Key = "PermContacts"
	PermLocalNetwork    Key = "PermLocalNetwork"
)

// The texts, by language code (texts/<code>.json). The status screens
// take a heading (in capitals, where the script has them) on the first
// line and the details below it. A language written right to left is not
// among them: the terminal's grid lays text out left to right.
//
//go:embed texts/*.json
var files embed.FS

var tables = load()

// en is English: the default, and what fills any gap.
var en = tables["en"]

// load reads the texts' files.
func load() map[string]map[Key]string {
	out := map[string]map[Key]string{}
	names, err := fs.Glob(files, "texts/*.json")
	if err != nil {
		panic(err)
	}
	for _, name := range names {
		data, err := files.ReadFile(name)
		if err != nil {
			panic(err)
		}
		t := map[Key]string{}
		if err := json.Unmarshal(data, &t); err != nil {
			panic(fmt.Sprintf("lang: %s: %v", name, err))
		}
		out[strings.TrimSuffix(path.Base(name), ".json")] = t
	}
	return out
}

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
