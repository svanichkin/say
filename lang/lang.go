// Package lang holds all Say says to the user, in the user's language:
// the system's (UseSystem), the one -lang names (Init) or the one the app
// sets (Set). English is the default and fills any gap. The menus, the
// status screens, a call made or coming in, the files in the chat, the
// tray, the chat's line, the phone's permissions: the core says nothing.
package lang

import (
	"strings"
)

// The menus' (package home).
const (
	MenuMic             Key = "MenuMic"
	MenuCam             Key = "MenuCam"
	MenuPeerSound       Key = "MenuPeerSound"
	MenuPeerVideo       Key = "MenuPeerVideo"
	CallEnd             Key = "CallEnd"
	HomeContacts        Key = "HomeContacts"
	HomeDial            Key = "HomeDial"
	HomeCopied          Key = "HomeCopied"
	HomePending         Key = "HomePending"
	HomeConfirm         Key = "HomeConfirm"
	HomeAddTo           Key = "HomeAddTo"
	HomeDelete          Key = "HomeDelete"
	HomeDeleteForever   Key = "HomeDeleteForever"
	HomeSettings        Key = "HomeSettings"
	HomeFolder          Key = "HomeFolder"
	HomeHistory         Key = "HomeHistory"
	HomeHistoryShort    Key = "HomeHistoryShort"
	HomeHistoryNone     Key = "HomeHistoryNone"
	HomeNotAnswered     Key = "HomeNotAnswered"
	HomeHistoryFolder   Key = "HomeHistoryFolder"
	HomeGiven           Key = "HomeGiven"
	HomeFamily          Key = "HomeFamily"
	HomeMiddle          Key = "HomeMiddle"
	HomeLabel           Key = "HomeLabel"
	HomeAddress         Key = "HomeAddress"
	HomeDialTab         Key = "HomeDialTab"
	HomeOSBook          Key = "HomeOSBook"
	HomeChooseFolder    Key = "HomeChooseFolder" // Android's: a folder of cards chosen in the system
	HomeSayFolder       Key = "HomeSayFolder"    // Say's own again
	HomeMyCard          Key = "HomeMyCard"
	HomeChooseMe        Key = "HomeChooseMe"
	HomeLaptop          Key = "HomeLaptop"
	HomeComputer        Key = "HomeComputer"
	HomePhone           Key = "HomePhone"
	HomeDevice          Key = "HomeDevice"
	FormLeave           Key = "FormLeave"
	FormDiscard         Key = "FormDiscard"
	FormKeep            Key = "FormKeep"
	SettingsAsk         Key = "SettingsAsk"
	SettingsOpen        Key = "SettingsOpen"
	SettingsCancel      Key = "SettingsCancel"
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
	HomeDiagRelay       Key = "HomeDiagRelay"
	CallPlain           Key = "CallPlain"
	CallVideo           Key = "CallVideo"
	HomeShowGivenFamily Key = "HomeShowGivenFamily"
	HomeShowFamilyGiven Key = "HomeShowFamilyGiven"
	HomeShowShort       Key = "HomeShowShort"
	HomeNoAccess        Key = "HomeNoAccess"
	HomeInvite          Key = "HomeInvite"
	HomeShareAddress    Key = "HomeShareAddress"
)

// The first start's steps (menus/welcome.go) and Settings → Profile.
const (
	WelcomeName     Key = "WelcomeName"
	WelcomeLine     Key = "WelcomeLine"
	WelcomeStart    Key = "WelcomeStart"
	WelcomeFind     Key = "WelcomeFind"
	WallProfile     Key = "WallProfile"
	WallFill        Key = "WallFill"
	WallNone        Key = "WallNone"
	PrivNote        Key = "PrivNote"
	WallDone        Key = "WallDone"
	WallStorageNote Key = "WallStorageNote"
	WallStorage     Key = "WallStorage"
	WallDenied      Key = "WallDenied"
	WallMove        Key = "WallMove"
	WallMoved       Key = "WallMoved"
	HomeAbout       Key = "HomeAbout"
	PrivTitle       Key = "PrivTitle"
	PrivPhoto       Key = "PrivPhoto"
	PrivAbout       Key = "PrivAbout"
	PrivBirthday    Key = "PrivBirthday"
	PrivCalls       Key = "PrivCalls"
	PrivAll         Key = "PrivAll"
	PrivContacts    Key = "PrivContacts"
	PrivNobody      Key = "PrivNobody"
	PrivNeverShow   Key = "PrivNeverShow"
	PrivAlwaysShow  Key = "PrivAlwaysShow"
	PrivNeverAllow  Key = "PrivNeverAllow"
	PrivAlwaysAllow Key = "PrivAlwaysAllow"
	PrivAdd         Key = "PrivAdd"
	HomeProfile     Key = "HomeProfile"
)

// The invitation's page (docs/me, on GitHub Pages): it reads them from
// texts/<code>.json in the repository; Say itself does not.
const (
	InviteTitle      Key = "InviteTitle"
	InviteAnyone     Key = "InviteAnyone"
	InviteInstall    Key = "InviteInstall"
	InviteInstallAny Key = "InviteInstallAny"
	InviteDownload   Key = "InviteDownload"
	InviteNoApp      Key = "InviteNoApp"
	InviteCallButton Key = "InviteCallButton"
)

