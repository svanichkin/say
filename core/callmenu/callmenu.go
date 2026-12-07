// Package callmenu is the call views' menus as a model, whoever draws them:
// a click on our view opens ours (the microphone, the camera, ghost mode,
// hanging up), a click on the peer's view opens its (its sound, its video).
// Each switch is on (a green ✓) or off (a red x); hanging up is x under the
// line, as every menu's. Say's window and terminal draw them over the view
// (package ui), a phone's app as it likes (api).
package callmenu

import (
	"sync"

	"github.com/svanichkin/say/core"
	"github.com/svanichkin/say/core/menu"
	"github.com/svanichkin/say/core/screen"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/logs"
	"github.com/svanichkin/say/mediactrl"
	"github.com/svanichkin/say/network/tcp"
)

// The items' keys.
const (
	Mic    = "mic"
	Camera = "camera"
	Ghost  = "ghost"
	HangUp = "hangup"
	Sound  = "sound"
	Video  = "video"
)

var (
	on  = [3]int{40, 200, 70}
	off = [3]int{230, 40, 40}
)

func state(b bool) (string, [3]int) {
	if b {
		return "✓", on
	}
	return "x", off
}

var hang struct {
	sync.Mutex
	f func()
}

// SetHangup is what hanging up does (the screen's: its call, or one being
// dialled); nil: the item is not there.
func SetHangup(f func()) {
	hang.Lock()
	hang.f = f
	hang.Unlock()
}

// Hangup hangs up, as the item does (nothing when none is set).
func Hangup() {
	hang.Lock()
	f := hang.f
	hang.Unlock()
	if f != nil {
		f()
	}
}

func hangup() func() {
	hang.Lock()
	defer hang.Unlock()
	return hang.f
}

// On reports whether the switch key is on (false for one not a switch).
func On(key string) bool {
	switch key {
	case Mic:
		return mediactrl.CaptureEnabled()
	case Camera:
		return mediactrl.VideoEnabled()
	case Ghost:
		return tcp.CallGhost()
	case Sound:
		return mediactrl.PlaybackEnabled()
	case Video:
		return mediactrl.PeerVideoShown()
	}
	return false
}

// Self is our view's menu: the microphone, the camera, the call's ghost
// mode and hanging up (when SetHangup gave it).
func Self() []menu.Item {
	micMark, micColour := state(On(Mic))
	camMark, camColour := state(On(Camera))
	ghostMark, ghostColour := state(On(Ghost))
	items := []menu.Item{
		{Key: Mic, Text: lang.T(lang.MenuMic), Mark: micMark, MarkColour: micColour, Do: func() {
			logs.LogV("[ui] microphone on %v (menu)", mediactrl.ToggleCapture())
		}},
		{Key: Camera, Text: lang.T(lang.MenuCam), Mark: camMark, MarkColour: camColour, Do: func() {
			v := mediactrl.ToggleVideo()
			logs.LogV("[ui] camera on %v (menu)", v)
			if !v {
				screen.Get().ClearLocal() // our view loses the signal now
			}
		}},
		{Key: Ghost, Text: lang.T(lang.HomeGhost), Mark: ghostMark, MarkColour: ghostColour, Do: core.ToggleCallGhost},
	}
	if f := hangup(); f != nil {
		items = append(items, menu.Item{Key: HangUp, Text: lang.T(lang.CallEnd), Close: true, Do: func() {
			logs.LogV("[ui] hang up (menu)")
			go f()
		}})
	}
	return items
}

// Peer is the peer view's menu: its sound (played or not) and its video
// (shown or not: not shown, its view loses the signal).
func Peer() []menu.Item {
	soundMark, soundColour := state(On(Sound))
	videoMark, videoColour := state(On(Video))
	return []menu.Item{
		{Key: Sound, Text: lang.T(lang.MenuPeerSound), Mark: soundMark, MarkColour: soundColour, Do: func() {
			logs.LogV("[ui] the peer's sound played %v (menu)", mediactrl.TogglePlayback())
		}},
		{Key: Video, Text: lang.T(lang.MenuPeerVideo), Mark: videoMark, MarkColour: videoColour, Do: func() {
			logs.LogV("[ui] the peer's video shown %v (menu)", mediactrl.TogglePeerVideo())
		}},
	}
}

// Do does the item key of either menu (the keys are the two menus' own:
// Mic, Camera, Ghost, HangUp, Sound, Video); false: no such item now.
func Do(key string) bool {
	for _, it := range append(Self(), Peer()...) {
		if it.ID() == key && it.Do != nil {
			it.Do()
			return true
		}
	}
	return false
}
