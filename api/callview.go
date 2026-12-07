package api

import (
	"encoding/json"
	"fmt"

	"github.com/svanichkin/say/core/callmenu"
	"github.com/svanichkin/say/core/caption"
	"github.com/svanichkin/say/core/menu"
)

// A call's views: their menus (core/callmenu): a tap on our view opens ours (the
// microphone, the camera, ghost mode, hanging up: x), a tap on the peer's
// opens its (its sound, its video). The app draws them as it likes.

func callMenu(peer bool) []menu.Item {
	if peer {
		return callmenu.Peer()
	}
	return callmenu.Self()
}

// CallMenu is our view's menu (peer false) or the peer view's (JSON: an
// array of Item, each switch's mark ✓ or x in its colour; x: hanging up).
func CallMenu(peer bool) (string, error) {
	col := callMenu(peer)
	out := make([]Item, 0, len(col))
	for _, it := range col {
		out = append(out, itemOf(it))
	}
	b, err := json.Marshal(out)
	return string(b), err
}

// CallMenuDo does the item key of either view's menu; CallMenu then tells
// what it changed.
func CallMenuDo(key string) error {
	if !callmenu.Do(key) {
		return fmt.Errorf("say: no %q in the call's menus", key)
	}
	return nil
}

// Caption is what stands under a view in a call (core/caption): Line all
// of it ("30fps TX↑ A2kBps V12kBps"), A and V its sound's and video's
// parts (their rates, or AMUTE, VMUTE: switched off).
type Caption struct {
	Line string `json:"line"`
	A    string `json:"a"`
	V    string `json:"v"`
}

// The frames a second the app's view shows (SetVideo's): ours, the peer's.
var selfFPS, peerFPS caption.FPS

// CallCaption is our view's caption (peer false) or the peer view's, now
// (JSON: a Caption); the frames a second are those the app was given.
func CallCaption(peer bool) (string, error) {
	fps := &selfFPS
	if peer {
		fps = &peerFPS
	}
	a, v := caption.Parts(peer)
	b, err := json.Marshal(Caption{Line: caption.Line(peer, fps.Label(), a, v), A: a, V: v})
	return string(b), err
}

// Ping is the peer's route and the time there and back, between the
// captions ("" each when not known).
type Ping struct {
	Path    string `json:"path,omitempty"`
	Latency string `json:"latency,omitempty"`
}

// CallPing is the call's Ping now (JSON).
func CallPing() (string, error) {
	path, latency := caption.Ping()
	b, err := json.Marshal(Ping{Path: path, Latency: latency})
	return string(b), err
}