// A file in the call's chat asked about and stopped (desk/model talk.go).
const (
	FileOffer        Key = "FileOffer"
	FileAsking       Key = "FileAsking"
	FileTake         Key = "FileTake"
	FileDecline      Key = "FileDecline"
	FileStop         Key = "FileStop"
	FileDeclined     Key = "FileDeclined"
	FilePeerDeclined Key = "FilePeerDeclined"
	FileStopped      Key = "FileStopped"
	FilePeerStopped  Key = "FilePeerStopped"
)

// The texts' keys: their names in texts/<code>.json, one a language,
// English the default. The programs' own first, the menus' after.
const (
	Failure          Key = "Failure"
	JackIn           Key = "JackIn"
	YggMesh          Key = "YggMesh"
	Peers            Key = "Peers"
	Face             Key = "Face"
	FaceSquare       Key = "FaceSquare"
	FaceWide         Key = "FaceWide"
	FaceTall         Key = "FaceTall"
	FaceOval         Key = "FaceOval"
	FaceOvalTall     Key = "FaceOvalTall"
	FaceTriangle     Key = "FaceTriangle"
	FaceHexagon      Key = "FaceHexagon"
	FaceStar         Key = "FaceStar"
	FaceHeart        Key = "FaceHeart"
	FaceFlower       Key = "FaceFlower"
	FacePoints       Key = "FacePoints"
	FaceDeep         Key = "FaceDeep"
	FacePixels       Key = "FacePixels"
	FaceDots         Key = "FaceDots"
	FaceStripes      Key = "FaceStripes"
	FaceTorn         Key = "FaceTorn"
	FaceGrain        Key = "FaceGrain"
	FaceScatter      Key = "FaceScatter"
	FaceMotion       Key = "FaceMotion"
	FaceNeon         Key = "FaceNeon"
	FaceForm         Key = "FaceForm"
	FaceShift        Key = "FaceShift"
	FaceNoise        Key = "FaceNoise"
	FaceOutline      Key = "FaceOutline"
	FaceGhost        Key = "FaceGhost"
	FaceStrength     Key = "FaceStrength"
	FaceSpeed        Key = "FaceSpeed"
	FaceColour       Key = "FaceColour"
	FaceMove         Key = "FaceMove"
	FaceBand         Key = "FaceBand"
	FaceGlitch       Key = "FaceGlitch"
	FaceRound        Key = "FaceRound"
	FaceFade         Key = "FaceFade"
	FaceCurve        Key = "FaceCurve"
	FaceLinear       Key = "FaceLinear"
	FaceExp          Key = "FaceExp"
	FaceExpInverse   Key = "FaceExpInverse"
	NodeOnline       Key = "NodeOnline"
	HandOver         Key = "HandOver"
	IncomingCall     Key = "IncomingCall"
	Standby          Key = "Standby"
	AwaitSignal      Key = "AwaitSignal"
	LinkActive       Key = "LinkActive"
	TooSmall         Key = "TooSmall"
	NoSignal         Key = "NoSignal"
	Copy             Key = "Copy"
	Copied           Key = "Copied"
	ChatMessage      Key = "ChatMessage"
	ChatAttachPhoto  Key = "ChatAttachPhoto"
	ChatAttachFile   Key = "ChatAttachFile"
	Stopped          Key = "Stopped"
	AnswerPlain      Key = "AnswerPlain"
	AnswerGhost      Key = "AnswerGhost"
	AnswerGhostToo   Key = "AnswerGhostToo"
	Decline          Key = "Decline"
	IncomingGhost    Key = "IncomingGhost"
	TrayOpen         Key = "TrayOpen"
	TrayQuit         Key = "TrayQuit"
	PermCamera       Key = "PermCamera"
	PermMicrophone   Key = "PermMicrophone"
	PermContacts     Key = "PermContacts"
	PermLocalNetwork Key = "PermLocalNetwork"
	Dialing          Key = "Dialing"
	Punching         Key = "Punching"
	Redial           Key = "Redial"
	Attempt          Key = "Attempt"
	Uplink           Key = "Uplink"
	Handshake        Key = "Handshake"
	SignalLost       Key = "SignalLost"
	Rerouting        Key = "Rerouting"
	LineBusy         Key = "LineBusy"
	BusyRetry        Key = "BusyRetry"
	NoCarrier        Key = "NoCarrier"
	Retry            Key = "Retry"
	RingingThere     Key = "RingingThere"
	Mismatch         Key = "Mismatch"
	PeerRuns         Key = "PeerRuns"
	YouRun           Key = "YouRun"
	PatchBoth        Key = "PatchBoth"
	OlderVersion     Key = "OlderVersion"
	ThisVersion      Key = "ThisVersion"
	LegacyPeer       Key = "LegacyPeer"
	MsgFailed        Key = "MsgFailed"
	RxFailed         Key = "RxFailed"
	RxInterrupted    Key = "RxInterrupted"
	Received         Key = "Received"
	Receiving        Key = "Receiving"
	Sending          Key = "Sending"
	Sent             Key = "Sent"
	AwaitConfirm     Key = "AwaitConfirm"
	Unconfirmed      Key = "Unconfirmed"
	TxFailed         Key = "TxFailed"
	PeerSaid         Key = "PeerSaid"
	NotRegular       Key = "NotRegular"
	WaitFile         Key = "WaitFile"
	UnknownCodec     Key = "UnknownCodec"
	Codecs           Key = "Codecs"
)

// Init picks the language: the one -lang names among args, else the
// system's, else English.
func Init(args []string) {
	if tag, given := flagValue(args); given && Set(tag) {
		return
	}
	UseSystem()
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
