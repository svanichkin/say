// Package callmenu is the call views' menus as a model (menus/menu), whoever
// draws them: a tap on our view opens ours (the microphone, the camera,
// the call's ghost mode, hanging up: x), a tap on the peer's opens its (its
// sound, its video). The switches are the core's (api.CallSwitchOn,
// api.TurnCallSwitch); the menus and their words are Say's.
package callmenu

import (
	"github.com/svanichkin/say/internal/actions"
	"github.com/svanichkin/say/lang"
	"github.com/svanichkin/say/menus/menu"
	"github.com/svanichkin/saycore/api"
)

// The items' keys: the core's switches', and hanging up.
const (
	Mic    = api.CallMic
	Camera = api.CallCamera
	Ghost  = api.CallGhost
	HangUp = api.CallHangUp
	Sound  = api.CallSound
	Video  = api.CallVideo
)

// On reports whether the switch key is on (false for one not a switch).
func On(key string) bool { return actions.CallMedia().On(key) }

// turn is an item that turns the switch key.
func turn(key string, text lang.Key) menu.Item {
	return menu.Item{Key: key, Text: lang.T(text), State: menu.SwitchOf(On(key)), Do: func() {
		if _, err := actions.CallMedia().Turn(key); err != nil {
			api.LogV("[ui] %v", err)
		}
	}}
}

// Self is our view's menu: the microphone, the camera, the call's ghost
// mode and hanging up.
func Self() []menu.Item {
	return []menu.Item{
		turn(Mic, lang.MenuMic),
		turn(Camera, lang.MenuCam),
		turn(Ghost, lang.HomeGhost),
		{Key: HangUp, Text: lang.T(lang.CallEnd), Close: true, Do: func() {
			api.LogV("[ui] hang up (menu)")
			go actions.Current().HangUp()
		}},
	}
}

// Peer is the peer view's menu: its sound (played or not) and its video
// (shown or not: not shown, its view loses the signal).
func Peer() []menu.Item {
	return []menu.Item{turn(Sound, lang.MenuPeerSound), turn(Video, lang.MenuPeerVideo)}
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
